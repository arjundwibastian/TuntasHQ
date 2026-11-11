import { Router } from 'express';
import { type ReporterService } from './service.js';
import { ReporterController } from './controller.js';

export function reporterRoutes(service: ReporterService): Router {
  const router = Router();
  const controller = new ReporterController(service);
  router.route('/').get(controller.list).post(controller.create);
  router.route('/:id').get(controller.get).patch(controller.update).delete(controller.delete);
  return router;
}
