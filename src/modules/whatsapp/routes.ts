import express, { Router } from 'express';
import { type Config } from '../../config/env.js';
import { type ConversationService } from '../conversations/service.js';
import { type OutboxService } from './outbox-service.js';
import { WhatsAppController } from './controller.js';

export function whatsappRoutes(
  config: Config,
  conversations: ConversationService,
  outbox: OutboxService,
): Router {
  const router = Router();
  const controller = new WhatsAppController(config, conversations, outbox);
  router.get('/', controller.verify);
  router.post('/', express.raw({ type: 'application/json', limit: '256kb' }), controller.receive);
  return router;
}
