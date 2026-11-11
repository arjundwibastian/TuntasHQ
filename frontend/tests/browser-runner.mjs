// Dependency-free Chromium runner. Requires `npm run dev` in another terminal.
import { spawn } from 'node:child_process';
import process from 'node:process';
import console from 'node:console';
import { setTimeout, clearTimeout } from 'node:timers';
import { existsSync, mkdirSync, writeFileSync } from 'node:fs';
const candidates = [
  process.env.CHROME_PATH,
  'C:/Program Files/Google/Chrome/Application/chrome.exe',
  'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
  '/usr/bin/google-chrome',
  '/usr/bin/chromium',
  '/usr/bin/chromium-browser',
].filter(Boolean);
const chrome = candidates.find((path) => existsSync(path));
if (!chrome) throw new Error('Set CHROME_PATH to an installed Chromium browser.');
mkdirSync('test-results', { recursive: true });
const child = spawn(
  chrome,
  [
    '--headless=new',
    '--disable-gpu',
    '--no-first-run',
    '--no-default-browser-check',
    `--user-data-dir=${process.cwd()}/test-results/chrome-profile`,
    '--dump-dom',
    '--timeout=30000',
    '--virtual-time-budget=15000',
    'http://localhost:5173/tests/browser.html',
  ],
  { windowsHide: true },
);
let output = '';
let errors = '';
child.stdout.on('data', (chunk) => {
  output += String(chunk);
});
child.stderr.on('data', (chunk) => {
  errors += String(chunk);
});
const deadline = setTimeout(() => {
  child.kill();
}, 45000);
child.on('error', (error) => {
  clearTimeout(deadline);
  console.error(error.message);
  process.exitCode = 1;
});
child.on('close', () => {
  clearTimeout(deadline);
  writeFileSync('test-results/browser.html', output);
  const result = /<div id="test-results"[^>]*data-result="passed"[^>]*>([^<]+)/.exec(output);
  if (result) console.log(result[1]);
  else {
    console.error(
      'Browser checks did not pass. See test-results/browser.html.\n' + errors.slice(-1200),
    );
    process.exitCode = 1;
  }
});
