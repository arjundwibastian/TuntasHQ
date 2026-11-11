import { type Pool, type PoolClient } from 'pg';
import { type PortalTicketQuery } from './schemas.js';

export interface PortalAccount {
  id: string;
  username: string;
  department_name: string;
}
export interface PortalCredentials extends PortalAccount {
  password_hash: string;
  active: boolean;
}
export interface PortalTicket {
  id: string;
  reference: string;
  department_name: string;
  problem: string;
  location: string;
  status: 'open' | 'in_progress' | 'resolved';
  created_at: Date;
  updated_at: Date;
  resolved_at: Date | null;
}
// Allowlist columns at the SQL boundary. Never reuse administrative SELECT * objects.
const ticketColumns =
  'id,reference,department_name,problem,location,status,created_at,updated_at,resolved_at';
export class PortalRepository {
  constructor(private readonly db: Pool | PoolClient) {}

  async credentials(username: string): Promise<PortalCredentials | undefined> {
    return (
      await this.db.query<PortalCredentials>(
        'SELECT id,username,department_name,password_hash,active FROM reporters WHERE username=$1',
        [username],
      )
    ).rows[0];
  }
  async lockedCredentials(id: string): Promise<PortalCredentials | undefined> {
    return (
      await this.db.query<PortalCredentials>(
        'SELECT id,username,department_name,password_hash,active FROM reporters WHERE id=$1 FOR UPDATE',
        [id],
      )
    ).rows[0];
  }
  async createSession(reporterId: string, tokenHash: string): Promise<void> {
    await this.db.query(
      'DELETE FROM reporter_sessions WHERE reporter_id=$1 AND expires_at<=clock_timestamp()',
      [reporterId],
    );
    await this.db.query(
      "INSERT INTO reporter_sessions(token_hash,reporter_id,expires_at) VALUES ($1,$2,clock_timestamp()+interval '1 hour')",
      [tokenHash, reporterId],
    );
  }
  async authenticate(tokenHash: string): Promise<PortalAccount | undefined> {
    return (
      await this.db.query<PortalAccount>(
        `SELECT r.id,r.username,r.department_name FROM reporter_sessions s
      JOIN reporters r ON r.id=s.reporter_id WHERE s.token_hash=$1 AND s.expires_at>clock_timestamp() AND r.active AND r.username IS NOT NULL`,
        [tokenHash],
      )
    ).rows[0];
  }
  async revoke(tokenHash: string): Promise<void> {
    await this.db.query('DELETE FROM reporter_sessions WHERE token_hash=$1', [tokenHash]);
  }
  async list(
    input: PortalTicketQuery,
  ): Promise<{ data: PortalTicket[]; total: number; departments: string[] }> {
    const values = [
      input.q ? `%${input.q.replace(/[\\%_]/g, '\\$&')}%` : null,
      input.status ?? null,
      input.department ?? null,
    ];
    const where =
      'WHERE ($1::text IS NULL OR reference ILIKE $1 OR problem ILIKE $1) AND ($2::text IS NULL OR status=$2) AND ($3::text IS NULL OR department_name=$3)';
    const data = (
      await this.db.query<PortalTicket>(
        `SELECT ${ticketColumns} FROM tickets ${where} ORDER BY created_at DESC,id DESC LIMIT $4 OFFSET $5`,
        [...values, input.limit, (input.page - 1) * input.limit],
      )
    ).rows;
    const count = await this.db.query<{ total: number }>(
      `SELECT count(*)::integer AS total FROM tickets ${where}`,
      values,
    );
    // All saved snapshots, including those whose reporter was renamed or physically deleted.
    const departments = (
      await this.db.query<{ department_name: string }>(
        'SELECT DISTINCT department_name FROM tickets ORDER BY department_name',
      )
    ).rows.map((row) => row.department_name);
    return { data, total: count.rows[0]?.total ?? 0, departments };
  }
  async ticket(id: string): Promise<PortalTicket | undefined> {
    return (
      await this.db.query<PortalTicket>(`SELECT ${ticketColumns} FROM tickets WHERE id=$1`, [id])
    ).rows[0];
  }
}
