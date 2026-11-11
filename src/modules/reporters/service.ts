import { type Pool } from 'pg';
import { transaction } from '../../db/database.js';
import { AppError, errorCode } from '../../shared/errors/app-error.js';
import { type Pagination } from '../../shared/http/validation.js';
import { ConversationRepository } from '../conversations/repository.js';
import { OutboxRepository } from '../whatsapp/outbox-repository.js';
import { ReporterRepository, type Reporter } from './repository.js';
import {
  createReporterSchema,
  updateReporterSchema,
  type ReporterInput,
  type ReporterUpdate,
} from './schemas.js';

export class ReporterService {
  constructor(private readonly pool: Pool) {}

  async create(input: ReporterInput): Promise<Reporter> {
    try {
      return await new ReporterRepository(this.pool).create(createReporterSchema.parse(input));
    } catch (error: unknown) {
      this.rethrowDuplicate(error);
    }
  }

  async list(input: Pagination): Promise<Reporter[]> {
    return new ReporterRepository(this.pool).list(input);
  }

  async get(id: string): Promise<Reporter> {
    const reporter = await new ReporterRepository(this.pool).find(id);
    if (!reporter) throw new AppError(404, 'REPORTER_NOT_FOUND', 'Reporter not found');
    return reporter;
  }

  async update(id: string, input: ReporterUpdate): Promise<Reporter> {
    const change = updateReporterSchema.parse(input);
    try {
      return await transaction(this.pool, async (client) => {
        const repo = new ReporterRepository(client);
        const reporter = await repo.find(id, true);
        if (!reporter) throw new AppError(404, 'REPORTER_NOT_FOUND', 'Reporter not found');
        const next = {
          departmentName: change.departmentName ?? reporter.department_name,
          phone: change.phone ?? reporter.phone,
          active: change.active ?? reporter.active,
        };
        const rebind = next.phone !== reporter.phone || next.active !== reporter.active;
        if (rebind) {
          await new ConversationRepository(client).cancelForReporter(id, 'authorization_changed');
          await new OutboxRepository(client).cancelForReporter(id);
        }
        return repo.update(id, next, rebind);
      });
    } catch (error: unknown) {
      this.rethrowDuplicate(error);
    }
  }

  async delete(id: string): Promise<void> {
    await transaction(this.pool, async (client) => {
      const repo = new ReporterRepository(client);
      if (!(await repo.find(id, true)))
        throw new AppError(404, 'REPORTER_NOT_FOUND', 'Reporter not found');
      await new ConversationRepository(client).cancelForReporter(id, 'reporter_deleted');
      await new OutboxRepository(client).cancelForReporter(id);
      await repo.delete(id);
    });
  }

  private rethrowDuplicate(error: unknown): never {
    if (errorCode(error) === '23505')
      throw new AppError(409, 'PHONE_EXISTS', 'Phone number already registered');
    throw error;
  }
}
