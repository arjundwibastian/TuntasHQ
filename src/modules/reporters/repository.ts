import { type Pool, type PoolClient } from 'pg';
import { type Pagination } from '../../shared/http/validation.js';
import { type ReporterInput } from './schemas.js';

// Credentials never leave this repository, including on administrative reads.
const reporterColumns =
  'id,username,department_name,phone,active,binding_id,phone_bound_at,created_at,updated_at';

export interface Reporter {
  id: string;
  username: string | null;
  department_name: string;
  phone: string;
  active: boolean;
  binding_id: string;
  phone_bound_at: Date;
  created_at: Date;
  updated_at: Date;
}

export class ReporterRepository {
  constructor(private readonly db: Pool | PoolClient) {}

  async create(input: ReporterInput, passwordHash: string): Promise<Reporter> {
    const result = await this.db.query<Reporter>(
      `INSERT INTO reporters(department_name,phone,active,username,password_hash) VALUES ($1,$2,$3,$4,$5) RETURNING ${reporterColumns}`,
      [input.departmentName, input.phone, input.active, input.username, passwordHash],
    );
    const row = result.rows[0];
    if (!row) throw new Error('Reporter insert returned no row');
    return row;
  }

  async list(input: Pagination): Promise<Reporter[]> {
    return (
      await this.db.query<Reporter>(
        `SELECT ${reporterColumns} FROM reporters ORDER BY created_at,id LIMIT $1 OFFSET $2`,
        [input.limit, (input.page - 1) * input.limit],
      )
    ).rows;
  }

  async find(id: string, lock = false): Promise<Reporter | undefined> {
    return (
      await this.db.query<Reporter>(
        `SELECT ${reporterColumns} FROM reporters WHERE id=$1${lock ? ' FOR UPDATE' : ''}`,
        [id],
      )
    ).rows[0];
  }

  async findByPhoneLocked(phone: string): Promise<Reporter | undefined> {
    return (
      await this.db.query<Reporter>(
        `SELECT ${reporterColumns} FROM reporters WHERE phone=$1 FOR UPDATE`,
        [phone],
      )
    ).rows[0];
  }

  async update(
    id: string,
    input: Pick<ReporterInput, 'departmentName' | 'phone' | 'active'> & { username: string | null },
    rebind: boolean,
    passwordHash?: string,
  ): Promise<Reporter> {
    const result = await this.db.query<Reporter>(
      `UPDATE reporters SET department_name=$2,phone=$3,active=$4,
      binding_id=CASE WHEN $5 THEN gen_random_uuid() ELSE binding_id END,
      phone_bound_at=CASE WHEN $5 THEN clock_timestamp() ELSE phone_bound_at END, updated_at=clock_timestamp(),
      username=$6,password_hash=COALESCE($7,password_hash)
      WHERE id=$1 RETURNING ${reporterColumns}`,
      [
        id,
        input.departmentName,
        input.phone,
        input.active,
        rebind,
        input.username,
        passwordHash ?? null,
      ],
    );
    const row = result.rows[0];
    if (!row) throw new Error('Locked reporter disappeared');
    return row;
  }

  async delete(id: string): Promise<void> {
    await this.db.query('DELETE FROM reporters WHERE id=$1', [id]);
  }
}
