import { createApplication } from '../../src/app.ts';
import { loadConfig } from '../../src/config/env.ts';
import { createPool } from '../../src/db/database.ts';
import { createLogger } from '../../src/shared/logger.ts';
import { OutboxRepository } from '../../src/modules/whatsapp/outbox-repository.ts';

const pool = createPool(process.env.DATABASE_URL);
try {
  const config = loadConfig({
    DATABASE_URL: process.env.DATABASE_URL,
    NODE_ENV: 'test',
    META_APP_SECRET: 'synthetic-app-secret',
    META_VERIFY_TOKEN: 'synthetic-verify-token',
    META_PHONE_NUMBER_ID: '123',
    META_ACCESS_TOKEN: 'synthetic-unused',
    META_GRAPH_VERSION: 'v25.0',
  });
  const application = await createApplication({
    pool,
    config,
    logger: createLogger('silent'),
    sender: {
      send: async () => {
        throw new Error('No network in cutover fixture');
      },
    },
  });
  const reporter = await application.reporters.create({
    departmentName: 'Node cutover',
    phone: '+6281234567890',
    username: 'cutover.node',
    password: 'Synthetic-reporter-password',
    active: true,
  });
  for (const [index, text] of ['/report', 'Node-saved problem'].entries())
    await application.conversations.receive({
      id: `wamid.node-cutover-${index}`,
      phone: reporter.phone,
      providerAt: new Date(Math.floor(Date.now() / 1000) * 1000),
      receivedAt: new Date(),
      content: { kind: 'text', text },
    });
  const claim = await new OutboxRepository(pool).claim();
  await pool.query(
    "UPDATE outgoing_messages SET claimed_at=clock_timestamp()-interval '2 minutes' WHERE id=$1",
    [claim.id],
  );
  const session = (
    await pool.query('SELECT id,revision,expires_at FROM reporting_sessions WHERE reporter_id=$1', [
      reporter.id,
    ])
  ).rows[0];
  process.stdout.write(
    JSON.stringify({
      reporterId: reporter.id,
      sessionId: session.id,
      revision: session.revision,
      expiresAt: session.expires_at.toISOString(),
      claimId: claim.id,
    }),
  );
} finally {
  await pool.end();
}
import process from 'node:process';
