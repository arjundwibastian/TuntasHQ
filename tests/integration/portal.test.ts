import assert from 'node:assert/strict';
import { afterEach, beforeEach, test } from 'node:test';
import { z } from 'zod';
import { Fixture, phone, testConfig } from './fixture.js';
import { AppError } from '../../src/shared/errors/app-error.js';

let fixture: Fixture;
beforeEach(async () => {
  fixture = await Fixture.create();
});
afterEach(async () => {
  if (fixture) await fixture.close();
});
const password = 'Synthetic-reporter-password';
const username = `reporter.${phone.slice(1)}`;
const unauthorized = (error: unknown): boolean => error instanceof AppError && error.status === 401;
const safeFields = [
  'id',
  'reference',
  'department_name',
  'problem',
  'location',
  'status',
  'created_at',
  'updated_at',
  'resolved_at',
].sort();
const accountSchema = z
  .object({ id: z.string(), username: z.string(), department_name: z.string() })
  .strict();
const listSchema = z.object({
  data: z.array(z.record(z.unknown())),
  total: z.number(),
  departments: z.array(z.string()),
  page: z.number(),
  limit: z.number(),
});
const mutationHeaders = {
  'Content-Type': 'application/json',
  Origin: testConfig.PORTAL_ORIGIN,
  'X-TuntasHQ-Request': '1',
};

void test('reporter HTTP login uses an opaque HttpOnly cookie; invalid credentials and unauthenticated reads fail', async () => {
  await fixture.reporter();
  const server = await fixture.serve();
  try {
    const call = (path: string, init?: RequestInit) =>
      fetch(`${server.url}/api/portal${path}`, init);
    for (const path of ['/auth/me', '/tickets', `/tickets/${crypto.randomUUID()}`])
      assert.equal((await call(path)).status, 401);
    const login = await call('/auth/login', {
      method: 'POST',
      headers: mutationHeaders,
      body: JSON.stringify({ username: ` ${username.toUpperCase()} `, password }),
    });
    assert.equal(login.status, 200);
    assert.equal(accountSchema.parse((await login.json()) as unknown).username, username);
    const setCookie = login.headers.get('set-cookie') ?? '';
    assert.match(setCookie, /HttpOnly/);
    assert.match(setCookie, /SameSite=Strict/);
    assert.match(setCookie, /Max-Age=3600/);
    assert.match(setCookie, /Path=\/api\/portal/);
    const cookie = setCookie.split(';')[0] ?? '';
    assert.equal((await call('/auth/me', { headers: { Cookie: cookie } })).status, 200);
    const stored = await fixture.pool.query<{ token_hash: string }>(
      'SELECT token_hash FROM reporter_sessions',
    );
    assert.equal(stored.rowCount, 1);
    assert.ok(!cookie.includes(stored.rows[0]?.token_hash ?? 'invalid'));
    for (const credentials of [
      { username, password: 'wrong' },
      { username: 'unknown', password },
      { username: '??', password },
    ]) {
      const result = await call('/auth/login', {
        method: 'POST',
        headers: mutationHeaders,
        body: JSON.stringify(credentials),
      });
      assert.equal(result.status, 401);
      assert.equal(
        JSON.stringify(await result.json()),
        JSON.stringify({
          error: { code: 'INVALID_CREDENTIALS', message: 'Username atau kata sandi tidak valid.' },
        }),
      );
    }
    await fixture.pool.query(
      "UPDATE reporter_sessions SET expires_at=clock_timestamp()-interval '1 second'",
    );
    const expired = await call('/tickets', { headers: { Cookie: cookie } });
    assert.equal(expired.status, 401);
    assert.match(expired.headers.get('set-cookie') ?? '', /Expires=Thu, 01 Jan 1970/);
  } finally {
    await server.close();
  }
});

void test('all departments share ticket history; explicit list/detail DTOs exclude actions and internal identities', async () => {
  const first = await fixture.reporter();
  const second = await fixture.reporter('+6281234567891');
  await fixture.application.reporters.update(second, { departmentName: 'Perpustakaan' });
  const ticket = await fixture.report();
  await fixture.application.tickets.addAction(
    ticket,
    'PRIVATE technician investigation',
    fixture.adminId,
  );
  await fixture.application.tickets.resolve(
    ticket,
    'PRIVATE final repair and checks',
    fixture.adminId,
  );
  const session = await fixture.application.portal.login('reporter.6281234567891', password);
  const server = await fixture.serve();
  try {
    const headers = { Cookie: `tuntashq_reporter=${session.token}` };
    const detail = await fetch(`${server.url}/api/portal/tickets/${ticket}`, { headers });
    assert.equal(detail.status, 200);
    const dto = (await detail.json()) as Record<string, unknown>;
    assert.deepEqual(Object.keys(dto).sort(), safeFields);
    assert.equal(dto.department_name, 'Akademik');
    assert.equal(dto.status, 'resolved');
    const list = listSchema.parse(
      (await (await fetch(`${server.url}/api/portal/tickets`, { headers })).json()) as unknown,
    );
    assert.equal(list.total, 1);
    assert.deepEqual(Object.keys(list.data[0] ?? {}).sort(), safeFields);
    assert.ok(!JSON.stringify(list).includes('PRIVATE'));
    assert.ok(!JSON.stringify(list).includes(first));
    await fixture.application.reporters.delete(first);
    const retained = await fetch(`${server.url}/api/portal/tickets/${ticket}`, { headers });
    assert.equal(retained.status, 200);
    assert.equal(
      ((await retained.json()) as { department_name: string }).department_name,
      'Akademik',
    );
    assert.deepEqual((await fixture.application.portal.list({ page: 1, limit: 10 })).departments, [
      'Akademik',
    ]);
    assert.equal((await fixture.application.tickets.get(ticket)).actions.length, 2);
  } finally {
    await server.close();
  }
});

