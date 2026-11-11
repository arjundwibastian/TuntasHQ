import { Router } from 'express';
import { TicketController } from './controller.js';
import { type TicketService } from './service.js';

export function ticketRoutes(service: TicketService): Router {
  const router = Router();
  const controller = new TicketController(service);
  router.get('/', controller.list);
  router.get('/:id', controller.get);
  router.post('/:id/actions', controller.addAction);
  router.patch('/:id/actions/:actionId', controller.editAction);
  router.delete('/:id/actions/:actionId', controller.deleteAction);
  router.post('/:id/resolve', controller.resolve);
  return router;
}
