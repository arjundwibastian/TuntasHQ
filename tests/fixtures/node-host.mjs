import process from 'node:process';
import { randomUUID } from 'node:crypto';
import { createApplication } from '../../src/app.ts';
import { createPool } from '../../src/db/database.ts';
import { migrate } from '../../src/db/migrate.ts';
import { loadConfig } from '../../src/config/env.ts';
import { createLogger } from '../../src/shared/logger.ts';
import { setupAdmin } from '../../src/modules/auth/service.ts';

const raw = process.env.TEST_DATABASE_URL;
if (!raw || !new globalThis.URL(raw).pathname.endsWith('_test'))
  throw new Error('Only isolated _test databases are allowed');
const pool = createPool(raw);
try {
  await migrate(pool);
  const config = loadConfig({
    DATABASE_URL: raw,
    NODE_ENV: 'test',
    META_APP_SECRET: 'synthetic-app-secret',
    META_VERIFY_TOKEN: 'synthetic-verify-token',
    META_PHONE_NUMBER_ID: '123',
    META_ACCESS_TOKEN: 'synthetic-unused',
    META_GRAPH_VERSION: 'v25.0',
    LOG_LEVEL: 'silent',
  });
  const application = await createApplication({
    pool,
    config,
    logger: createLogger('silent'),
    sender: {
      send: async () => {
        throw new Error('Fixture never calls Meta');
      },
    },
  });
  const adminId = await setupAdmin(pool, 'admin', 'Synthetic-test-password');
  const reporter = await application.reporters.create({
    departmentName: 'Akademik',
    phone: '+6281234567890',
    username: 'reporter.migration',
    password: 'Synthetic-reporter-password',
    active: true,
  });
  for (let index = 0; index < 25; index++) {
    await application.reporters.update(reporter.id, {
      departmentName: index % 2 ? 'Arsip' : 'Akademik',
    });
    const problem =
      index === 7 ? 'Masalah Unik-07' : `Printer migration ${String(index).padStart(2, '0')}`;
    for (const text of ['/report', problem, 'Gedung A'])
      await application.conversations.receive({
        id: `wamid.fixture.${randomUUID()}`,
        phone: reporter.phone,
        providerAt: new Date(Math.floor(Date.now() / 1000) * 1000),
        receivedAt: new Date(),
        content: { kind: 'text', text },
      });
    const id = (await application.tickets.list({ page: 1, limit: 1 }))[0].id;
    if (index % 3 === 1) await application.tickets.addAction(id, 'PRIVATE fixture work', adminId);
    if (index % 3 === 2)
      await application.tickets.resolve(id, 'PRIVATE fixture final action', adminId);
  }
  const server = application.app.listen(
    Number(process.env.FIXTURE_PORT ?? 3001),
    '127.0.0.1',
    () => {
      process.stdout.write(JSON.stringify({ ready: true, runtime: 'node' }) + '\n');
    },
  );
  await new Promise((resolve) => {
    process.stdin.once('data', resolve);
    process.stdin.once('end', resolve);
    process.once('SIGTERM', resolve);
  });
  await new Promise((resolve, reject) =>
    server.close((error) => (error ? reject(error) : resolve())),
  );
} finally {
  await pool.end();
}
