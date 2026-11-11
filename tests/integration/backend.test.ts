import assert from 'node:assert/strict';
import { afterEach, beforeEach, test } from 'node:test';
import { randomUUID, createHmac } from 'node:crypto';
import { z } from 'zod';
import { Fixture, phone, testConfig } from './fixture.js';
import { setupAdmin } from '../../src/modules/auth/service.js';
import { AppError } from '../../src/shared/errors/app-error.js';
import { transaction } from '../../src/db/database.js';
import { OutboxRepository } from '../../src/modules/whatsapp/outbox-repository.js';
import { OutboxService } from '../../src/modules/whatsapp/outbox-service.js';
import { ConversationService } from '../../src/modules/conversations/service.js';
import { createLogger } from '../../src/shared/logger.js';
import { SendFailure } from '../../src/modules/whatsapp/types.js';

let fixture: Fixture;
beforeEach(async () => {
  fixture = await Fixture.create();
});
afterEach(async () => {
  if (fixture) await fixture.close();
});
const conflict = (error: unknown): boolean => error instanceof AppError && error.status === 409;

void test('single admin setup never resets password; tokens are hashed and expire', async () => {
  await assert.rejects(setupAdmin(fixture.pool, 'another', 'another-password'), conflict);
  await assert.rejects(fixture.application.auth.login('admin', 'wrong'));
  const login = await fixture.application.auth.login('admin', 'Synthetic-test-password');
  assert.equal(
    await fixture.application.auth.authenticate(`Bearer ${login.token}`),
    fixture.adminId,
  );
  const rows = await fixture.pool.query<{ token_hash: string }>(
    'SELECT token_hash FROM admin_sessions',
  );
  assert.notEqual(rows.rows[0]?.token_hash, login.token);
  assert.equal(rows.rows[0]?.token_hash.length, 64);
  await fixture.pool.query(
    "UPDATE admin_sessions SET expires_at=clock_timestamp()-interval '1 second'",
  );
  for (const value of [undefined, 'Bearer fake', `Bearer ${login.token}`])
    await assert.rejects(fixture.application.auth.authenticate(value));
});

void test('unknown and inactive senders stay silent without drafts, even for commands', async () => {
  const unknown = fixture.message();
  await fixture.application.conversations.receive(unknown);
  const id = await fixture.reporter();
  await fixture.application.reporters.update(id, { active: false });
  await fixture.application.conversations.receive(fixture.message());
  const result = await fixture.pool.query<{ sessions: string; outgoing: string }>(
    'SELECT (SELECT count(*) FROM reporting_sessions) AS sessions,(SELECT count(*) FROM outgoing_messages) AS outgoing',
  );
  assert.equal(result.rows[0]?.sessions, '0');
  assert.equal(result.rows[0]?.outgoing, '0');
  await fixture.application.reporters.update(id, { active: true });
  await fixture.application.conversations.receive(unknown); // Was ignored already: no reattachment on retry.
  assert.equal((await fixture.application.tickets.list({ page: 1, limit: 10 })).length, 0);
});

void test('reporter normalization, duplicate numbers, stable identity and distinct department records', async () => {
  const id = await fixture.reporter();
  await assert.rejects(fixture.reporter(), conflict);
  const second = await fixture.reporter('+6281234567891');
  assert.notEqual(id, second);
  await fixture.application.conversations.receive(fixture.message());
  await fixture.application.reporters.update(id, { phone: '+6281234567892' });
  assert.equal((await fixture.latest(id)).state, 'cancelled');
  assert.equal((await fixture.application.reporters.get(id)).id, id);
  await fixture.application.conversations.receive(fixture.message()); // old number
  await fixture.application.conversations.receive(
    fixture.message({ kind: 'text', text: '/report' }, { phone: '+6281234567891' }),
  );
  assert.equal((await fixture.latest(second)).state, 'waiting_problem');
  await fixture.application.outbox.dispatchOne();
  assert.ok(fixture.sent.every((item) => item.phone !== phone));
});

