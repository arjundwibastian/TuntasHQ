import { type Request, type Response } from 'express';
import { idSchema } from '../../shared/http/validation.js';
import { actionSchema, ticketListSchema } from './schemas.js';
import { type TicketService } from './service.js';

export class TicketController {
  constructor(private readonly service: TicketService) {}
  list = async (req: Request, res: Response): Promise<void> => {
    const input = ticketListSchema.parse(req.query);
    res.json({ data: await this.service.list(input), page: input.page, limit: input.limit });
  };
  get = async (req: Request, res: Response): Promise<void> => {
    res.json(await this.service.get(idSchema.parse(req.params.id)));
  };
  addAction = async (req: Request, res: Response): Promise<void> => {
    const { details } = actionSchema.parse(req.body as unknown);
    res
      .status(201)
      .json(
        await this.service.addAction(
          idSchema.parse(req.params.id),
          details,
          idSchema.parse(res.locals.adminId as unknown),
        ),
      );
  };
  resolve = async (req: Request, res: Response): Promise<void> => {
    const { details } = actionSchema.parse(req.body as unknown);
    res
      .status(201)
      .json(
        await this.service.resolve(
          idSchema.parse(req.params.id),
          details,
          idSchema.parse(res.locals.adminId as unknown),
        ),
      );
  };
  editAction = async (req: Request, res: Response): Promise<void> => {
    const { details } = actionSchema.parse(req.body as unknown);
    res.json(
      await this.service.editAction(
        idSchema.parse(req.params.id),
        idSchema.parse(req.params.actionId),
        details,
        idSchema.parse(res.locals.adminId as unknown),
      ),
    );
  };
  deleteAction = async (req: Request, res: Response): Promise<void> => {
    await this.service.deleteAction(
      idSchema.parse(req.params.id),
      idSchema.parse(req.params.actionId),
    );
    res.status(204).end();
  };
}