void test('reporter cookies/tokens cannot authorize administrative reads or mutations and admin tokens cannot authorize portal', async () => {
  const id = await fixture.reporter();
  const ticket = await fixture.report();
  const session = await fixture.application.portal.login(username, password);
  const admin = await fixture.application.auth.login('admin', 'Synthetic-test-password');
  const server = await fixture.serve();
  try {
    const headers = {
      ...mutationHeaders,
      Cookie: `tuntashq_reporter=${session.token}`,
      Authorization: `Bearer ${session.token}`,
    };
    for (const [method, path] of [
      ['GET', '/api/reporters'],
      ['PATCH', `/api/reporters/${id}`],
      ['DELETE', `/api/reporters/${id}`],
      ['GET', `/api/tickets/${ticket}`],
      ['POST', `/api/tickets/${ticket}/actions`],
      ['POST', `/api/tickets/${ticket}/resolve`],
    ] as const)
      assert.equal((await fetch(`${server.url}${path}`, { method, headers })).status, 401);
    assert.equal(
      (
        await fetch(`${server.url}/api/portal/tickets`, {
          headers: { Authorization: `Bearer ${admin.token}` },
        })
      ).status,
      401,
    );
    assert.equal(
      (
        await fetch(`${server.url}/api/portal/tickets/${ticket}/resolve`, {
          method: 'POST',
          headers,
        })
      ).status,
      404,
    );
    assert.equal(
      (
        await fetch(`${server.url}/api/tickets/${ticket}`, {
          headers: { Authorization: `Bearer ${admin.token}` },
        })
      ).status,
      200,
    );
  } finally {
    await server.close();
  }
});

void test('deactivation revokes every session; reactivation cannot restore them, password changes leave WhatsApp enabled', async () => {
  const id = await fixture.reporter();
  const one = await fixture.application.portal.login(username, password);
  const two = await fixture.application.portal.login(username, password);
  await fixture.application.reporters.update(id, { active: false });
  for (const login of [one, two])
    await assert.rejects(fixture.application.portal.authenticate(login.token), unauthorized);
  await assert.rejects(fixture.application.portal.login(username, password), unauthorized);
  await fixture.application.reporters.update(id, { active: true });
  await assert.rejects(fixture.application.portal.authenticate(one.token), unauthorized);
  const fresh = await fixture.application.portal.login(username, password);
  await fixture.application.conversations.receive(fixture.message());
  await fixture.application.reporters.update(id, { password: 'New-synthetic-password' });
  assert.equal((await fixture.latest(id)).state, 'waiting_problem');
  assert.equal((await fixture.application.reporters.get(id)).active, true);
  await assert.rejects(fixture.application.portal.authenticate(fresh.token), unauthorized);
  await assert.rejects(fixture.application.portal.login(username, password), unauthorized);
  await fixture.application.portal.login(username, 'New-synthetic-password');
  await fixture.application.conversations.receive(
    fixture.message({ kind: 'text', text: 'Still authorized' }),
  );
  assert.equal((await fixture.latest(id)).state, 'waiting_location');
});

void test('logout revokes only its session and requires exact origin plus custom CSRF header', async () => {
  await fixture.reporter();
  const first = await fixture.application.portal.login(username, password);
  const second = await fixture.application.portal.login(username, password);
  const server = await fixture.serve();
  try {
    const url = `${server.url}/api/portal/auth/logout`;
    const cookie = `tuntashq_reporter=${first.token}`;
    for (const headers of [
      { Cookie: cookie },
      { ...mutationHeaders, Cookie: cookie, Origin: 'https://evil.example' },
      { Origin: testConfig.PORTAL_ORIGIN, Cookie: cookie },
    ])
      assert.equal((await fetch(url, { method: 'POST', headers })).status, 403);
    assert.equal(
      (await fetch(url, { method: 'POST', headers: { ...mutationHeaders, Cookie: cookie } }))
        .status,
      204,
    );
    await assert.rejects(fixture.application.portal.authenticate(first.token), unauthorized);
    await fixture.application.portal.authenticate(second.token);
    assert.equal(
      (
        await fetch(`${server.url}/api/portal/auth/login`, {
          method: 'POST',
          headers: { ...mutationHeaders, Origin: 'null' },
          body: JSON.stringify({ username, password }),
        })
      ).status,
      403,
    );
  } finally {
    await server.close();
  }
});

