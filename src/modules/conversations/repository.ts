import { type Pool, type PoolClient } from 'pg';
import { type Reporter } from '../reporters/repository.js';
import { type IncomingMessage } from '../whatsapp/types.js';

export type SessionState =
  'waiting_problem' | 'waiting_location' | 'submitted' | 'cancelled' | 'expired' | 'failed';
export interface ReportingSession {
  id: string;
  generation: string;
  reporter_id: string | null;
  bound_phone: string;
  binding_id: string;
  state: SessionState;
  problem: string | null;
  location: string | null;
  last_user_message_at: Date;
  expires_at: Date;
  revision: number;
  terminal_reason: string | null;
}
export interface ExpirationCandidate {
  id: string;
  reporter_id: string;
  revision: number;
}

export class ConversationRepository {
  constructor(private readonly db: Pool | PoolClient) {}

  async recordEvent(message: IncomingMessage): Promise<boolean> {
    const result = await this.db.query(
      "INSERT INTO incoming_events(provider_message_id,provider_at,received_at,outcome) VALUES ($1,$2,$3,'received') ON CONFLICT DO NOTHING RETURNING provider_message_id",
      [message.id, message.providerAt, message.receivedAt],
    );
    return result.rowCount === 1;
  }

  async finishEvent(
    id: string,
    reporterId: string | null,
    sessionId: string | null,
    at: Date,
    outcome: string,
  ): Promise<void> {
    await this.db.query(
      'UPDATE incoming_events SET reporter_id=$2,session_id=$3,admitted_at=$4,outcome=$5 WHERE provider_message_id=$1',
      [id, reporterId, sessionId, at, outcome],
    );
  }

  async latest(reporterId: string): Promise<ReportingSession | undefined> {
    return (
      await this.db.query<ReportingSession>(
        'SELECT * FROM reporting_sessions WHERE reporter_id=$1 ORDER BY generation DESC LIMIT 1 FOR UPDATE',
        [reporterId],
      )
    ).rows[0];
  }

  async find(id: string): Promise<ReportingSession | undefined> {
    return (
      await this.db.query<ReportingSession>(
        'SELECT * FROM reporting_sessions WHERE id=$1 FOR UPDATE',
        [id],
      )
    ).rows[0];
  }

  async latestProviderTime(reporterId: string): Promise<Date | null> {
    const result = await this.db.query<{ latest: Date | null }>(
      'SELECT max(provider_at) AS latest FROM incoming_events WHERE reporter_id=$1',
      [reporterId],
    );
    return result.rows[0]?.latest ?? null;
  }

  async start(reporter: Reporter, providerAt: Date): Promise<ReportingSession> {
    const result = await this.db.query<ReportingSession>(
      `INSERT INTO reporting_sessions(reporter_id,bound_phone,binding_id,state,last_user_message_at,expires_at)
      VALUES ($1,$2,$3,'waiting_problem',$4,$4::timestamptz+interval '10 minutes') RETURNING *`,
      [reporter.id, reporter.phone, reporter.binding_id, providerAt],
    );
    const row = result.rows[0];
    if (!row) throw new Error('Session insert returned no row');
    return row;
  }

  async save(session: ReportingSession): Promise<void> {
    await this.db.query(
      `UPDATE reporting_sessions SET state=$2,problem=$3,location=$4,last_user_message_at=$5,
      expires_at=$6,revision=$7,terminal_reason=$8,updated_at=clock_timestamp() WHERE id=$1`,
      [
        session.id,
        session.state,
        session.problem,
        session.location,
        session.last_user_message_at,
        session.expires_at,
        session.revision,
        session.terminal_reason,
      ],
    );
  }

  async cancelForReporter(id: string, reason: string): Promise<void> {
    await this.db.query(
      "UPDATE reporting_sessions SET state='cancelled',terminal_reason=$2,revision=revision+1,updated_at=clock_timestamp() WHERE reporter_id=$1 AND state IN ('waiting_problem','waiting_location')",
      [id, reason],
    );
  }

  async due(limit: number): Promise<ExpirationCandidate[]> {
    return (
      await this.db.query<ExpirationCandidate>(
        "SELECT id,reporter_id,revision FROM reporting_sessions WHERE state IN ('waiting_problem','waiting_location') AND expires_at <= clock_timestamp() AND reporter_id IS NOT NULL ORDER BY expires_at LIMIT $1",
        [limit],
      )
    ).rows;
  }
}
