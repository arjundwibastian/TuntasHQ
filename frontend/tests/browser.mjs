import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { once } from 'node:events';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const origin = process.env.TUNTASHQ_BROWSER_ORIGIN ?? 'http://localhost:5173';
const database = process.env.TUNTASHQ_BROWSER_DATABASE_URL ?? '';
const password = process.env.TUNTASHQ_BROWSER_ADMIN_PASSWORD ?? '';
const chromium = process.env.CHROME_PATH;
const username = 'browser-demo';
const loginPassword = 'browser-reporter-test-only';

if (!database || !new URL(database).pathname.endsWith('_browser_test') || !password || !chromium) {
  throw new Error(
    'Set TUNTASHQ_BROWSER_DATABASE_URL (*_browser_test), TUNTASHQ_BROWSER_ADMIN_PASSWORD and CHROME_PATH',
  );
}

function psql(args) {
  try {
    return execFileSync(
      process.env.PSQL_PATH ?? 'psql',
      ['--no-psqlrc', '--dbname', database, '--set', 'ON_ERROR_STOP=1', ...args],
      {
        encoding: 'utf8',
        stdio: ['ignore', 'pipe', 'pipe'],
      },
    ).trim();
  } catch {
    throw new Error('Cannot run SQL against the disposable browser PostgreSQL database');
  }
}

async function api(path, method, body, token) {
  const res = await fetch(`${origin}${path}`, {
    method,
    headers: {
      'Content-Type': 'application/json',
      ...(token && { Authorization: `Bearer ${token}` }),
    },
    ...(body && { body: JSON.stringify(body) }),
    signal: AbortSignal.timeout(5000),
  });
  assert.ok(res.ok, `${method} ${path}: HTTP ${res.status}`);
  return (await res.json()).data;
}

async function until(check, label) {
  for (let i = 0; i < 60; i++) {
    const result = await check();
    if (result) return result;
    await delay(200);
  }
  throw new Error(`Timed out waiting for ${label}`);
}

const start = await fetch(origin, { signal: AbortSignal.timeout(5000) }).catch((cause) => {
  throw new Error(`Vite is unreachable at ${origin} (${cause.cause?.code ?? cause.name})`);
});
assert.ok(start.ok, 'Vite must serve the actual application');
assert.equal(
  psql(['-Atc', 'SELECT count(*) FROM reporters']),
  '0',
  'Use a fresh dedicated browser database',
);
const admin = await api('/api/auth/login', 'POST', { username: 'admin', password });
const reporter = await api(
  '/api/reporters',
  'POST',
  {
    department_name: 'Akademik',
    phone: '+6281234500001',
    username,
    password: loginPassword,
  },
  admin.token,
);
assert.equal(
  psql(['-Atc', "SELECT count(*) FROM reporters WHERE username='browser-demo'"]),
  '1',
  'Backend must use the specified browser database',
);
psql(['--file', fileURLToPath(new URL('./seed-browser.sql', import.meta.url))]);