void test('two answers atomically submit once, duplicate and older events do not advance', async () => {
  const id = await fixture.reporter();
  const start = fixture.message();
  await Promise.all([
    fixture.application.conversations.receive(start),
    fixture.application.conversations.receive(start),
  ]);
  const session = await fixture.latest(id);
  assert.equal(session.state, 'waiting_problem');
  fixture.time.now = new Date(fixture.time.now.getTime() + 2000);
  const problem = fixture.message({ kind: 'text', text: ' Printer rusak ' });
  await fixture.application.conversations.receive(problem);
  await fixture.application.conversations.receive(problem);
  await fixture.application.conversations.receive(
    fixture.message({ kind: 'text', text: 'old location' }, { providerAt: start.providerAt }),
  );
  assert.equal((await fixture.latest(id)).state, 'waiting_location');
  const location = fixture.message({ kind: 'text', text: ' Gedung A ' });
  await Promise.all([
    fixture.application.conversations.receive(location),
    fixture.application.conversations.receive(location),
  ]);
  const tickets = await fixture.application.tickets.list({ page: 1, limit: 10 });
  assert.equal(tickets.length, 1);
  assert.equal(tickets[0]?.problem, 'Printer rusak');
  assert.equal(tickets[0]?.location, 'Gedung A');
  assert.equal(tickets[0]?.status, 'open');
  assert.equal(tickets[0]?.department_name, 'Akademik');
  const outbox = await fixture.pool.query<{ count: string }>(
    "SELECT count(*) FROM outgoing_messages WHERE purpose='acknowledgment'",
  );
  assert.equal(outbox.rows[0]?.count, '1');
});

void test('commands take priority, captions cannot execute them; unsupported/invalid/reaction refresh activity', async () => {
  const id = await fixture.reporter();
  await fixture.application.conversations.receive(
    fixture.message({ kind: 'text', text: ' /RePoRt ' }),
  );
  let session = await fixture.latest(id);
  for (const content of [
    { kind: 'unsupported' } as const,
    { kind: 'text', text: ' /report printer ' } as const,
    { kind: 'text', text: ' ' } as const,
    { kind: 'text', text: 'x'.repeat(2001) } as const,
    { kind: 'text', text: '/back' } as const,
    { kind: 'reaction' } as const,
  ]) {
    fixture.time.now = new Date(fixture.time.now.getTime() + 2000);
    const message = fixture.message(content);
    const previousDeadline = session.expires_at;
    const previousOutgoing = await fixture.pool.query<{ count: string }>(
      'SELECT count(*) FROM outgoing_messages',
    );
    await fixture.application.conversations.receive(message);
    session = await fixture.latest(id);
    assert.equal(session.state, 'waiting_problem');
    assert.ok(session.expires_at > previousDeadline);
    if (content.kind === 'reaction')
      assert.equal(
        (await fixture.pool.query<{ count: string }>('SELECT count(*) FROM outgoing_messages'))
          .rows[0]?.count,
        previousOutgoing.rows[0]?.count,
      );
  }
  await fixture.application.conversations.receive(
    fixture.message({ kind: 'caption', text: '/cancel' }),
  );
  session = await fixture.latest(id);
  assert.equal(session.state, 'waiting_location');
  assert.equal(session.problem, '/cancel');
  await fixture.application.conversations.receive(
    fixture.message({ kind: 'text', text: '/report' }),
  );
  assert.equal((await fixture.latest(id)).problem, '/cancel');
});

void test('cancel and replacement suppress pending prompts and stale timeout work', async () => {
  const id = await fixture.reporter();
  await fixture.application.conversations.receive(fixture.message());
  const old = await fixture.latest(id);
  await fixture.application.conversations.receive(
    fixture.message({ kind: 'text', text: 'problem' }),
  );
  await fixture.application.conversations.receive(
    fixture.message({ kind: 'text', text: '/cancel' }),
  );
  await fixture.application.conversations.receive(fixture.message());
  const fresh = await fixture.latest(id);
  assert.notEqual(fresh.id, old.id);
  assert.equal(fresh.problem, null);
  fixture.time.now = new Date(old.expires_at.getTime() + 1000);
  assert.equal(
    await fixture.application.conversations.expire({
      id: old.id,
      reporter_id: id,
      revision: old.revision,
    }),
    false,
  );
  await fixture.application.outbox.dispatchOne();
  assert.equal(fixture.sent.length, 0); // New prompt is now expired as well; no stale sends.
});

