import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';
import { renderToStaticMarkup } from 'react-dom/server';
import { MemoryRouter } from 'react-router';
import { TicketList } from '../src/tickets/TicketList';
import { TicketFilters } from '../src/tickets/TicketFilters';
import { StatusBadge } from '../src/ui/StatusBadge';
import { ErrorState, Loading } from '../src/ui/Feedback';
import { ApiError, request, sessionExpiredEvent } from '../src/api/client';
import { formatDate, type Ticket } from '../src/tickets/types';
const ticket: Ticket = {
  id: 'sample-id',
  reference: 'THQ-00000001',
  department_name: 'Akademik',
  problem: 'Printer <script>\nTidak mencetak',
  location: 'Gedung A',
  status: 'in_progress',
  created_at: '2026-11-11T01:30:00.000Z',
  updated_at: '2026-11-11T01:30:00.000Z',
  resolved_at: null,
};
const originalFetch = globalThis.fetch;
afterEach(() => {
  globalThis.fetch = originalFetch;
});
void test('status words remain available independent of color; times use Jakarta and Indonesian conventions', () => {
  for (const [status, label] of [
    ['open', 'Terbuka'],
    ['in_progress', 'Diproses'],
    ['resolved', 'Selesai'],
  ] as const)
    assert.match(renderToStaticMarkup(<StatusBadge status={status} />), new RegExp(label));
  assert.match(formatDate(ticket.created_at), /11 Nov 2026.*08[.:]30 WIB/);
});
void test('table and mobile cards preserve essential fields, escape content and link to the exact query', () => {
  const html = renderToStaticMarkup(
    <MemoryRouter>
      <TicketList tickets={[ticket]} selected={ticket.id} query="?status=open&amp;page=2" />
    </MemoryRouter>,
  );
  for (const label of [
    'Tiket',
    'Kendala',
    'Bagian',
    'Lokasi',
    'Status',
    'Dibuat',
    'Akademik',
    'Gedung A',
    'Diproses',
  ])
    assert.ok(html.includes(label));
  assert.ok(html.includes('aria-current="page"'));
  assert.ok(html.includes('/tickets/sample-id?status=open'));
  assert.ok(!html.includes('<script>'));
  assert.ok(html.includes('ticket-cards'));
});
void test('filters use server-provided historical labels; feedback is announced and offers retry', () => {
  const html = renderToStaticMarkup(
    <TicketFilters
      q="printer"
      status="open"
      department=""
      departments={['Arsip lama', 'Perpustakaan']}
      change={() => {}}
    />,
  );
  assert.ok(html.includes('Arsip lama'));
  assert.ok(html.includes('Perpustakaan'));
  assert.ok(html.includes('maxLength="200"'));
  assert.ok(html.includes('role="search"'));
  assert.ok(renderToStaticMarkup(<Loading />).includes('role="status"'));
  assert.ok(
    renderToStaticMarkup(<ErrorState message="Koneksi gagal" onRetry={() => {}} />).includes(
      'role="alert"',
    ),
  );
});
void test('API uses same-origin cookies and custom mutation header, never bearer tokens or browser storage', async () => {
  let options: RequestInit | undefined;
  let path: string | URL | Request | undefined;
  globalThis.fetch = async (url, init) => {
    path = url;
    options = init;
    return Response.json({ ok: true });
  };
  assert.deepEqual(await request('/auth/login', { method: 'POST', body: '{}' }, true), {
    ok: true,
  });
  assert.equal(path, '/api/portal/auth/login');
  assert.equal(options?.credentials, 'same-origin');
  const headers = new Headers(options?.headers);
  assert.equal(headers.get('x-tuntashq-request'), '1');
  assert.equal(headers.get('authorization'), null);
});
void test('authentication failures announce expiry; anonymous login errors and aborted stale reads do not', async () => {
  const target = new EventTarget();
  Object.defineProperty(globalThis, 'window', { value: target, configurable: true });
  let expires = 0;
  target.addEventListener(sessionExpiredEvent, () => {
    expires++;
  });
  globalThis.fetch = async () => new Response(null, { status: 401 });
  await assert.rejects(request('/tickets'), ApiError);
  assert.equal(expires, 1);
  await assert.rejects(request('/auth/login', {}, true), ApiError);
  assert.equal(expires, 1);
  const abort = new AbortController();
  abort.abort();
  await assert.rejects(request('/tickets', { signal: abort.signal }), ApiError);
  assert.equal(expires, 1);
});
