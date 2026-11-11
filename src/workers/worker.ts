import { setTimeout } from 'node:timers/promises';
import { type Logger } from '../shared/logger.js';
import { type ConversationService } from '../modules/conversations/service.js';
import { type OutboxService } from '../modules/whatsapp/outbox-service.js';
import { errorCode } from '../shared/errors/app-error.js';

export async function runWorker(
  conversations: Pick<ConversationService, 'expireDue'>,
  outbox: Pick<OutboxService, 'dispatchOne' | 'recover'>,
  logger: Logger,
  signal: AbortSignal,
): Promise<void> {
  const pause = async (milliseconds: number): Promise<void> => {
    try {
      await setTimeout(milliseconds, undefined, { signal });
    } catch (error: unknown) {
      if (!signal.aborted) throw error;
    }
  };
  const expire = async (): Promise<void> => {
    while (!signal.aborted) {
      try {
        await conversations.expireDue();
        await outbox.recover();
      } catch (error: unknown) {
        logger.error({ errorCode: errorCode(error) }, 'expiration_poll_failed');
      }
      await pause(1000);
    }
  };
  const dispatch = async (): Promise<void> => {
    while (!signal.aborted) {
      try {
        if (!(await outbox.dispatchOne())) await pause(250);
      } catch (error: unknown) {
        logger.error({ errorCode: errorCode(error) }, 'outgoing_poll_failed');
        await pause(1000);
      }
    }
  };
  // Expiry polling must continue while a provider call is slow or unavailable.
  // Outgoing sends remain sequential here; database claims coordinate other processes.
  await Promise.all([expire(), dispatch()]);
}
