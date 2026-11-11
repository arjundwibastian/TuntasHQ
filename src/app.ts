import { randomUUID } from 'node:crypto';
import express, { type Express } from 'express';
import { type Pool } from 'pg';
import { type Logger } from './shared/logger.js';
import { type Config } from './config/env.js';
import { type DatabaseClock, databaseClock } from './db/database.js';
import { AuthService } from './modules/auth/service.js';
import { authRoutes, requireAdmin } from './modules/auth/routes.js';
import { ReporterService } from './modules/reporters/service.js';
import { reporterRoutes } from './modules/reporters/routes.js';
import { TicketService } from './modules/tickets/service.js';
import { ticketRoutes } from './modules/tickets/routes.js';
import { ConversationService } from './modules/conversations/service.js';
import { createMetaSender } from './modules/whatsapp/client.js';
import { type MessageSender } from './modules/whatsapp/types.js';
import { OutboxService } from './modules/whatsapp/outbox-service.js';
import { whatsappRoutes } from './modules/whatsapp/routes.js';
import { errorHandler } from './shared/http/error-handler.js';
import { PortalService } from './modules/portal/service.js';
import { portalRoutes } from './modules/portal/routes.js';

export interface Application {
  app: Express;
  auth: AuthService;
  reporters: ReporterService;
  tickets: TicketService;
  conversations: ConversationService;
  outbox: OutboxService;
  portal: PortalService;
}

export async function createApplication(input: {
  pool: Pool;
  config: Config;
  logger: Logger;
  sender?: MessageSender;
  clock?: DatabaseClock;
}): Promise<Application> {
  const { pool, config, logger } = input;
  const clock = input.clock ?? databaseClock;
  const auth = await AuthService.create(pool);
  const portal = await PortalService.create(pool);
  const reporters = new ReporterService(pool);
  const tickets = new TicketService(pool);
  const conversations = new ConversationService(pool, logger, clock);
  const outbox = new OutboxService(pool, input.sender ?? createMetaSender(config), logger, clock);
  const app = express();
  app.disable('x-powered-by');
  app.use((_req, res, next) => {
    const requestId = randomUUID();
    res.locals.requestId = requestId;
    res.setHeader('X-Request-Id', requestId);
    res.setHeader('X-Content-Type-Options', 'nosniff');
    res.setHeader('Cache-Control', 'no-store');
    next();
  });
  app.get('/health', (_req, res) => {
    res.json({ status: 'ok' });
  });
  // Must be mounted before express.json: signatures authenticate the original bytes.
  app.use('/webhooks/whatsapp', whatsappRoutes(config, conversations, outbox));
  app.use('/api', express.json({ limit: '32kb' }));
  app.use('/api/auth', authRoutes(auth));
  app.use('/api/portal', portalRoutes(portal, config));
  app.use('/api', requireAdmin(auth));
  app.use('/api/reporters', reporterRoutes(reporters));
  app.use('/api/tickets', ticketRoutes(tickets));
  app.use((_req, res) => {
    res.status(404).json({ error: { code: 'NOT_FOUND', message: 'Endpoint not found' } });
  });
  app.use(errorHandler(logger));
  return { app, auth, reporters, tickets, conversations, outbox, portal };
}
