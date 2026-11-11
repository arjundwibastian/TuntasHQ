import { type Pool, type PoolClient } from 'pg';
import { type ReportingSession } from '../conversations/repository.js';
import { type Reporter } from '../reporters/repository.js';
import { type TicketListInput } from './schemas.js';

export interface Ticket {
  id: string;
  reference: string;
  reporter_id: string | null;
  session_id: string;
  department_name: string;
  problem: string;
  location: string;
  status: 'open' | 'in_progress' | 'resolved';
  created_at: Date;
  updated_at: Date;
  resolved_at: Date | null;
}
export interface TicketAction {
  id: string;
  ticket_id: string;
  kind: 'ordinary' | 'final';
  details: string;
  created_by: string;
  created_at: Date;
  updated_by: string | null;
  updated_at: Date | null;
}

export class TicketRepository {
  constructor(private readonly db: Pool | PoolClient) {}

  async submit(session: ReportingSession, reporter: Reporter): Promise<Ticket> {
    const result = await this.db.query<Ticket>(
      'INSERT INTO tickets(session_id,reporter_id,department_name,problem,location) VALUES ($1,$2,$3,$4,$5) RETURNING *',
      [session.id, reporter.id, reporter.department_name, session.problem, session.location],
    );
    const row = result.rows[0];
    if (!row) throw new Error('Ticket insert returned no row');
    return row;
  }

  async list(input: TicketListInput): Promise<Ticket[]> {
    return (
      await this.db.query<Ticket>(
        'SELECT * FROM tickets WHERE ($1::text IS NULL OR status=$1) ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3',
        [input.status ?? null, input.limit, (input.page - 1) * input.limit],
      )
    ).rows;
  }

  async find(id: string, lock = false): Promise<Ticket | undefined> {
    return (
      await this.db.query<Ticket>(`SELECT * FROM tickets WHERE id=$1${lock ? ' FOR UPDATE' : ''}`, [
        id,
      ])
    ).rows[0];
  }

  async actions(id: string): Promise<TicketAction[]> {
    return (
      await this.db.query<TicketAction>(
        'SELECT * FROM ticket_actions WHERE ticket_id=$1 ORDER BY created_at,id',
        [id],
      )
    ).rows;
  }

  async action(ticketId: string, id: string): Promise<TicketAction | undefined> {
    return (
      await this.db.query<TicketAction>(
        'SELECT * FROM ticket_actions WHERE ticket_id=$1 AND id=$2 FOR UPDATE',
        [ticketId, id],
      )
    ).rows[0];
  }

  async addAction(
    ticketId: string,
    details: string,
    adminId: string,
    kind: TicketAction['kind'],
  ): Promise<TicketAction> {
    const result = await this.db.query<TicketAction>(
      'INSERT INTO ticket_actions(ticket_id,details,created_by,kind) VALUES ($1,$2,$3,$4) RETURNING *',
      [ticketId, details, adminId, kind],
    );
    const row = result.rows[0];
    if (!row) throw new Error('Action insert returned no row');
    return row;
  }

  async progress(id: string): Promise<void> {
    await this.db.query(
      "UPDATE tickets SET status='in_progress',updated_at=clock_timestamp() WHERE id=$1 AND status='open'",
      [id],
    );
  }

  async resolve(id: string): Promise<void> {
    await this.db.query(
      "UPDATE tickets SET status='resolved',resolved_at=clock_timestamp(),updated_at=clock_timestamp() WHERE id=$1",
      [id],
    );
  }

  async editAction(
    ticketId: string,
    id: string,
    details: string,
    adminId: string,
  ): Promise<TicketAction> {
    const result = await this.db.query<TicketAction>(
      'UPDATE ticket_actions SET details=$3,updated_by=$4,updated_at=clock_timestamp() WHERE ticket_id=$1 AND id=$2 RETURNING *',
      [ticketId, id, details, adminId],
    );
    const row = result.rows[0];
    if (!row) throw new Error('Locked action disappeared');
    return row;
  }

  async deleteAction(ticketId: string, id: string): Promise<void> {
    await this.db.query('DELETE FROM ticket_actions WHERE ticket_id=$1 AND id=$2', [ticketId, id]);
  }
}
