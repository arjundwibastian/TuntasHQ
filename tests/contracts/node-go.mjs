// Compare actual wire responses on TWO fresh databases; never share a live queue.
import process from 'node:process';
import console from 'node:console';
import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { mkdirSync } from 'node:fs';
import { resolve } from 'node:path';
import { setTimeout, clearTimeout } from 'node:timers';
import { Pool } from 'pg';

const raw = process.env.TEST_DATABASE_URL;
if (!raw || !new globalThis.URL(raw).pathname.endsWith('_test'))
  throw new Error(
    'TEST_DATABASE_URL must name an isolated _test database; parity role also needs CREATEDB.',
  );
const root = process.cwd();
const admin = new Pool({ connectionString: raw, connectionTimeoutMillis: 5000 });
const created = [],
  children = [];
const buildDir = resolve(root, '.test-data/contracts');
mkdirSync(buildDir, { recursive: true });
const executable = resolve(buildDir, process.platform === 'win32' ? 'go-host.exe' : 'go-host');
const build = spawnSync('go', ['build', '-o', executable, './tests/fixtures/portal-server'], {
  cwd: root,
  encoding: 'utf8',
  windowsHide: true,
});
if (build.status !== 0) throw new Error('Go contract fixture does not build');
function launch(command, args, env) {
  const child = spawn(command, args, {
    cwd: root,
    env: { ...process.env, ...env },
    stdio: ['pipe', 'pipe', 'pipe'],
    windowsHide: true,
  });
  children.push(child);
  return new Promise((resolveReady, reject) => {
    let stdout = '';
    const timer = setTimeout(() => reject(new Error('Runtime fixture startup timed out')), 60000);
    child.stdout.on('data', (chunk) => {
      stdout += String(chunk);
      if (stdout.includes('"ready":true')) {
        clearTimeout(timer);
        resolveReady(child);
      }
    });
    child.stderr.resume();
    child.once('close', () => {
      clearTimeout(timer);
      reject(new Error('Runtime fixture setup failed; private diagnostics withheld'));
    });
    child.once('error', () => {
      clearTimeout(timer);
      reject(new Error('Runtime fixture launch failed'));
    });
  });
}
const origin = { Origin: 'http://localhost:5173', 'X-TuntasHQ-Request': '1' };
function normalized(value, key = '') {
  if (Array.isArray(value)) return value.map((v) => normalized(v));
  if (value && typeof value === 'object')
    return Object.fromEntries(
      Object.keys(value)
        .sort()
        .map((k) => [k, normalized(value[k], k)]),
    );
  if (typeof value === 'string' && /^[0-9a-f]{8}-[0-9a-f-]{27}$/i.test(value)) return '<uuid>';
  if (
    typeof value === 'string' &&
    /^(created_at|updated_at|resolved_at|phone_bound_at|expiresAt)$/.test(key)
  ) {
    assert.match(value, /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z$/);
    return '<timestamp>';
  }
  if (typeof value === 'string' && key === 'token') {
    assert.match(value, /^[a-f0-9]{64}$/);
    return '<opaque-token>';
  }
  return value;
}
async function request(base, method, path, body, headers = {}) {
  const response = await globalThis.fetch(base + path, {
    method,
    headers: { ...headers, ...(body === undefined ? {} : { 'Content-Type': 'application/json' }) },
    ...(body === undefined ? {} : { body: JSON.stringify(body) }),
    signal: globalThis.AbortSignal.timeout(15000),
  });
  const text = await response.text();
  return {
    status: response.status,
    body: text ? JSON.parse(text) : null,
    cookie: response.headers.get('set-cookie'),
  };
}
function cookieAttributes(cookie) {
  if (!cookie) return null;
  const parts = cookie.split(';').map((p) => p.trim());
  assert.match(parts[0], /^tuntashq_reporter=/);
  return parts
    .slice(1)
    .map((p) => (p.startsWith('Expires=') ? 'Expires=<date>' : p))
    .sort();
}
let checks = 0;
async function equivalent(a, b, method, pathA, pathB, body, headersA = {}, headersB = {}) {
  const [left, right] = await Promise.all([
    request(a, method, pathA, body, headersA),
    request(b, method, pathB ?? pathA, body, headersB),
  ]);
  try {
    assert.equal(right.status, left.status);
    assert.deepEqual(normalized(right.body), normalized(left.body));
    assert.deepEqual(cookieAttributes(right.cookie), cookieAttributes(left.cookie));
  } catch {
    throw new Error(`Wire parity mismatch: ${method} ${pathA}; response bodies withheld`);
  }
  checks++;
  return [left, right];
}
try {
  const urls = [];
  for (const runtime of ['node', 'go']) {
    const name = `parity_${runtime}_${randomUUID().replaceAll('-', '')}_test`;
    try {
      await admin.query(`CREATE DATABASE ${name}`);
    } catch {
      throw new Error(
        'Isolated PostgreSQL parity setup blocked; verify local access and CREATEDB permission',
      );
    }
    created.push(name);
    const url = new globalThis.URL(raw);
    url.pathname = '/' + name;
    urls.push(url.toString());
  }
  await launch(process.execPath, ['--import', 'tsx', 'tests/fixtures/node-host.mjs'], {
    TEST_DATABASE_URL: urls[0],
    FIXTURE_PORT: '3001',
  });
  await launch(executable, [], { TEST_DATABASE_URL: urls[1], FIXTURE_PORT: '3002' });
  const a = 'http://127.0.0.1:3001',
    b = 'http://127.0.0.1:3002';
  for (const path of ['/health', '/api/reporters', '/api/portal/tickets'])
    await equivalent(a, b, 'GET', path, undefined, undefined);
  const [adminA, adminB] = await equivalent(a, b, 'POST', '/api/auth/login', undefined, {
    username: 'admin',
    password: 'Synthetic-test-password',
  });
  const ah = { Authorization: `Bearer ${adminA.body.token}` },
    bh = { Authorization: `Bearer ${adminB.body.token}` };
  const [loginA, loginB] = await equivalent(
    a,
    b,
    'POST',
    '/api/portal/auth/login',
    undefined,
    { username: 'reporter.migration', password: 'Synthetic-reporter-password' },
    origin,
    origin,
  );
  const ac = { Cookie: loginA.cookie.split(';')[0] },
    bc = { Cookie: loginB.cookie.split(';')[0] };
  for (const query of [
    '',
    '?page=2&limit=12',
    '?q=Unik-07',
    '?q=%25_',
    '?q=%5C',
    '?status=open&department=Arsip',
    '?page=999&limit=12',
    '?other=1',
    '?limit=101',
    '?status=bad',
  ])
    await equivalent(a, b, 'GET', '/api/portal/tickets' + query, undefined, undefined, ac, bc);
  await equivalent(a, b, 'GET', '/api/portal/auth/me', undefined, undefined, ac, bc);
  const [rowsA, rowsB] = await equivalent(
    a,
    b,
    'GET',
    '/api/tickets?limit=1',
    undefined,
    undefined,
    ah,
    bh,
  );
  const idA = rowsA.body.data[0].id,
    idB = rowsB.body.data[0].id;
  await equivalent(
    a,
    b,
    'GET',
    `/api/portal/tickets/${idA}`,
    `/api/portal/tickets/${idB}`,
    undefined,
    ac,
    bc,
  );
  await equivalent(
    a,
    b,
    'POST',
    `/api/tickets/${idA}/actions`,
    `/api/tickets/${idB}/actions`,
    { details: 'Parity ordinary work' },
    ah,
    bh,
  );
  const [resolvedA, resolvedB] = await equivalent(
    a,
    b,
    'POST',
    `/api/tickets/${idA}/resolve`,
    `/api/tickets/${idB}/resolve`,
    { details: 'Parity fixed and tested' },
    ah,
    bh,
  );
  await equivalent(
    a,
    b,
    'POST',
    `/api/tickets/${idA}/resolve`,
    `/api/tickets/${idB}/resolve`,
    { details: 'Must conflict' },
    ah,
    bh,
  );
  await equivalent(
    a,
    b,
    'DELETE',
    `/api/tickets/${idA}/actions/${resolvedA.body.id}`,
    `/api/tickets/${idB}/actions/${resolvedB.body.id}`,
    undefined,
    ah,
    bh,
  );
  await equivalent(a, b, 'GET', `/api/tickets/${idA}`, `/api/tickets/${idB}`, undefined, ah, bh);
  await equivalent(
    a,
    b,
    'PATCH',
    `/api/tickets/${idA}`,
    `/api/tickets/${idB}`,
    { problem: 'Forbidden' },
    ah,
    bh,
  );
  for (const body of [
    { username: 'reporter.migration', password: 'wrong' },
    { username: '??', password: 'anything' },
  ])
    await equivalent(a, b, 'POST', '/api/portal/auth/login', undefined, body, origin, origin);
  const input = {
    departmentName: 'New parity',
    phone: '+6281234567899',
    username: 'parity.new',
    password: 'Synthetic-parity-password',
  };
  const [reporterA, reporterB] = await equivalent(
    a,
    b,
    'POST',
    '/api/reporters',
    undefined,
    input,
    ah,
    bh,
  );
  await equivalent(
    a,
    b,
    'PATCH',
    `/api/reporters/${reporterA.body.id}`,
    `/api/reporters/${reporterB.body.id}`,
    { departmentName: 'Updated parity' },
    ah,
    bh,
  );
  await equivalent(a, b, 'GET', '/api/reporters', undefined, undefined, ah, bh);
  await equivalent(
    a,
    b,
    'DELETE',
    `/api/reporters/${reporterA.body.id}`,
    `/api/reporters/${reporterB.body.id}`,
    undefined,
    ah,
    bh,
  );
  await equivalent(
    a,
    b,
    'POST',
    '/api/portal/auth/logout',
    undefined,
    undefined,
    { ...origin, ...ac },
    { ...origin, ...bc },
  );
  await equivalent(a, b, 'GET', '/api/portal/tickets', undefined, undefined, ac, bc);
  console.log(`PASS: ${checks} Node/Go wire comparisons on separate disposable databases.`);
} finally {
  for (const child of children.reverse())
    if (child.exitCode === null) {
      await new Promise((resolveExit) => {
        const timer = setTimeout(() => child.kill(), 12000);
        child.once('close', () => {
          clearTimeout(timer);
          resolveExit();
        });
        child.stdin.on('error', () => {});
        child.stdin.end('stop\n');
      });
    }
  for (const name of created.reverse()) {
    if (!/^parity_(node|go)_[a-f0-9]{32}_test$/.test(name)) {
      console.error('Refused an unexpected database cleanup target');
      process.exitCode = 1;
      continue;
    }
    try {
      await admin.query(`DROP DATABASE ${name} WITH (FORCE)`);
    } catch {
      console.error('Disposable parity database cleanup failed; inspect local PostgreSQL');
      process.exitCode = 1;
    }
  }
  await admin.end();
}
