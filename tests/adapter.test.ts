import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createHmac } from 'node:crypto';
import {
  adaptWebhook,
  verifySignature,
  verifySubscription,
} from '../src/modules/whatsapp/adapter.js';
import { splitMessage } from '../src/modules/whatsapp/outbox-repository.js';

const received = new Date('2026-11-11T12:00:00Z');
const stamp = String(received.getTime() / 1000);
function envelope(messages: unknown[], statuses: unknown[] = [], phoneId = '123'): unknown {
  return {
    object: 'whatsapp_business_account',
    entry: [
      {
        changes: [
          {
            field: 'messages',
            value: { metadata: { phone_number_id: phoneId }, messages, statuses },
          },
        ],
      },
    ],
  };
}
function message(type: string, fields: Record<string, unknown> = {}): unknown {
  return { id: 'wamid.synthetic', from: '6281234567890', timestamp: stamp, type, ...fields };
}

void test('authenticates original bytes; rejects altered body, absent and malformed signatures', () => {
  const body = Buffer.from('{ "entry": [] }');
  const secret = 'synthetic-app-secret';
  const signature = `sha256=${createHmac('sha256', secret).update(body).digest('hex')}`;
  assert.doesNotThrow(() => {
    verifySignature(body, signature, secret);
  });
  for (const invalid of [undefined, '', 'sha256=aa', `sha256=${'a'.repeat(64)}`])
    assert.throws(() => {
      verifySignature(body, invalid, secret);
    });
  assert.throws(() => {
    verifySignature(Buffer.from('{"entry":[]}'), signature, secret);
  });
});

void test('adapts text, captions and unsupported input without media, preserves distinct clocks', () => {
  const result = adaptWebhook(
    envelope([
      message('text', { text: { body: '/report' } }),
      message('image', { id: 'caption', image: { caption: '/cancel', id: 'discard-media-id' } }),
      message('image', { id: 'bare', image: { id: 'discard-media-id' } }),
      message('audio', { id: 'voice', audio: { id: 'discard-media-id' } }),
      message('reaction', { id: 'react' }),
    ]),
    '123',
    new Date(received.getTime() + 5000),
    60,
  );
  assert.deepEqual(
    result.messages.map((item) => item.content),
    [
      { kind: 'text', text: '/report' },
      { kind: 'caption', text: '/cancel' },
      { kind: 'unsupported' },
      { kind: 'unsupported' },
      { kind: 'reaction' },
    ],
  );
  assert.equal(result.messages[0]?.phone, '+6281234567890');
  assert.equal(result.messages[0]?.providerAt.toISOString(), received.toISOString());
  assert.equal(result.messages[0]?.receivedAt.getTime(), received.getTime() + 5000);
  assert.ok(!JSON.stringify(result).includes('discard-media-id'));
});

void test('status callbacks do not become user messages; other endpoint subscriptions are ignored', () => {
  const result = adaptWebhook(
    envelope([], [{ id: 'outbound', status: 'read', timestamp: stamp }]),
    '123',
    received,
    60,
  );
  assert.equal(result.messages.length, 0);
  assert.equal(result.statuses[0]?.status, 'read');
  assert.deepEqual(
    adaptWebhook(
      envelope([message('text', { text: { body: 'hi' } })], [], 'other'),
      '123',
      received,
      60,
    ),
    { messages: [], statuses: [] },
  );
});

void test('rejects missing/malformed/future timestamps and malformed text payloads', () => {
  for (const fields of [
    { timestamp: undefined },
    { timestamp: 'nope' },
    { timestamp: String(Number(stamp) + 61) },
    { timestamp: '-10' },
    { text: undefined },
  ]) {
    assert.throws(() =>
      adaptWebhook(
        envelope([message('text', { text: { body: 'hi' }, ...fields })]),
        '123',
        received,
        60,
      ),
    );
  }
});

void test('summary splitting is lossless, respects Unicode and provider text limit', () => {
  const body = 'x'.repeat(1999) + '😀' + 'y'.repeat(2000) + '\nLokasi';
  const parts = splitMessage(body);
  assert.equal(parts.join(''), body);
  assert.equal(parts.length, 2);
  assert.ok(parts.every((part) => [...part].length <= 4000));
  const emojiText = '😀'.repeat(4000);
  const emojiParts = splitMessage(emojiText);
  assert.equal(emojiParts.join(''), emojiText);
  assert.ok(emojiParts.every((part) => part.length <= 4000));
});

void test('subscription challenge echoes exactly only for matching token and subscribe mode', () => {
  const query = {
    'hub.mode': 'subscribe',
    'hub.verify_token': 'synthetic-verify-token',
    'hub.challenge': '0012345',
  };
  assert.equal(verifySubscription(query, 'synthetic-verify-token'), '0012345');
  assert.throws(() => verifySubscription(query, 'different-verify-token'));
  assert.throws(() =>
    verifySubscription({ ...query, 'hub.mode': 'other' }, 'synthetic-verify-token'),
  );
});

void test('group-marked messages never enter the one-to-one reporting use case', () => {
  assert.equal(
    adaptWebhook(
      envelope([message('text', { group_id: 'excluded-group', text: { body: '/report' } })]),
      '123',
      received,
      60,
    ).messages.length,
    0,
  );
});
