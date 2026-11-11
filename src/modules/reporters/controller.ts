import { type Request, type Response } from 'express';
import { idSchema, paginationSchema } from '../../shared/http/validation.js';
import { createReporterSchema, updateReporterSchema } from './schemas.js';
import { type ReporterService } from './service.js';

export class ReporterController {
  constructor(private readonly service: ReporterService) {}
  create = async (req: Request, res: Response): Promise<void> => {
    res
      .status(201)
      .json(await this.service.create(createReporterSchema.parse(req.body as unknown)));
  };
  list = async (req: Request, res: Response): Promise<void> => {
    const page = paginationSchema.parse(req.query);
    res.json({ data: await this.service.list(page), ...page });
  };
  get = async (req: Request, res: Response): Promise<void> => {
    res.json(await this.service.get(idSchema.parse(req.params.id)));
  };
  update = async (req: Request, res: Response): Promise<void> => {
    res.json(
      await this.service.update(
        idSchema.parse(req.params.id),
        updateReporterSchema.parse(req.body as unknown),
      ),
    );
  };
  delete = async (req: Request, res: Response): Promise<void> => {
    await this.service.delete(idSchema.parse(req.params.id));
    res.status(204).end();
  };
}
