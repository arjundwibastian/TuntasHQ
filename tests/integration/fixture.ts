import { randomUUID } from 'node:crypto';
import { once } from 'node:events';
import { type Server } from 'node:http';
import { type Pool } from 'pg';
import { createApplication, type Application } from '../../src/app.js';
import { createPool } from '../../src/db/database.js';
import { migrate } from '../../src/db/migrate.js';
import { loadConfig } from '../../src/config/env.js';
import { createLogger } from '../../src/shared/logger.js';
import { setupAdmin } from '../../src/modules/auth/service.js';
import {
  type IncomingMessage,
  type IncomingContent,
  type MessageSender,
} from '../../src/modules/whatsapp/types.js';
import {
  ConversationRepository,
  type ReportingSession,
} from '../../src/modules/conversations/repository.js';

export const testConfig = loadConfig({
  NODE_ENV: 'test',
  DATABASE_URL: 'postgres://unused@localhost/tuntashq_test',
  META_APP_SECRET: 'synthetic-app-secret',
  META_VERIFY_TOKEN: 'synthetic-verify-token',
  META_PHONE_NUMBER_ID: '123',
  META_ACCESS_TOKEN: 'synthetic-only',
  META_GRAPH_VERSION: 'v25.0',
  LOG_LEVEL: 'silent',
});
export const phone = '+6281234567890';

export class Fixture {
  private constructor(
    readonly adminPool: Pool,
    readonly pool: Pool,
    readonly schema: string,
    readonly application: Application,
    readonly adminId: string,
    readonly time: { now: Date },
    readonly sent: { phone: string; text: string }[],
  ) {}

  static async create(senderOverride?: MessageSender): Promise<Fixture> {
    const url = process.env.TEST_DATABASE_URL;
    if (!url || !new URL(url).pathname.endsWith('_test'))
      throw new Error(
        'Set TEST_DATABASE_URL to a disposable PostgreSQL database whose name ends in _test. Integration tests never silently skip.',
      );
    const schema = `test_${randomUUID().replaceAll('-', '')}`;
    const adminPool = createPool(url);
    const scoped = new URL(url);
    scoped.searchParams.set('options', `-c search_path=${schema},public`);
    const pool = createPool(scoped.toString());
    let schemaCreated = false;
    try {
      await adminPool.query(`CREATE SCHEMA ${schema}`);
      schemaCreated = true;
      await migrate(pool);
      const sent: { phone: string; text: string }[] = [];
      const sender: MessageSender = senderOverride ?? {
        send: async (to, text) => {
          sent.push({ phone: to, text });
          return `wamid.out.${randomUUID()}`;
        },
      };
      const time = { now: new Date(Date.now() + 1000) };
      const application = await createApplication({
        pool,
        config: testConfig,
        logger: createLogger('silent'),
        sender,
        clock: async () => new Date(time.now),
      });
      const adminId = await setupAdmin(pool, 'admin', 'Synthetic-test-password');
      return new Fixture(adminPool, pool, schema, application, adminId, time, sent);
    } catch (error: unknown) {
      await pool.end();
      if (schemaCreated) await adminPool.query(`DROP SCHEMA ${schema} CASCADE`);
      await adminPool.end();
      throw error;
    }
  }

  async close(): Promise<void> {
    await this.pool.end();
    if (!/^test_[a-f0-9]{32}$/.test(this.schema)) throw new Error('Unsafe test schema');
    await this.adminPool.query(`DROP SCHEMA ${this.schema} CASCADE`);
    await this.adminPool.end();
  }

  message(
    content: IncomingContent = { kind: 'text', text: '/report' },
    extra: Partial<IncomingMessage> = {},
  ): IncomingMessage {
    return {
      id: `wamid.in.${randomUUID()}`,
      phone,
      providerAt: new Date(Math.floor(this.time.now.getTime() / 1000) * 1000),
      receivedAt: new Date(this.time.now),
      content,
      ...extra,
    };
  }

  async reporter(otherPhone = phone): Promise<string> {
    return (
      await this.application.reporters.create({
        departmentName: 'Akademik',
        phone: otherPhone,
        active: true,
        username: `reporter.${otherPhone.slice(1)}`,
        password: 'Synthetic-reporter-password',
      })
    ).id;
  }

  async latest(reporterId: string): Promise<ReportingSession> {
    const session = await new ConversationRepository(this.pool).latest(reporterId);
    if (!session) throw new Error('Expected a session');
    return session;
  }

  async report(otherPhone = phone): Promise<string> {
    for (const text of ['/report', 'Printer rusak', 'Gedung A'])
      await this.application.conversations.receive(
        this.message({ kind: 'text', text }, { phone: otherPhone }),
      );
    const result = await this.application.tickets.list({ page: 1, limit: 100 });
    const ticket = result.find((item) => item.reporter_id !== null);
    if (!ticket) throw new Error('Expected ticket');
    return ticket.id;
  }

  async serve(): Promise<{ server: Server; url: string; close: () => Promise<void> }> {
    const server = this.application.app.listen(0, '127.0.0.1');
    await once(server, 'listening');
    const address = server.address();
    if (!address || typeof address === 'string') throw new Error('Missing test address');
    return {
      server,
      url: `http://127.0.0.1:${address.port}`,
      close: () =>
        new Promise((resolve, reject) => {
          server.close((error) => {
            if (error) reject(error);
            else resolve();
          });
        }),
    };
  }
}