void test('before deadline wins, old revision cannot expire refreshed session, exact tie expires', async () => {
  const id = await fixture.reporter();
  await fixture.application.conversations.receive(fixture.message());
  const old = await fixture.latest(id);
  fixture.time.now = new Date(old.expires_at.getTime() - 1);
  await fixture.application.conversations.receive(fixture.message({ kind: 'unsupported' }));
  assert.equal(
    await fixture.application.conversations.expire({
      id: old.id,
      reporter_id: id,
      revision: old.revision,
    }),
    false,
  );
  const fresh = await fixture.latest(id);
  fixture.time.now = fresh.expires_at;
  await fixture.application.conversations.receive(
    fixture.message({ kind: 'text', text: 'too late' }),
  );
  assert.equal((await fixture.latest(id)).state, 'expired');
  assert.equal((await fixture.application.tickets.list({ page: 1, limit: 10 })).length, 0);
  await fixture.application.conversations.expire({
    id: fresh.id,
    reporter_id: id,
    revision: fresh.revision,
  });
  assert.equal(
    (
      await fixture.pool.query<{ count: string }>(
        "SELECT count(*) FROM outgoing_messages WHERE purpose='expiration'",
      )
    ).rows[0]?.count,
    '1',
  );
});

void test('concurrent timeout and incoming answer serialize; expiration wins at boundary', async () => {
  const id = await fixture.reporter();
  await fixture.application.conversations.receive(fixture.message());
  const session = await fixture.latest(id);
  fixture.time.now = session.expires_at;
  await Promise.all([
    fixture.application.conversations.expire({
      id: session.id,
      reporter_id: id,
      revision: session.revision,
    }),
    fixture.application.conversations.receive(fixture.message({ kind: 'text', text: 'problem' })),
  ]);
  const expired = await fixture.latest(id);
  assert.equal(expired.state, 'expired');
  assert.equal(expired.problem, null);
  assert.equal(
    (
      await fixture.pool.query<{ count: string }>(
        "SELECT count(*) FROM outgoing_messages WHERE purpose='expiration'",
      )
    ).rows[0]?.count,
    '1',
  );
});

void test('admission reads clock after reporter lock; a queued answer cannot beat expiry', async () => {
  const id = await fixture.reporter();
  await fixture.application.conversations.receive(fixture.message());
  const session = await fixture.latest(id);
  const blocker = await fixture.pool.connect();
  try {
    await blocker.query('BEGIN');
    await blocker.query('SELECT id FROM reporters WHERE id=$1 FOR UPDATE', [id]);
    fixture.time.now = new Date(session.expires_at.getTime() - 1);
    const receiving = fixture.application.conversations.receive(
      fixture.message({ kind: 'text', text: 'problem' }),
    );
    // This is not a timing test: the row lock necessarily delays the admission clock.
    fixture.time.now = session.expires_at;
    await blocker.query('COMMIT');
    await receiving;
  } finally {
    await blocker.query('ROLLBACK');
    blocker.release();
  }
  assert.equal((await fixture.latest(id)).state, 'expired');
});

