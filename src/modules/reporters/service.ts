import { type Pool } from 'pg';
import { transaction } from '../../db/database.js';
import { AppError, errorCode } from '../../shared/errors/app-error.js';
import { type Pagination } from '../../shared/http/validation.js';
import { ConversationRepository } from '../conversations/repository.js';
import { OutboxRepository } from '../whatsapp/outbox-repository.js';
import { hashPassword } from '../auth/password.js';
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
      const valid = createReporterSchema.parse(input);
      return await new ReporterRepository(this.pool).create(
        valid,
        await hashPassword(valid.password),
      );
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
    // Expensive hashing happens before acquiring the shared reporter arbitration lock.
    const passwordHash =
      change.password === undefined ? undefined : await hashPassword(change.password);
    try {
      return await transaction(this.pool, async (client) => {
        const repo = new ReporterRepository(client);
        const reporter = await repo.find(id, true);
        if (!reporter) throw new AppError(404, 'REPORTER_NOT_FOUND', 'Reporter not found');
        if (
          reporter.username === null &&
          (change.username !== undefined || passwordHash !== undefined) &&
          (!change.username || !passwordHash)
        )
          throw new AppError(
            400,
            'CREDENTIALS_REQUIRED',
            'Provision username and password together',
          );
        const next = {
          departmentName: change.departmentName ?? reporter.department_name,
          phone: change.phone ?? reporter.phone,
          active: change.active ?? reporter.active,
          username: change.username ?? reporter.username,
        };
        const rebind = next.phone !== reporter.phone || next.active !== reporter.active;
        if (rebind) {
          await new ConversationRepository(client).cancelForReporter(id, 'authorization_changed');
          await new OutboxRepository(client).cancelForReporter(id);
        }
        if (passwordHash || !next.active || next.username !== reporter.username)
          await client.query('DELETE FROM reporter_sessions WHERE reporter_id=$1', [id]);
        return repo.update(id, next, rebind, passwordHash);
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
    if (errorCode(error) === '23505') {
      const username =
        typeof error === 'object' &&
        error !== null &&
        'constraint' in error &&
        error.constraint === 'reporters_username_key';
      throw new AppError(
        409,
        username ? 'USERNAME_EXISTS' : 'PHONE_EXISTS',
        username ? 'Username already registered' : 'Phone number already registered',
      );
    }
    throw error;
  }
}
