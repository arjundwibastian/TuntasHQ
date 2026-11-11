import { type Pool, type PoolClient } from 'pg';

export interface Admin {
  id: string;
  username: string;
  password_hash: string;
}

export class AuthRepository {
  constructor(private readonly db: Pool | PoolClient) {}

  async findAdmin(username: string): Promise<Admin | undefined> {
    return (
      await this.db.query<Admin>('SELECT id,username,password_hash FROM admins WHERE username=$1', [
        username,
      ])
    ).rows[0];
  }

  async createAdmin(username: string, passwordHash: string): Promise<string> {
    const result = await this.db.query<{ id: string }>(
      'INSERT INTO admins(username,password_hash) VALUES ($1,$2) RETURNING id',
      [username, passwordHash],
    );
    const row = result.rows[0];
    if (!row) throw new Error('Admin insert returned no row');
    return row.id;
  }

  async createSession(adminId: string, tokenHash: string): Promise<Date> {
    const result = await this.db.query<{ expires_at: Date }>(
      "INSERT INTO admin_sessions(admin_id,token_hash,expires_at) VALUES ($1,$2,clock_timestamp()+interval '1 hour') RETURNING expires_at",
      [adminId, tokenHash],
    );
    const row = result.rows[0];
    if (!row) throw new Error('Session insert returned no row');
    return row.expires_at;
  }

  async authenticate(tokenHash: string): Promise<string | undefined> {
    return (
      await this.db.query<{ admin_id: string }>(
        'SELECT s.admin_id FROM admin_sessions s JOIN admins a ON a.id=s.admin_id WHERE s.token_hash=$1 AND s.expires_at > clock_timestamp()',
        [tokenHash],
      )
    ).rows[0]?.admin_id;
  }
}