void test('restart recovery reads durable deadlines; stale start and delayed old events cannot revive', async () => {
  const id = await fixture.reporter();
  await fixture.application.conversations.receive(
    fixture.message(
      { kind: 'text', text: '/report' },
      { providerAt: new Date(fixture.time.now.getTime() - 601000) },
    ),
  );
  assert.equal(
    (await fixture.pool.query<{ count: string }>('SELECT count(*) FROM reporting_sessions')).rows[0]
      ?.count,
    '0',
  );
  await fixture.application.conversations.receive(fixture.message());
  const session = await fixture.latest(id);
  await fixture.pool.query(
    "UPDATE reporting_sessions SET last_user_message_at=statement_timestamp()-interval '11 minutes',expires_at=statement_timestamp()-interval '1 minute' WHERE id=$1",
    [session.id],
  );
  const recovered = new ConversationService(
    fixture.pool,
    createLogger('silent'),
    async () => fixture.time.now,
  );
  assert.equal(await recovered.expireDue(), 1);
  assert.equal((await fixture.latest(id)).state, 'expired');
  await recovered.receive(
    fixture.message(
      { kind: 'text', text: 'delayed answer' },
      { providerAt: session.last_user_message_at },
    ),
  );
  assert.equal((await fixture.latest(id)).state, 'expired');
  assert.equal((await fixture.application.tickets.list({ page: 1, limit: 10 })).length, 0);
});

void test('ticket/outbox failure rolls back event, submission and draft; provider retry succeeds', async () => {
  const id = await fixture.reporter();
  await fixture.application.conversations.receive(fixture.message());
  await fixture.application.conversations.receive(
    fixture.message({ kind: 'text', text: 'problem' }),
  );
  await fixture.pool.query(
    "CREATE FUNCTION reject_ack() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.purpose='acknowledgment' THEN RAISE EXCEPTION 'test failure'; END IF; RETURN NEW; END $$; CREATE TRIGGER reject_ack BEFORE INSERT ON outgoing_messages FOR EACH ROW EXECUTE FUNCTION reject_ack()",
  );
  const location = fixture.message({ kind: 'text', text: 'room' });
  await assert.rejects(fixture.application.conversations.receive(location));
  assert.equal((await fixture.latest(id)).state, 'waiting_location');
  assert.equal((await fixture.application.tickets.list({ page: 1, limit: 10 })).length, 0);
  assert.equal(
    (
      await fixture.pool.query<{ count: string }>(
        'SELECT count(*) FROM incoming_events WHERE provider_message_id=$1',
        [location.id],
      )
    ).rows[0]?.count,
    '0',
  );
  await fixture.pool.query('DROP TRIGGER reject_ack ON outgoing_messages');
  await fixture.application.conversations.receive(location);
  assert.equal((await fixture.application.tickets.list({ page: 1, limit: 10 })).length, 1);
});

void test('retains ticket/action history through rename, number change and physical reporter deletion', async () => {
  const id = await fixture.reporter();
  const ticketId = await fixture.report();
  await fixture.application.tickets.addAction(ticketId, 'Investigating', fixture.adminId);
  await fixture.application.reporters.update(id, {
    departmentName: 'Renamed',
    phone: '+6281234567899',
  });
  await fixture.application.reporters.delete(id);
  const ticket = await fixture.application.tickets.get(ticketId);
  assert.equal(ticket.reporter_id, null);
  assert.equal(ticket.department_name, 'Akademik');
  assert.equal(ticket.actions.length, 1);
  const replacementId = await fixture.reporter();
  assert.notEqual(replacementId, id);
  assert.equal((await fixture.application.tickets.get(ticketId)).reporter_id, null);
});

void test('ordinary actions progress atomically; deleting every ordinary entry preserves status', async () => {
  await fixture.reporter();
  const id = await fixture.report();
  const first = await fixture.application.tickets.addAction(id, 'Checking', fixture.adminId);
  const second = await fixture.application.tickets.addAction(id, 'Testing', fixture.adminId);
  assert.equal((await fixture.application.tickets.get(id)).status, 'in_progress');
  await fixture.application.tickets.deleteAction(id, first.id);
  await fixture.application.tickets.deleteAction(id, second.id);
  assert.equal((await fixture.application.tickets.get(id)).status, 'in_progress');
  assert.equal((await fixture.application.tickets.get(id)).actions.length, 0);
});

