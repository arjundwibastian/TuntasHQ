import { type Request, type Response } from 'express';
import { type Config } from '../../config/env.js';
import { AppError } from '../../shared/errors/app-error.js';
import { type ConversationService } from '../conversations/service.js';
import { type OutboxService } from './outbox-service.js';
import { adaptWebhook, verifySignature, verifySubscription } from './adapter.js';

export class WhatsAppController {
  constructor(
    private readonly config: Config,
    private readonly conversations: ConversationService,
    private readonly outbox: OutboxService,
  ) {}

  verify = (req: Request, res: Response): void => {
    res.type('text/plain').send(verifySubscription(req.query, this.config.META_VERIFY_TOKEN));
  };

  receive = async (req: Request, res: Response): Promise<void> => {
    const body: unknown = req.body;
    if (!Buffer.isBuffer(body))
      throw new AppError(400, 'RAW_BODY_REQUIRED', 'Expected JSON webhook');
    verifySignature(body, req.get('x-hub-signature-256'), this.config.META_APP_SECRET);
    let payload: unknown;
    try {
      payload = JSON.parse(body.toString('utf8')) as unknown;
    } catch {
      throw new AppError(400, 'INVALID_JSON', 'Malformed webhook JSON');
    }
    const receivedAt = new Date();
    const events = adaptWebhook(
      payload,
      this.config.META_PHONE_NUMBER_ID,
      receivedAt,
      this.config.META_MAX_FUTURE_SKEW_SECONDS,
    );
    for (const message of events.messages) await this.conversations.receive(message);
    for (const status of events.statuses) await this.outbox.delivery(status);
    // Return success only after durable acceptance, not after an in-memory queue push.
    res.status(200).json({ received: true });
  };
}
