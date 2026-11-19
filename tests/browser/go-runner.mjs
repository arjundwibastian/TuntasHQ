// Starts an isolated real Go/PG host and the unchanged Vite app. Browser responses are never mocked.
import process from 'node:process';
import console from 'node:console';
import { setTimeout, clearTimeout } from 'node:timers';
import { spawn, spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';

const root = process.cwd();
const out = resolve(root, '.test-data/go-browser');
mkdirSync(out, { recursive: true });
const executable = resolve(out, process.platform === 'win32' ? 'fixture.exe' : 'fixture');
const built = spawnSync('go', ['build', '-o', executable, './tests/fixtures/portal-server'], {
  cwd: root,
  encoding: 'utf8',
  windowsHide: true,
});
if (built.status !== 0)
  throw new Error(
    'Go fixture build failed; run go build ./tests/fixtures/portal-server for diagnostics.',
  );
const host = spawn(executable, [], {
  cwd: root,
  stdio: ['pipe', 'pipe', 'pipe'],
  windowsHide: true,
});
let hostLog = '';
let vite;
let chrome;
host.stderr.on('data', (chunk) => {
  hostLog += String(chunk);
});
const stopped = new Promise((resolveExit) => host.once('close', resolveExit));
async function readyHost() {
  await new Promise((resolveReady, reject) => {
    let buffer = '';
    const deadline = setTimeout(() => reject(new Error('Go fixture startup timed out')), 60000);
    host.stdout.on('data', (chunk) => {
      buffer += String(chunk);
      if (buffer.includes('"ready":true')) {
        clearTimeout(deadline);
        resolveReady();
      }
    });
    host.once('close', () => {
      clearTimeout(deadline);
      reject(
        new Error(
          'Go fixture setup failed; PostgreSQL/API/browser verification is blocked. See .test-data/go-browser/host.log.',
        ),
      );
    });
    host.once('error', () => {
      clearTimeout(deadline);
      reject(new Error('Go fixture could not launch'));
    });
  });
}
try {
  await readyHost();
  vite = spawn(process.execPath, ['node_modules/vite/bin/vite.js', '--host', 'localhost'], {
    cwd: resolve(root, 'frontend'),
    stdio: ['ignore', 'pipe', 'pipe'],
    windowsHide: true,
  });
  let viteLog = '';
  vite.stdout.on('data', (chunk) => {
    viteLog += String(chunk);
  });
  vite.stderr.on('data', (chunk) => {
    viteLog += String(chunk);
  });
  let available = false;
  for (let i = 0; i < 60; i++) {
    try {
      const response = await globalThis.fetch('http://localhost:5173/', {
        signal: globalThis.AbortSignal.timeout(1000),
      });
      if (response.ok) {
        available = true;
        break;
      }
    } catch {
      /* Wait for startup; never claim success from a log line. */
    }
    await delay(250);
  }
  writeFileSync(resolve(out, 'vite.log'), viteLog);
  if (!available) throw new Error('Actual Vite browser origin is unreachable');
  const candidates = [
    process.env.CHROME_PATH,
    'C:/Program Files/Google/Chrome/Application/chrome.exe',
    'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
    '/usr/bin/google-chrome',
    '/usr/bin/chromium',
    '/usr/bin/chromium-browser',
  ].filter(Boolean);
  const browser = candidates.find(existsSync);
  if (!browser) throw new Error('Set CHROME_PATH to an installed Chromium browser');
  chrome = spawn(
    browser,
    [
      '--headless=new',
      '--disable-gpu',
      '--no-first-run',
      '--no-default-browser-check',
      `--user-data-dir=${resolve(out, 'profile')}`,
      '--dump-dom',
      '--timeout=65000',
      '--virtual-time-budget=60000',
      'http://localhost:5173/tests/go-browser.html',
    ],
    { stdio: ['ignore', 'pipe', 'pipe'], windowsHide: true },
  );
  let html = '';
  let browserLog = '';
  chrome.stdout.on('data', (chunk) => {
    html += String(chunk);
  });
  chrome.stderr.on('data', (chunk) => {
    browserLog += String(chunk);
  });
  await new Promise((resolveExit, reject) => {
    const timeout = setTimeout(() => {
      chrome.kill();
      reject(new Error('Actual browser-to-Go checks timed out'));
    }, 75000);
    chrome.once('close', () => {
      clearTimeout(timeout);
      resolveExit();
    });
    chrome.once('error', () => {
      clearTimeout(timeout);
      reject(new Error('Chromium could not start'));
    });
  });
  writeFileSync(resolve(out, 'result.html'), html);
  writeFileSync(resolve(out, 'browser.log'), browserLog);
  if (!/<div id="test-results"[^>]*data-result="passed"/.test(html))
    throw new Error(
      'Actual browser-to-Go flows did not pass; inspect .test-data/go-browser/result.html',
    );
  console.log(
    'PASS: actual unchanged frontend login/reload/list/detail/history/search/filters/pagination/mobile/logout/expiry/revocation against Go + PostgreSQL.',
  );
} finally {
  writeFileSync(resolve(out, 'host.log'), hostLog);
  chrome?.kill();
  vite?.kill();
  if (!host.killed && host.exitCode === null) {
    const cleanup = setTimeout(() => host.kill(), 12000);
    host.stdin.on('error', () => {});
    host.stdin.end('stop\n');
    await stopped;
    clearTimeout(cleanup);
  }
}
