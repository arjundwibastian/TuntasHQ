import { createHash, randomBytes } from 'node:crypto';
import { type Pool } from 'pg';
import { AppError, errorCode } from '../../shared/errors/app-error.js';
import { AuthRepository } from './repository.js';
import { hashPassword, verifyPassword } from './password.js';

export class AuthService {
  constructor(
    private readonly repository: AuthRepository,
    private readonly dummyHash: string,
  ) {}

  static async create(pool: Pool): Promise<AuthService> {
    return new AuthService(
      new AuthRepository(pool),
      await hashPassword(randomBytes(32).toString('hex')),
    );
  }

  async login(username: string, password: string): Promise<{ token: string; expiresAt: Date }> {
    const admin = await this.repository.findAdmin(username);
    const valid = await verifyPassword(password, admin?.password_hash ?? this.dummyHash);
    if (!admin || !valid)
      throw new AppError(401, 'INVALID_CREDENTIALS', 'Invalid username or password');
    const token = randomBytes(32).toString('hex');
    const expiresAt = await this.repository.createSession(admin.id, this.tokenHash(token));
    return { token, expiresAt };
  }

  async authenticate(authorization: string | undefined): Promise<string> {
    const match = /^Bearer ([a-f0-9]{64})$/.exec(authorization ?? '');
    if (!match?.[1]) throw new AppError(401, 'UNAUTHORIZED', 'Valid bearer token required');
    const id = await this.repository.authenticate(this.tokenHash(match[1]));
    if (!id) throw new AppError(401, 'UNAUTHORIZED', 'Token invalid or expired');
    return id;
  }

  private tokenHash(token: string): string {
    return createHash('sha256').update(token).digest('hex');
  }
}

export async function setupAdmin(pool: Pool, username: string, password: string): Promise<string> {
  const passwordHash = await hashPassword(password);
  try {
    return await new AuthRepository(pool).createAdmin(username, passwordHash);
  } catch (error: unknown) {
    if (errorCode(error) === '23505')
      throw new AppError(409, 'ADMIN_EXISTS', 'An admin already exists; setup never resets it');
    throw error;
  }
}