void test('resolution from Open, concurrent conflict, immutable final identity and editable final details', async () => {
  await fixture.reporter();
  const id = await fixture.report();
  const results = await Promise.allSettled([
    fixture.application.tickets.resolve(id, 'Fixed and tested A', fixture.adminId),
    fixture.application.tickets.resolve(id, 'Fixed and tested B', fixture.adminId),
  ]);
  assert.equal(results.filter((result) => result.status === 'fulfilled').length, 1);
  const failed = results.find((result) => result.status === 'rejected');
  assert.ok(failed?.status === 'rejected' && conflict(failed.reason as unknown));
  const ticket = await fixture.application.tickets.get(id);
  assert.equal(ticket.status, 'resolved');
  assert.equal(ticket.actions.length, 1);
  const final = ticket.actions[0];
  assert.ok(final);
  await assert.rejects(fixture.application.tickets.deleteAction(id, final.id), conflict);
  await assert.rejects(
    fixture.application.tickets.addAction(id, 'new work', fixture.adminId),
    conflict,
  );
  const edited = await fixture.application.tickets.editAction(
    id,
    final.id,
    'Corrected fix; tested again',
    fixture.adminId,
  );
  assert.equal(edited.kind, 'final');
  assert.equal(edited.updated_by, fixture.adminId);
  await assert.rejects(
    fixture.pool.query("UPDATE ticket_actions SET kind='ordinary' WHERE id=$1", [final.id]),
  );
  await assert.rejects(fixture.pool.query('DELETE FROM ticket_actions WHERE id=$1', [final.id]));
});

void test('resolution from In progress preserves editable/deletable ordinary entries', async () => {
  await fixture.reporter();
  const id = await fixture.report();
  const ordinary = await fixture.application.tickets.addAction(id, 'Work', fixture.adminId);
  await fixture.application.tickets.resolve(id, 'Fixed; printed test page', fixture.adminId);
  await fixture.application.tickets.editAction(id, ordinary.id, 'Corrected work', fixture.adminId);
  await fixture.application.tickets.deleteAction(id, ordinary.id);
  const ticket = await fixture.application.tickets.get(id);
  assert.equal(ticket.status, 'resolved');
  assert.equal(ticket.actions.length, 1);
});

void test('invalid action targets and transaction failures never leave partial status/action changes', async () => {
  await fixture.reporter();
  const id = await fixture.report();
  await assert.rejects(fixture.application.tickets.resolve(id, ' ', fixture.adminId));
  await assert.rejects(fixture.application.tickets.addAction(id, 'work', randomUUID())); // FK rollback
  await assert.rejects(fixture.application.tickets.resolve(id, 'fix', randomUUID()));
  await assert.rejects(
    fixture.application.tickets.editAction(id, randomUUID(), 'work', fixture.adminId),
  );
  await fixture.pool.query(
    "CREATE FUNCTION reject_status() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test failure'; END $$; CREATE TRIGGER reject_status BEFORE UPDATE ON tickets FOR EACH ROW EXECUTE FUNCTION reject_status()",
  );
  await assert.rejects(fixture.application.tickets.addAction(id, 'work', fixture.adminId));
  await assert.rejects(fixture.application.tickets.resolve(id, 'fixed', fixture.adminId));
  await fixture.pool.query('DROP TRIGGER reject_status ON tickets');
  const ticket = await fixture.application.tickets.get(id);
  assert.equal(ticket.status, 'open');
  assert.equal(ticket.actions.length, 0);
  await assert.rejects(
    transaction(fixture.pool, async (client) => {
      await client.query(
        "UPDATE tickets SET status='resolved',resolved_at=clock_timestamp() WHERE id=$1",
        [id],
      );
    }),
  );
  assert.equal((await fixture.application.tickets.get(id)).status, 'open');
});