void test('account provisioning is explicit, normalizes unique usernames, preserves IDs, never returns password hashes', async () => {
  const legacy = await fixture.pool.query<{ id: string }>(
    "INSERT INTO reporters(department_name,phone) VALUES ('Legacy',$1) RETURNING id",
    [phone],
  );
  const id = legacy.rows[0]?.id;
  assert.ok(id);
  await fixture.application.conversations.receive(fixture.message()); // Unprovisioned legacy WhatsApp identity remains functional.
  await fixture.application.reporters.update(id, { departmentName: 'Renamed legacy' });
  await assert.rejects(fixture.application.reporters.update(id, { username: 'legacy' }));
  await assert.rejects(fixture.application.reporters.update(id, { password }));
  const result = await fixture.application.reporters.update(id, {
    username: ' Legacy.User ',
    password,
  });
  assert.equal(result.id, id);
  assert.equal(result.username, 'legacy.user');
  assert.ok(!('password_hash' in result));
  const before = await fixture.application.portal.login('legacy.user', password);
  await fixture.application.reporters.update(id, {
    phone: '+6281234567892',
    departmentName: 'New label',
  });
  assert.equal((await fixture.application.portal.authenticate(before.token)).id, id);
  const all = await fixture.application.reporters.list({ page: 1, limit: 100 });
  assert.ok(all.every((item) => !('password_hash' in item)));
  await fixture.reporter('+6281234567891');
  await assert.rejects(
    fixture.application.reporters.update(id, {
      username: 'REPORTER.6281234567891',
      password: 'Changed-but-rolled-back',
    }),
  );
  await fixture.application.portal.authenticate(before.token); // Failed update rolls back revocation as well.
  await fixture.application.portal.login('legacy.user', password);
  await fixture.application.reporters.delete(id);
  await assert.rejects(fixture.application.portal.authenticate(before.token), unauthorized);
});

void test('server search, historical departments, stable pagination and literal SQL wildcard characters cover the complete dataset', async () => {
  const id = await fixture.reporter();
  for (let index = 0; index < 5; index++) {
    await fixture.application.reporters.update(id, {
      departmentName: index < 3 ? 'Akademik' : 'Arsip',
    });
    for (const text of ['/report', index === 4 ? 'WiFi 100%_down' : `Printer ${index}`, 'Gedung A'])
      await fixture.application.conversations.receive(fixture.message({ kind: 'text', text }));
  }
  const all = await fixture.application.portal.list({ page: 1, limit: 2 });
  assert.equal(all.total, 5);
  assert.deepEqual(all.departments, ['Akademik', 'Arsip']);
  const page2 = await fixture.application.portal.list({ page: 2, limit: 2 });
  assert.ok(page2.data.every((row) => !all.data.some((other) => other.id === row.id)));
  const target = all.data[0];
  assert.ok(target);
  await fixture.application.tickets.addAction(target.id, 'Private', fixture.adminId);
  assert.equal(
    (await fixture.application.portal.list({ page: 1, limit: 2, status: 'in_progress' })).total,
    1,
  );
  assert.equal(
    (await fixture.application.portal.list({ page: 1, limit: 1, department: 'Akademik' })).total,
    3,
  );
  assert.equal(
    (await fixture.application.portal.list({ page: 1, limit: 1, q: 'PRINTER' })).total,
    4,
  );
  assert.equal(
    (await fixture.application.portal.list({ page: 1, limit: 1, q: target.reference })).total,
    1,
  );
  assert.equal((await fixture.application.portal.list({ page: 1, limit: 1, q: '%_' })).total, 1);
  assert.equal(
    (await fixture.application.portal.list({ page: 1, limit: 1, q: "' OR 1=1 --" })).total,
    0,
  );
  assert.equal((await fixture.application.portal.list({ page: 20, limit: 1 })).data.length, 0);
  assert.equal(
    (
      await fixture.application.portal.list({
        page: 1,
        limit: 10,
        department: 'Arsip',
        q: 'Printer',
        status: 'open',
      })
    ).total,
    1,
  );
});

void test('a login racing deactivation never creates a surviving authorized session', async () => {
  const id = await fixture.reporter();
  const results = await Promise.allSettled([
    fixture.application.portal.login(username, password),
    fixture.application.reporters.update(id, { active: false }),
  ]);
  const login = results[0];
  assert.ok(login);
  if (login.status === 'fulfilled')
    await assert.rejects(fixture.application.portal.authenticate(login.value.token), unauthorized);
  assert.equal((await fixture.pool.query('SELECT * FROM reporter_sessions')).rowCount, 0);
});
