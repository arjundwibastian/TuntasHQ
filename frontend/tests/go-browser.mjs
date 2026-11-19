/* global document, setTimeout, fetch */
// Actual app + actual Go API + actual PostgreSQL. No fetch interception or fixture responses.
const frame = document.querySelector('#portal');
const result = document.querySelector('#test-results');
const steps = document.querySelector('#steps');
const username = 'reporter.migration';
let password = 'Synthetic-reporter-password';
const doc = () => frame.contentDocument;
const visible = (element) => Boolean(element && element.getClientRects().length);
const delay = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
async function wait(check, label) {
  const deadline = Date.now() + 15000;
  while (Date.now() < deadline) {
    if (check()) return;
    await delay(50);
  }
  throw new Error(`Timed out: ${label}`);
}
function mark(label) {
  const item = document.createElement('li');
  item.textContent = `PASS: ${label}`;
  steps.append(item);
}
function enter(selector, value) {
  const element = doc().querySelector(selector);
  if (!element) throw new Error(`Missing control ${selector}`);
  element.value = value;
  element.dispatchEvent(new frame.contentWindow.Event('input', { bubbles: true }));
}
async function login() {
  await wait(() => doc()?.querySelector('#username'), 'login screen');
  enter('#username', username);
  enter('#password', password);
  doc().querySelector('form').requestSubmit();
  await wait(() => doc().querySelector('.history-page'), 'successful real Go login');
  await ready();
}
async function ready() {
  await wait(
    () => doc()?.querySelector('.results-heading p')?.textContent.includes('tiket'),
    'ticket API response',
  );
}
async function select(selector, value) {
  const element = doc().querySelector(selector);
  const setter = Object.getOwnPropertyDescriptor(
    frame.contentWindow.HTMLSelectElement.prototype,
    'value',
  ).set;
  setter.call(element, value);
  element.dispatchEvent(new frame.contentWindow.Event('change', { bubbles: true }));
  const parameter = selector === '#status-filter' ? 'status' : 'department';
  await wait(
    () =>
      (new frame.contentWindow.URLSearchParams(frame.contentWindow.location.search).get(
        parameter,
      ) ?? '') === value,
    `${parameter} navigation`,
  );
  await ready();
}
function clickText(text) {
  const element = [...doc().querySelectorAll('button')].find(
    (button) => visible(button) && button.textContent.trim() === text,
  );
  if (!element) throw new Error(`Missing button ${text}`);
  element.click();
}
async function api(path, init = {}) {
  const response = await fetch(`/api${path}`, {
    ...init,
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', 'X-TuntasHQ-Request': '1', ...init.headers },
  });
  if (!response.ok) throw new Error(`Fixture API returned ${response.status}`);
  return response.status === 204 ? null : response.json();
}
try {
  await wait(() => doc()?.querySelector('#username'), 'unauthenticated redirect');
  enter('#username', username);
  enter('#password', 'wrong');
  doc().querySelector('form').requestSubmit();
  await wait(
    () => doc().querySelector('.form-error')?.textContent.includes('tidak valid'),
    'invalid real credentials',
  );
  mark('Invalid credentials rejected by Go');
  await login();
  mark('React login and ticket list use Go');
  frame.contentWindow.location.reload();
  await wait(() => doc()?.querySelector('.history-page'), 'session restore after reload');
  await ready();
  mark('HttpOnly session survives refresh');
  const list = await api('/portal/tickets?limit=12');
  if (
    list.total !== 25 ||
    list.data.length !== 12 ||
    list.data.some((ticket) => 'actions' in ticket || 'reporter_id' in ticket)
  )
    throw new Error('Unsafe or incorrect real list DTO');
  const link = [...doc().querySelectorAll('a[href^="/tickets/"]')].find(visible);
  link.click();
  await wait(() => doc().querySelector('.detail-fields'), 'real detail response');
  mark('Shared list/detail uses the safe Go DTO');
  frame.contentWindow.history.back();
  await wait(() => !doc().querySelector('.detail-panel'), 'browser back');
  frame.contentWindow.history.forward();
  await wait(() => doc().querySelector('.detail-fields'), 'browser forward');
  doc().querySelector('a[aria-label="Tutup detail, kembali ke riwayat"]').click();
  await wait(() => !doc().querySelector('.detail-panel'), 'close detail');
  mark('Back, forward and detail navigation');
  enter('#ticket-search', 'Unik-07');
  doc().querySelector('form[role="search"]').requestSubmit();
  await wait(
    () => doc().querySelector('.results-heading p')?.textContent.startsWith('1 tiket'),
    'server search',
  );
  mark('Search reaches Go over the Vite proxy');
  enter('#ticket-search', '');
  doc().querySelector('form[role="search"]').requestSubmit();
  await wait(
    () => doc().querySelector('.results-heading p')?.textContent.startsWith('25 tiket'),
    'clear search',
  );
  await select('#status-filter', 'open');
  await wait(() => frame.contentWindow.location.search.includes('status=open'), 'status URL');
  await select('#department-filter', 'Arsip');
  await wait(
    () => frame.contentWindow.location.search.includes('department=Arsip'),
    'department URL',
  );
  const filtered = await api('/portal/tickets?status=open&department=Arsip');
  if (
    !filtered.data.length ||
    filtered.data.some((ticket) => ticket.status !== 'open' || ticket.department_name !== 'Arsip')
  )
    throw new Error('Combined filters incorrect');
  mark('Status and historical department filters');
  await select('#status-filter', '');
  await select('#department-filter', '');
  await wait(
    () => doc().querySelector('.results-heading p')?.textContent.startsWith('25 tiket'),
    'all results',
  );
  clickText('Berikutnya');
  await wait(
    () => doc().querySelector('.pagination span')?.textContent.includes('Halaman 2'),
    'page 2',
  );
  mark('Pagination');
  frame.width = '768';
  await delay(100);
  if (doc().documentElement.scrollWidth > 770) throw new Error('Tablet page overflow');
  frame.width = '375';
  await delay(100);
  await wait(() => visible(doc().querySelector('.ticket-cards')), 'mobile cards');
  const mobileLink = [...doc().querySelectorAll('a[href^="/tickets/"]')].find(visible);
  mobileLink.click();
  await wait(() => doc().querySelector('.detail-fields'), 'mobile detail');
  mark('Tablet/mobile existing layouts and detail');
  frame.width = '1440';
  clickText('Keluar');
  await wait(() => doc()?.querySelector('#username'), 'logout');
  mark('Logout revokes the real session');
  await login();
  await api('/__migration_fixture__/expire', {
    method: 'POST',
    headers: { 'X-TuntasHQ-Fixture': 'integration-only' },
  });
  frame.contentWindow.dispatchEvent(new frame.contentWindow.Event('focus'));
  await wait(() => doc()?.querySelector('#username'), 'expired session');
  mark('Actual database expiry returns the portal to login');
  await login();
  const administrator = await api('/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username: 'admin', password: 'Synthetic-test-password' }),
  });
  const reporters = await api('/reporters', {
    headers: { Authorization: `Bearer ${administrator.token}` },
  });
  const reporter = reporters.data.find((row) => row.username === username);
  password = 'Changed-synthetic-reporter-password';
  await api(`/reporters/${reporter.id}`, {
    method: 'PATCH',
    headers: { Authorization: `Bearer ${administrator.token}` },
    body: JSON.stringify({ password }),
  });
  frame.contentWindow.dispatchEvent(new frame.contentWindow.Event('focus'));
  await wait(() => doc()?.querySelector('#username'), 'password revocation');
  mark('Admin password change revokes the open browser session');
  await login();
  await api(`/reporters/${reporter.id}`, {
    method: 'PATCH',
    headers: { Authorization: `Bearer ${administrator.token}` },
    body: JSON.stringify({ active: false }),
  });
  frame.contentWindow.dispatchEvent(new frame.contentWindow.Event('focus'));
  await wait(() => doc()?.querySelector('#username'), 'deactivation');
  mark('Admin deactivation removes browser access');
  await api(`/reporters/${reporter.id}`, {
    method: 'PATCH',
    headers: { Authorization: `Bearer ${administrator.token}` },
    body: JSON.stringify({ active: true }),
  });
  const oldSession = await fetch('/api/portal/auth/me', { credentials: 'same-origin' });
  if (oldSession.status !== 401) throw new Error('Reactivation restored a revoked session');
  result.dataset.result = 'passed';
  result.textContent =
    'PASS: actual React → Vite proxy → Go → PostgreSQL browser flows; no API mocks.';
} catch (error) {
  result.dataset.result = 'failed';
  result.textContent = `FAIL: ${error instanceof Error ? error.message : 'browser flow failed'}`;
}