void test('two outbox workers cannot dispatch one claim concurrently; stale prompts are suppressed', async () => {
  await fixture.reporter();
  await fixture.application.conversations.receive(fixture.message());
  await Promise.all([
    fixture.application.outbox.dispatchOne(),
    fixture.application.outbox.dispatchOne(),
  ]);
  assert.equal(fixture.sent.length, 1);
  await fixture.application.conversations.receive(
    fixture.message({ kind: 'text', text: 'problem' }),
  );
  await fixture.application.conversations.receive(
    fixture.message({ kind: 'text', text: '/cancel' }),
  );
  while (await fixture.application.outbox.dispatchOne()) {
    /* Drain only applicable logical work. */
  }
  assert.equal(fixture.sent.filter((item) => item.text.startsWith('Di mana')).length, 0);
  assert.equal(fixture.sent.filter((item) => item.text === 'Laporan dibatalkan.').length, 1);
});

void test('failed question retains draft deadline; accepted ticket survives failed acknowledgment', async () => {
  const id = await fixture.reporter();
  await fixture.application.conversations.receive(fixture.message());
  const before = await fixture.latest(id);
  const failing = new OutboxService(
    fixture.pool,
    {
      send: async () => {
        throw new SendFailure('transient', 'synthetic_429');
      },
    },
    createLogger('silent'),
    async () => fixture.time.now,
  );
  await failing.dispatchOne();
  assert.equal((await fixture.latest(id)).expires_at.getTime(), before.expires_at.getTime());
  const ticketId = await fixture.report();
  await failing.dispatchOne();
  assert.equal((await fixture.application.tickets.get(ticketId)).status, 'open');
  assert.equal((await fixture.latest(id)).state, 'submitted');
});

void test('restart recovers expired drafts once, and quarantines abandoned network claims', async () => {
  const id = await fixture.reporter();
  await fixture.application.conversations.receive(fixture.message());
  const repo = new OutboxRepository(fixture.pool);
  const claim = await repo.claim();
  assert.ok(claim);
  assert.equal(await repo.beginDispatch(claim), true);
  await fixture.pool.query(
    "UPDATE outgoing_messages SET claimed_at=clock_timestamp()-interval '2 minutes' WHERE id=$1",
    [claim.id],
  );
  await fixture.application.outbox.recover();
  assert.equal(
    (
      await fixture.pool.query<{ state: string }>(
        'SELECT state FROM outgoing_messages WHERE id=$1',
        [claim.id],
      )
    ).rows[0]?.state,
    'ambiguous',
  );
  await fixture.pool.query(
    "UPDATE reporting_sessions SET last_user_message_at=statement_timestamp()-interval '11 minutes',expires_at=statement_timestamp()-interval '1 minute' WHERE reporter_id=$1",
    [id],
  );
  fixture.time.now = new Date(Date.now() + 1000);
  const restarted = new ConversationService(
    fixture.pool,
    createLogger('silent'),
    async () => fixture.time.now,
  );
  assert.equal(await restarted.expireDue(), 1);
  assert.equal(await restarted.expireDue(), 0);
  assert.equal((await fixture.latest(id)).state, 'expired');
});

void test('known unrecoverable draft errors terminalize once, never target submitted tickets', async () => {
  const id = await fixture.reporter();
  await fixture.application.conversations.receive(fixture.message());
  const session = await fixture.latest(id);
  await fixture.application.conversations.failDraft(
    id,
    session.id,
    session.revision,
    'synthetic_corruption',
  );
  await fixture.application.conversations.failDraft(id, session.id, session.revision, 'repeat');
  assert.equal((await fixture.latest(id)).state, 'failed');
  assert.equal(
    (
      await fixture.pool.query<{ count: string }>(
        "SELECT count(*) FROM outgoing_messages WHERE purpose='expiration'",
      )
    ).rows[0]?.count,
    '1',
  );
  const ticketId = await fixture.report();
  const submitted = await fixture.latest(id);
  await fixture.application.conversations.failDraft(
    id,
    submitted.id,
    submitted.revision,
    'must_not_cancel',
  );
  assert.equal((await fixture.application.tickets.get(ticketId)).status, 'open');
});

