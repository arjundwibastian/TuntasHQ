import assert from 'node:assert/strict';
import test from 'node:test';
import { renderToStaticMarkup } from 'react-dom/server';
import { ApiError, portal, unauthorized } from '../src/api';
import { dateLabel, Feedback, StatusBadge } from '../src/ui';

test('displays WIB timestamps and each localized status', () => {
  assert.match(dateLabel('2026-11-21T17:30:00Z'), /22 Nov 2026.*00[.:]30 WIB/);
  assert.match(renderToStaticMarkup(<StatusBadge status="open" />), /Terbuka/);
  assert.match(renderToStaticMarkup(<StatusBadge status="in_progress" />), /Diproses/);
  assert.match(renderToStaticMarkup(<StatusBadge status="resolved" />), /Selesai/);
  assert.match(renderToStaticMarkup(<Feedback title="Memuat" loading />), /role="status"/);
});

test('unwraps the resource envelope with same-origin credentials and CSRF header', async (t) => {
  const mock = t.mock.method(globalThis, 'fetch', async (path: string, init: RequestInit) => {
    assert.equal(path, '/api/portal/auth/login');
    assert.equal(init.credentials, 'same-origin');
    assert.equal(init.cache, 'no-store');
    assert.equal(new Headers(init.headers).get('X-TuntasHQ-Request'), '1');
    assert.equal(new Headers(init.headers).has('Authorization'), false);
    assert.deepEqual(JSON.parse(String(init.body)), { username: 'tester', password: 'fixture' });
    return Response.json({ data: { id: 'id', username: 'tester', department_name: 'IT' } });
  });
  assert.equal((await portal.login('tester', 'fixture')).department_name, 'IT');
  assert.equal(mock.mock.callCount(), 1);
});

test('classifies 401 and accepts an empty logout response', async (t) => {
  t.mock.method(globalThis, 'fetch', async (path: string) =>
    path.endsWith('/logout')
      ? new Response(null, { status: 204 })
      : Response.json({ error: { code: 'unauthorized' } }, { status: 401 }),
  );
  await assert.rejects(portal.me(), (error) => unauthorized(error) && error instanceof ApiError);
  assert.equal(await portal.logout(), undefined);
});
