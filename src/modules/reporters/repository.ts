import { type Pool, type PoolClient } from 'pg';
import { type Pagination } from '../../shared/http/validation.js';
import { type ReporterInput } from './schemas.js';

export interface Reporter {
  id: string;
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

  async create(input: ReporterInput): Promise<Reporter> {
    const result = await this.db.query<Reporter>(
      'INSERT INTO reporters(department_name,phone,active) VALUES ($1,$2,$3) RETURNING *',
      [input.departmentName, input.phone, input.active],
    );
    const row = result.rows[0];
    if (!row) throw new Error('Reporter insert returned no row');
    return row;
  }

  async list(input: Pagination): Promise<Reporter[]> {
    return (
      await this.db.query<Reporter>(
        'SELECT * FROM reporters ORDER BY created_at,id LIMIT $1 OFFSET $2',
        [input.limit, (input.page - 1) * input.limit],
      )
    ).rows;
  }

  async find(id: string, lock = false): Promise<Reporter | undefined> {
    return (
      await this.db.query<Reporter>(
        `SELECT * FROM reporters WHERE id=$1${lock ? ' FOR UPDATE' : ''}`,
        [id],
      )
    ).rows[0];
  }

  async findByPhoneLocked(phone: string): Promise<Reporter | undefined> {
    return (
      await this.db.query<Reporter>('SELECT * FROM reporters WHERE phone=$1 FOR UPDATE', [phone])
    ).rows[0];
  }

  async update(id: string, input: ReporterInput, rebind: boolean): Promise<Reporter> {
    const result = await this.db.query<Reporter>(
      `UPDATE reporters SET department_name=$2,phone=$3,active=$4,
      binding_id=CASE WHEN $5 THEN gen_random_uuid() ELSE binding_id END,
      phone_bound_at=CASE WHEN $5 THEN clock_timestamp() ELSE phone_bound_at END, updated_at=clock_timestamp()
      WHERE id=$1 RETURNING *`,
      [id, input.departmentName, input.phone, input.active, rebind],
    );
    const row = result.rows[0];
    if (!row) throw new Error('Locked reporter disappeared');
    return row;
  }

  async delete(id: string): Promise<void> {
    await this.db.query('DELETE FROM reporters WHERE id=$1', [id]);
  }
}
