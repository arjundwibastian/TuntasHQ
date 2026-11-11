import { createHash, randomBytes } from 'node:crypto';
import { type Pool } from 'pg';
import { transaction } from '../../db/database.js';
import { AppError } from '../../shared/errors/app-error.js';
import { hashPassword, verifyPassword } from '../auth/password.js';
import { PortalRepository, type PortalAccount, type PortalTicket } from './repository.js';
import { type PortalTicketQuery } from './schemas.js';

const digest = (token: string): string => createHash('sha256').update(token).digest('hex');
const invalidLogin = (): AppError =>
  new AppError(401, 'INVALID_CREDENTIALS', 'Username atau kata sandi tidak valid.');
export class PortalService {
  private constructor(
    private readonly pool: Pool,
    private readonly dummyHash: string,
  ) {}
  static async create(pool: Pool): Promise<PortalService> {
    return new PortalService(pool, await hashPassword(randomBytes(32).toString('hex')));
  }
  async login(
    username: string,
    password: string,
  ): Promise<{ token: string; account: PortalAccount }> {
    const candidate = await new PortalRepository(this.pool).credentials(username);
    const valid = await verifyPassword(password, candidate?.password_hash ?? this.dummyHash);
    if (!candidate || !valid || !candidate.active) throw invalidLogin();
    return transaction(this.pool, async (client) => {
      const repository = new PortalRepository(client);
      // Same lock as deactivation/password changes: a racing login cannot resurrect access.
      const current = await repository.lockedCredentials(candidate.id);
      if (
        !current?.active ||
        current.password_hash !== candidate.password_hash ||
        current.username !== username
      )
        throw invalidLogin();
      const token = randomBytes(32).toString('hex');
      await repository.createSession(current.id, digest(token));
      return {
        token,
        account: {
          id: current.id,
          username: current.username,
          department_name: current.department_name,
        },
      };
    });
  }
  async authenticate(token: string | undefined): Promise<PortalAccount> {
    if (!token || !/^[a-f0-9]{64}$/.test(token))
      throw new AppError(401, 'SESSION_EXPIRED', 'Silakan masuk kembali.');
    const account = await new PortalRepository(this.pool).authenticate(digest(token));
    if (!account)
      throw new AppError(401, 'SESSION_EXPIRED', 'Sesi berakhir. Silakan masuk kembali.');
    return account;
  }
  async logout(token: string | undefined): Promise<void> {
    if (token && /^[a-f0-9]{64}$/.test(token))
      await new PortalRepository(this.pool).revoke(digest(token));
  }
  async list(input: PortalTicketQuery): Promise<{
    data: PortalTicket[];
    total: number;
    departments: string[];
    page: number;
    limit: number;
  }> {
    return transaction(this.pool, async (client) => {
      await client.query('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY');
      return {
        ...(await new PortalRepository(client).list(input)),
        page: input.page,
        limit: input.limit,
      };
    });
  }
  async ticket(id: string): Promise<PortalTicket> {
    const ticket = await new PortalRepository(this.pool).ticket(id);
    if (!ticket) throw new AppError(404, 'TICKET_NOT_FOUND', 'Tiket tidak ditemukan.');
    return ticket;
  }
}