void test('HTTP verifies challenge, HMAC and protected API behavior with synthetic provider events', async () => {
  const server = await fixture.serve();
  try {
    const call = async (path: string, init?: RequestInit): Promise<Response> =>
      fetch(`${server.url}${path}`, init);
    assert.equal((await call('/api/reporters')).status, 401);
    assert.equal(
      (await call('/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=wrong&hub.challenge=123'))
        .status,
      401,
    );
    const verified = await call(
      `/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=${testConfig.META_VERIFY_TOKEN}&hub.challenge=123`,
    );
    assert.equal(verified.status, 200);
    assert.equal(await verified.text(), '123');
    const login = await call('/api/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: 'admin', password: 'Synthetic-test-password' }),
    });
    const token = z.object({ token: z.string() }).parse((await login.json()) as unknown).token;
    const headers = { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` };
    assert.equal(
      (
        await call('/api/reporters', {
          method: 'POST',
          headers,
          body: JSON.stringify({
            departmentName: 'IT',
            phone,
            username: 'test-reporter',
            password: 'Synthetic-reporter-password',
          }),
        })
      ).status,
      201,
    );
    assert.equal((await call('/api/reporters?page=0', { headers })).status, 400);
    const body = JSON.stringify({
      object: 'whatsapp_business_account',
      entry: [
        {
          changes: [
            {
              field: 'messages',
              value: {
                metadata: { phone_number_id: '123' },
                messages: [
                  {
                    id: 'wamid.http.synthetic',
                    from: phone.slice(1),
                    timestamp: String(Math.floor(Date.now() / 1000)),
                    type: 'text',
                    text: { body: '/report' },
                  },
                ],
              },
            },
          ],
        },
      ],
    });
    assert.equal(
      (
        await call('/webhooks/whatsapp', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body,
        })
      ).status,
      401,
    );
    const signature = `sha256=${createHmac('sha256', testConfig.META_APP_SECRET).update(body).digest('hex')}`;
    assert.equal(
      (
        await call('/webhooks/whatsapp', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', 'X-Hub-Signature-256': signature },
          body,
        })
      ).status,
      200,
    );
    assert.equal((await call('/api/tickets?status=bad', { headers })).status, 400);
    assert.equal(
      (
        await call(`/api/tickets/${randomUUID()}`, {
          method: 'PATCH',
          headers,
          body: JSON.stringify({ problem: 'forbidden' }),
        })
      ).status,
      404,
    );
  } finally {
    await server.close();
  }
});

void test('expired notice is suppressed after replacement, deactivation and number changes', async () => {
  const id = await fixture.reporter();
  await fixture.application.conversations.receive(fixture.message());
  const original = await fixture.latest(id);
  fixture.time.now = original.expires_at;
  assert.equal(
    await fixture.application.conversations.expire({
      id: original.id,
      reporter_id: id,
      revision: original.revision,
    }),
    true,
  );
  await fixture.application.conversations.receive(fixture.message());
  while (await fixture.application.outbox.dispatchOne()) {
    /* Drain applicable work. */
  }
  assert.ok(!fixture.sent.some((item) => item.text.includes('Sesi laporan dibatalkan')));
  const current = await fixture.latest(id);
  const claim = await new OutboxRepository(fixture.pool).claim();
  assert.equal(claim, undefined);
  await fixture.application.reporters.update(id, { active: false });
  assert.equal((await fixture.latest(id)).state, 'cancelled');
  await fixture.application.reporters.update(id, { active: true });
  fixture.time.now = new Date(fixture.time.now.getTime() + 1000);
  await fixture.application.conversations.receive(fixture.message());
  assert.notEqual((await fixture.latest(id)).id, current.id);
  await fixture.application.reporters.update(id, { phone: '+6281234567899' });
  const count = fixture.sent.length;
  while (await fixture.application.outbox.dispatchOne()) {
    /* Old binding must stay silent. */
  }
  assert.equal(fixture.sent.length, count);
});

void test('unattempted claims recover safely; reclaimed owner cannot begin dispatch', async () => {
  await fixture.reporter();
  await fixture.application.conversations.receive(fixture.message());
  const repo = new OutboxRepository(fixture.pool);
  const first = await repo.claim();
  assert.ok(first);
  await fixture.pool.query(
    "UPDATE outgoing_messages SET claimed_at=clock_timestamp()-interval '2 minutes' WHERE id=$1",
    [first.id],
  );
  await fixture.application.outbox.recover();
  const second = await repo.claim();
  assert.ok(second);
  assert.equal(first.id, second.id);
  assert.notEqual(first.claim_id, second.claim_id);
  assert.equal(await repo.beginDispatch(first), false);
  assert.equal(await repo.beginDispatch(second), true);
});

void test('transient outgoing failures retry at most five times; ambiguous sends do not retry', async () => {
  await fixture.reporter();
  await fixture.application.conversations.receive(fixture.message());
  let calls = 0;
  const retrying = new OutboxService(
    fixture.pool,
    {
      send: async () => {
        calls += 1;
        throw new SendFailure('transient', 'synthetic_503');
      },
    },
    createLogger('silent'),
    async () => fixture.time.now,
  );
  for (let i = 0; i < 7; i += 1) {
    await fixture.pool.query(
      "UPDATE outgoing_messages SET available_at=clock_timestamp()-interval '1 second' WHERE state='pending'",
    );
    await retrying.dispatchOne();
  }
  assert.equal(calls, 5);
  assert.equal(
    (
      await fixture.pool.query<{ state: string }>(
        "SELECT state FROM outgoing_messages WHERE purpose='prompt'",
      )
    ).rows[0]?.state,
    'failed',
  );
  await fixture.application.conversations.receive(
    fixture.message({ kind: 'text', text: '/report' }),
  );
  const ambiguous = new OutboxService(
    fixture.pool,
    {
      send: async () => {
        calls += 1;
        throw new SendFailure('ambiguous', 'synthetic_transport');
      },
    },
    createLogger('silent'),
    async () => fixture.time.now,
  );
  await ambiguous.dispatchOne();
  await ambiguous.dispatchOne();
  assert.equal(calls, 6);
});

void test('delivery callbacks are tracked without refreshing the report deadline', async () => {
  const id = await fixture.reporter();
  await fixture.application.conversations.receive(fixture.message());
  await fixture.application.outbox.dispatchOne();
  const outgoing = (
    await fixture.pool.query<{ provider_message_id: string }>(
      "SELECT provider_message_id FROM outgoing_messages WHERE state='accepted'",
    )
  ).rows[0];
  assert.ok(outgoing);
  const before = await fixture.latest(id);
  await fixture.application.outbox.delivery({
    id: outgoing.provider_message_id,
    status: 'delivered',
    at: fixture.time.now,
  });
  await fixture.application.outbox.delivery({
    id: outgoing.provider_message_id,
    status: 'read',
    at: new Date(fixture.time.now.getTime() + 1000),
  });
  await fixture.application.outbox.delivery({
    id: outgoing.provider_message_id,
    status: 'sent',
    at: new Date(fixture.time.now.getTime() + 2000),
  });
  assert.equal((await fixture.latest(id)).expires_at.getTime(), before.expires_at.getTime());
  assert.equal(
    (
      await fixture.pool.query<{ delivery_status: string }>(
        'SELECT delivery_status FROM outgoing_messages WHERE provider_message_id=$1',
        [outgoing.provider_message_id],
      )
    ).rows[0]?.delivery_status,
    'read',
  );
});

void test('long acknowledgment stays lossless and multipart dispatch remains sequential', async () => {
  await fixture.reporter();
  await fixture.application.conversations.receive(fixture.message());
  await fixture.application.conversations.receive(
    fixture.message({ kind: 'text', text: 'P'.repeat(2000) }),
  );
  await fixture.application.conversations.receive(
    fixture.message({ kind: 'caption', text: 'L'.repeat(2000) }),
  );
  while (await fixture.application.outbox.dispatchOne()) {
    /* Includes suppression of old prompts. */
  }
  const body = fixture.sent.map((item) => item.text).join('');
  assert.ok(body.includes('P'.repeat(2000)));
  assert.ok(body.includes('L'.repeat(2000)));
  assert.equal(fixture.sent.length, 2);
});