const profile = await mkdtemp(join(tmpdir(), 'tuntashq-browser-'));
const child = spawn(
  chromium,
  [
    '--headless',
    '--no-first-run',
    '--no-default-browser-check',
    '--remote-debugging-port=0',
    `--user-data-dir=${profile}`,
    '--window-size=1440,900',
    ...(process.env.CHROME_NO_SANDBOX === '1' ? ['--no-sandbox'] : []),
    'about:blank',
  ],
  { stdio: 'ignore', windowsHide: true },
);
child.on('error', (error) => {
  process.stderr.write(`Chromium launch failed (${error.code ?? error.name})\n`);
});
let connection;
try {
  const port = await until(async () => {
    if (child.exitCode !== null) throw new Error(`Chromium exited (${child.exitCode})`);
    const data = await readFile(join(profile, 'DevToolsActivePort'), 'utf8').catch(() => '');
    return Number(data.split('\n')[0]);
  }, 'Chromium debugger');
  const targets = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
  const target = targets.find((value) => value.type === 'page');
  assert.ok(target, 'Chrome page target is missing');
  connection = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => {
    connection.addEventListener('open', resolve, { once: true });
    connection.addEventListener('error', reject, { once: true });
  });
  let nextID = 0;
  const replies = new Map();
  const notifications = new EventTarget();
  connection.addEventListener('message', (event) => {
    const reply = JSON.parse(event.data);
    replies.get(reply.id)?.(reply);
    if (reply.method) notifications.dispatchEvent(new Event(reply.method));
  });
  const send = (method, params = {}) =>
    new Promise((resolve, reject) => {
      const id = ++nextID;
      const timeout = setTimeout(() => {
        replies.delete(id);
        reject(new Error(`CDP timeout: ${method}`));
      }, 8000);
      replies.set(id, (reply) => {
        clearTimeout(timeout);
        replies.delete(id);
        if (reply.error) reject(new Error(`CDP ${method}: ${reply.error.message}`));
        else resolve(reply.result);
      });
      connection.send(JSON.stringify({ id, method, params }));
    });
  const loadPage = async (method, params) => {
    const timeout = AbortSignal.timeout(10000);
    const loaded = once(notifications, 'Page.loadEventFired', { signal: timeout });
    await Promise.all([send(method, params), loaded]);
  };
  const evaluate = async (expression) => {
    const value = await send('Runtime.evaluate', {
      expression,
      returnByValue: true,
      awaitPromise: true,
    });
    if (value.exceptionDetails)
      throw new Error('Browser evaluation failed: ' + value.exceptionDetails.text);
    return value.result.value;
  };
  const see = (text) =>
    until(() => evaluate(`document.body?.innerText.includes(${JSON.stringify(text)})`), text);
  const click = (text) =>
    evaluate(
      `[...document.querySelectorAll('button,a')].find(e => e.innerText.trim().startsWith(${JSON.stringify(text)})).click()`,
    );
  const fill = (selector, value) =>
    evaluate(`(() => {
    const field = document.querySelector(${JSON.stringify(selector)});
    Object.getOwnPropertyDescriptor(Object.getPrototypeOf(field), 'value').set.call(field, ${JSON.stringify(value)});
    field.dispatchEvent(new Event('input', { bubbles: true }));
  })()`);
  const select = (index, value) =>
    evaluate(`(() => {
    const field = document.querySelectorAll('select')[${index}];
    field.value = ${JSON.stringify(value)};
    field.dispatchEvent(new Event('change', { bubbles: true }));
  })()`);
  async function login() {
    await see('Nama pengguna');
    await fill('#username', username);
    await fill('#password', loginPassword);
    await click('Masuk');
  }
  await send('Page.enable');
  await loadPage('Page.navigate', { url: `${origin}/tickets` });
  await login();
  await see('14 laporan');
  await see('Perpustakaan');
  const { cookies } = await send('Network.getCookies', { urls: [`${origin}/api/portal/auth/me`] });
  const session = cookies.find((cookie) => cookie.name === 'tuntashq_reporter');
  assert.ok(session?.httpOnly);
  assert.equal(session.path, '/api/portal');
  assert.equal(session.sameSite, 'Strict');
  assert.equal(await evaluate('localStorage.length + sessionStorage.length'), 0);
  await loadPage('Page.reload');
  await see('14 laporan');
  await click('Berikutnya');
  await see('Halaman 2 dari 2');
  await see('Printer archive 100%_black');
  await select(0, 'Perpustakaan');
  await see('Halaman 1 dari 2');
  await select(1, 'in_progress');
  await see('1 laporan');
  await see('Network issue 1');
  await select(1, '');
  await see('14 laporan');
  await fill('#ticket-search', '%_');
  await click('Cari');
  await see('Printer archive 100%_black');
  await evaluate("document.querySelector('.ticket-link').click()");
  await see('Waktu laporan');
  await see('Gedung B');
  await send('Emulation.setDeviceMetricsOverride', {
    width: 375,
    height: 812,
    mobile: true,
    deviceScaleFactor: 1,
  });
  assert.equal(await evaluate('document.documentElement.scrollWidth <= innerWidth'), true);
  await evaluate("document.querySelector('.back-link').click()");
  await see('Printer archive 100%_black');
  await click('Keluar');
  await see('Nama pengguna');
  assert.equal(psql(['-Atc', 'SELECT count(*) FROM reporter_sessions']), '0');

  await login();
  await see('Riwayat laporan');
  psql(['-c', "UPDATE reporter_sessions SET expires_at=clock_timestamp()-interval '1 second'"]);
  await evaluate("window.dispatchEvent(new Event('focus'))");
  await see('Sesi Anda telah berakhir');
  await login();
  await see('Riwayat laporan');
  await click('Buat laporan');
  await see('Bagian Akademik');
  await fill('#report-problem', 'Web browser test printer');
  await fill('#report-location', 'Lab Browser');
  await click('Kirim laporan');
  await see('berhasil dikirim');
  await see('Formulir web');
  assert.equal(await evaluate('document.documentElement.scrollWidth <= innerWidth'), true);
  assert.equal(await evaluate("document.body.innerText.includes('Edit laporan')"), false);
  assert.equal(await evaluate("document.body.innerText.includes('Hapus laporan')"), false);
  const webTicketID = await evaluate("location.pathname.split('/').at(-1)");
  assert.match(webTicketID, /^[0-9a-f-]{36}$/);
  assert.equal(
    await evaluate(
      `fetch('/api/tickets/${webTicketID}', { method: 'DELETE' }).then(res => res.status)`,
    ),
    401,
  );

  await loadPage('Page.navigate', { url: `${origin}/admin/tickets/${webTicketID}` });
  await see('Masuk admin');
  await fill('#username', 'admin');
  await fill('#password', password);
  await click('Masuk');
  await see('Web browser test printer');
  await click('Edit laporan');
  await fill('#report-location', 'Lab Browser Baru');
  await click('Simpan perubahan');
  await see('Lab Browser Baru');
  await fill('#action-details', 'Printer repaired');
  await click('Selesaikan laporan');
  await see('Printer repaired');
  await click('Hapus laporan');
  await click('Ya, hapus laporan');
  await see('Kelola laporan');
  await until(
    () => evaluate("Boolean(document.querySelector('.tickets-table'))"),
    'updated admin list',
  );
  assert.equal(
    await evaluate("document.body.innerText.includes('Web browser test printer')"),
    false,
  );
  await click('Keluar');
  await see('Masuk admin');
  assert.equal(
    psql(['-Atc', 'SELECT count(*) FROM admin_sessions WHERE expires_at>clock_timestamp()']),
    '1',
  );
  await loadPage('Page.navigate', { url: `${origin}/tickets/${webTicketID}` });
  await see('Laporan tidak ditemukan');

  await api(`/api/reporters/${reporter.id}`, 'PATCH', { active: false }, admin.token);
  await evaluate("window.dispatchEvent(new Event('focus'))");
  await see('Sesi Anda telah berakhir');
  assert.equal(psql(['-Atc', 'SELECT count(*) FROM reporter_sessions']), '0');
  console.log(
    'PASS: Chromium → Vite → Go → PostgreSQL. Login, refresh, shared list/detail, filters, literal search, pagination, mobile detail, logout, expiry, revocation.',
  );
} finally {
  connection?.close();
  if (child.exitCode === null && child.pid) {
    const exited = once(child, 'exit');
    child.kill();
    await Promise.race([exited, delay(3000)]);
  }
  await rm(profile, { recursive: true, force: true, maxRetries: 3 }).catch(() => {});
}
