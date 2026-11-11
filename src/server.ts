import { loadConfig } from './config/env.js';
import { createPool } from './db/database.js';
import { createApplication } from './app.js';
import { createLogger } from './shared/logger.js';
import { runWorker } from './workers/worker.js';
import { errorCode } from './shared/errors/app-error.js';

const config = loadConfig();
const logger = createLogger(config.LOG_LEVEL);
const pool = createPool(config.DATABASE_URL);
pool.on('error', (error: unknown) => {
  logger.error({ errorCode: errorCode(error) }, 'idle_database_client_failed');
});
try {
  await pool.query('SELECT 1');
  const application = await createApplication({ pool, config, logger });
  await application.conversations.expireDue();
  await application.outbox.recover();
  const abort = new AbortController();
  const worker = runWorker(application.conversations, application.outbox, logger, abort.signal);
  const server = application.app.listen(config.PORT, config.HOST, () => {
    logger.info({ port: config.PORT, host: config.HOST }, 'server_listening');
  });
  let stopping = false;
  const stop = async (): Promise<void> => {
    if (stopping) return;
    stopping = true;
    abort.abort();
    const force = setTimeout(() => {
      logger.error('shutdown_deadline_exceeded');
      process.exit(1);
    }, 20_000);
    force.unref();
    await new Promise<void>((resolve, reject) => {
      server.close((error) => {
        if (error && errorCode(error) !== 'ERR_SERVER_NOT_RUNNING') reject(error);
        else resolve();
      });
    });
    await worker;
    await pool.end();
    clearTimeout(force);
    logger.info('server_stopped');
  };
  const shutdown = (): void => {
    void stop().catch((error: unknown) => {
      logger.error({ errorCode: errorCode(error) }, 'shutdown_failed');
      process.exitCode = 1;
    });
  };
  process.once('SIGINT', shutdown);
  process.once('SIGTERM', shutdown);
  server.on('error', (error: unknown) => {
    logger.error({ errorCode: errorCode(error) }, 'server_failed');
    process.exitCode = 1;
    shutdown();
  });
} catch (error: unknown) {
  logger.error({ errorCode: errorCode(error) }, 'startup_failed');
  await pool.end();
  process.exitCode = 1;
}
