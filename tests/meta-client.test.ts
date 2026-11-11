import assert from 'node:assert/strict';
import { test } from 'node:test';
import { loadConfig } from '../src/config/env.js';
import { createMetaSender } from '../src/modules/whatsapp/client.js';
import { SendFailure } from '../src/modules/whatsapp/types.js';

const config = loadConfig({
  DATABASE_URL: 'postgres://demo:demo@localhost/tuntashq_test',
  META_APP_SECRET: 'synthetic-app-secret',
  META_VERIFY_TOKEN: 'synthetic-verify-token',
  META_PHONE_NUMBER_ID: '123',
  META_ACCESS_TOKEN: 'synthetic-token',
  META_GRAPH_VERSION: 'v25.0',
});

void test('Meta adapter posts only text to configured endpoint and returns provider acceptance ID', async () => {
  const sender = createMetaSender(config, async (url, init) => {
    assert.equal(url, 'https://graph.facebook.com/v25.0/123/messages');
    assert.equal(init?.method, 'POST');
    assert.equal(typeof init?.body, 'string');
    if (typeof init?.body !== 'string') throw new Error('Expected JSON string');
    const body: unknown = JSON.parse(init.body) as unknown;
    assert.deepEqual(body, {
      messaging_product: 'whatsapp',
      recipient_type: 'individual',
      to: '6281234567890',
      type: 'text',
      text: { body: 'Hello', preview_url: false },
    });
    return Response.json({ messages: [{ id: 'wamid.simulated' }] });
  });
  assert.equal(await sender.send('+6281234567890', 'Hello'), 'wamid.simulated');
});

void test('known rejected calls are bounded retry candidates; uncertain transport is ambiguous', async () => {
  for (const status of [400, 401, 429, 500]) {
    const sender = createMetaSender(config, async () => new Response('', { status }));
    await assert.rejects(
      sender.send('+6281234567890', 'Hello'),
      (error: unknown) =>
        error instanceof SendFailure &&
        error.category === (status === 429 || status >= 500 ? 'transient' : 'permanent'),
    );
  }
  const sender = createMetaSender(config, async () => {
    throw new Error('secret transport payload');
  });
  await assert.rejects(
    sender.send('+6281234567890', 'Hello'),
    (error: unknown) =>
      error instanceof SendFailure &&
      error.category === 'ambiguous' &&
      !error.message.includes('secret'),
  );
  const malformed = createMetaSender(config, async () => Response.json({ messages: [] }));
  await assert.rejects(
    malformed.send('+6281234567890', 'hello'),
    (error: unknown) => error instanceof SendFailure && error.category === 'ambiguous',
  );
});
