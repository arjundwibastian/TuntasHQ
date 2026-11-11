import assert from 'node:assert/strict';
import { test } from 'node:test';
import { hashPassword, verifyPassword } from '../src/modules/auth/password.js';
import { loadConfig, loadAdminSetup } from '../src/config/env.js';
import {
  createReporterSchema,
  updateReporterSchema,
  phoneSchema,
} from '../src/modules/reporters/schemas.js';
import { portalTicketQuery } from '../src/modules/portal/schemas.js';
import { actionSchema } from '../src/modules/tickets/schemas.js';
import { createLogger } from '../src/shared/logger.js';

void test('scrypt salts differ, correct password verifies, malformed hashes fail', async () => {
  const first = await hashPassword('Synthetic-demo-password');
  const second = await hashPassword('Synthetic-demo-password');
  assert.notEqual(first, second);
  assert.equal(await verifyPassword('Synthetic-demo-password', first), true);
  assert.equal(await verifyPassword('incorrect', first), false);
  assert.equal(await verifyPassword('anything', 'scrypt$1$8$1$salt$digest'), false);
  assert.ok(first.startsWith('scrypt$32768$8$1$'));
});

void test('central config fails closed without exposing values, setup requires a strong password', () => {
  const secret = 'do-not-print-this-value';
  assert.throws(
    () => loadConfig({ DATABASE_URL: secret }),
    (error: unknown) => error instanceof Error && !error.message.includes(secret),
  );
  assert.throws(() => loadAdminSetup({ ADMIN_USERNAME: 'admin', ADMIN_PASSWORD: 'short' }));
  assert.equal(
    loadAdminSetup({ ADMIN_USERNAME: ' admin ', ADMIN_PASSWORD: 'test-password-123' }).username,
    'admin',
  );
});

void test('normalizes international phones; rejects guessed local numbers and unsafe fields', () => {
  assert.equal(phoneSchema.parse('+62 (812) 3456-7890'), '+6281234567890');
  for (const value of ['081234567890', '+01234567890', 'nobody', '+12', '+628123456789012345'])
    assert.equal(phoneSchema.safeParse(value).success, false);
  assert.equal(
    createReporterSchema.safeParse({ departmentName: ' ', phone: '+6281234567890' }).success,
    false,
  );
  assert.equal(
    createReporterSchema.safeParse({ departmentName: 'IT', phone: '+6281234567890', admin: true })
      .success,
    false,
  );
});

void test('reporter creation requires individual credentials; username normalization and password boundaries are explicit', () => {
  const base = {
    departmentName: 'Akademik',
    phone: '+6281234567890',
    username: ' Akademik.One ',
    password: 'Synthetic-password',
  };
  assert.equal(createReporterSchema.parse(base).username, 'akademik.one');
  assert.equal(createReporterSchema.parse(base).active, true);
  for (const username of ['ab', 'with spaces', 'équipe', '_prefix', 'x'.repeat(65)])
    assert.equal(createReporterSchema.safeParse({ ...base, username }).success, false);
  for (const password of ['short', 'x'.repeat(1025), 'Synthetic\0password'])
    assert.equal(createReporterSchema.safeParse({ ...base, password }).success, false);
  const { password: _password, ...missing } = base;
  void _password;
  assert.equal(createReporterSchema.safeParse(missing).success, false);
  assert.equal(
    updateReporterSchema.safeParse({ password: 'New-synthetic-password' }).success,
    true,
  );
  assert.equal(updateReporterSchema.safeParse({ password_hash: 'forbidden' }).success, false);
});

void test('portal query validates status, bounded pagination and text before SQL', () => {
  assert.deepEqual(portalTicketQuery.parse({}), { page: 1, limit: 20 });
  for (const input of [
    { page: 0 },
    { limit: 101 },
    { status: 'closed' },
    { q: 'x'.repeat(201) },
    { department: 'a\0b' },
    { reporterId: 'forbidden' },
  ])
    assert.equal(portalTicketQuery.safeParse(input).success, false);
});

void test('action validation trims, counts Unicode, rejects blank/oversized/NUL and ownership changes', () => {
  assert.equal(actionSchema.parse({ details: ' Fixed and tested. ' }).details, 'Fixed and tested.');
  assert.equal(actionSchema.safeParse({ details: '😀'.repeat(4000) }).success, true);
  for (const details of ['', ' ', 'x'.repeat(4001), 'abc\0'])
    assert.equal(actionSchema.safeParse({ details }).success, false);
  for (const property of ['ticketId', 'kind', 'status', 'createdBy'])
    assert.equal(
      actionSchema.safeParse({ details: 'valid', [property]: 'forbidden' }).success,
      false,
    );
});

void test('structured logger redacts nested secrets and never logs raw errors', () => {
  const lines: string[] = [];
  const logger = createLogger('info', (line) => {
    lines.push(line);
  });
  logger.info(
    {
      token: 'secret-a',
      nested: { password: 'secret-b', access_token: 'secret-c' },
      reporterId: 'safe-id',
    },
    'example',
  );
  assert.equal(lines.length, 1);
  assert.ok(lines[0]?.includes('safe-id'));
  assert.ok(!lines[0]?.includes('secret-a'));
  assert.ok(!lines[0]?.includes('secret-b'));
  assert.ok(!lines[0]?.includes('secret-c'));
});
