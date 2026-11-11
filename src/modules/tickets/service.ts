import { type Pool } from 'pg';
import { transaction } from '../../db/database.js';
import { AppError } from '../../shared/errors/app-error.js';
import { TicketRepository, type Ticket, type TicketAction } from './repository.js';
import { actionSchema, type TicketListInput } from './schemas.js';

export class TicketService {
  constructor(private readonly pool: Pool) {}

  async list(input: TicketListInput): Promise<Ticket[]> {
    return new TicketRepository(this.pool).list(input);
  }

  async get(id: string): Promise<Ticket & { actions: TicketAction[] }> {
    return transaction(this.pool, async (client) => {
      // Same ticket lock as mutations keeps status/final-action reads coherent.
      const repo = new TicketRepository(client);
      const ticket = await this.requireTicket(repo, id);
      return { ...ticket, actions: await repo.actions(id) };
    });
  }

  async addAction(id: string, details: string, adminId: string): Promise<TicketAction> {
    return this.createAction(id, details, adminId, false);
  }

  async resolve(id: string, details: string, adminId: string): Promise<TicketAction> {
    return this.createAction(id, details, adminId, true);
  }

  private async createAction(
    id: string,
    details: string,
    adminId: string,
    final: boolean,
  ): Promise<TicketAction> {
    const input = actionSchema.parse({ details });
    return transaction(this.pool, async (client) => {
      const repo = new TicketRepository(client);
      const ticket = await this.requireTicket(repo, id);
      if (ticket.status === 'resolved')
        throw new AppError(409, 'TICKET_RESOLVED', 'Ticket is already resolved');
      const action = await repo.addAction(id, input.details, adminId, final ? 'final' : 'ordinary');
      if (final) await repo.resolve(id);
      else await repo.progress(id);
      return action;
    });
  }

  async editAction(
    id: string,
    actionId: string,
    details: string,
    adminId: string,
  ): Promise<TicketAction> {
    const input = actionSchema.parse({ details });
    return transaction(this.pool, async (client) => {
      const repo = new TicketRepository(client);
      await this.requireTicket(repo, id);
      await this.requireAction(repo, id, actionId);
      return repo.editAction(id, actionId, input.details, adminId);
    });
  }

  async deleteAction(id: string, actionId: string): Promise<void> {
    await transaction(this.pool, async (client) => {
      const repo = new TicketRepository(client);
      await this.requireTicket(repo, id);
      const action = await this.requireAction(repo, id, actionId);
      if (action.kind === 'final')
        throw new AppError(409, 'FINAL_ACTION_PROTECTED', 'Final action cannot be deleted');
      await repo.deleteAction(id, actionId);
    });
  }

  private async requireTicket(repo: TicketRepository, id: string): Promise<Ticket> {
    const ticket = await repo.find(id, true);
    if (!ticket) throw new AppError(404, 'TICKET_NOT_FOUND', 'Ticket not found');
    return ticket;
  }

  private async requireAction(
    repo: TicketRepository,
    id: string,
    actionId: string,
  ): Promise<TicketAction> {
    const action = await repo.action(id, actionId);
    if (!action) throw new AppError(404, 'ACTION_NOT_FOUND', 'Action not found on this ticket');
    return action;
  }
}
