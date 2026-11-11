import { randomUUID } from 'node:crypto';
import { type Pool, type PoolClient } from 'pg';
import { type Reporter } from '../reporters/repository.js';
import { type ReportingSession } from '../conversations/repository.js';
import { type DeliveryUpdate } from './types.js';

export type Purpose = 'prompt' | 'guidance' | 'cancel' | 'expiration' | 'acknowledgment';
export interface OutgoingMessage {
  id: string;
  reporter_id: string | null;
  bound_phone: string;
  binding_id: string;
  session_id: string | null;
  ticket_id: string | null;
  purpose: Purpose;
  expected_state: string | null;
  expected_revision: number | null;
  body: string;
  attempts: number;
  claim_id: string | null;
  created_at: Date;
}

// Keep surrogate pairs intact and conservatively cap both UTF-16 units and code
// points below Meta's text limit; never truncate saved answers.
export function splitMessage(text: string): string[] {
  const parts: string[] = [];
  let part = '';
  for (const character of text) {
    if (part.length + character.length > 4000) {
      parts.push(part);
      part = '';
    }
    part += character;
  }
  if (part) parts.push(part);
  return parts;
}

export class OutboxRepository {
  constructor(private readonly db: Pool | PoolClient) {}

  async enqueue(
    reporter: Reporter,
    purpose: Purpose,
    text: string,
    key: string,
    session?: ReportingSession,
    ticketId?: string,
  ): Promise<void> {
    const parts = splitMessage(text);
    for (const [part, body] of parts.entries()) {
      await this.db.query(
        `INSERT INTO outgoing_messages(dedupe_key,reporter_id,bound_phone,binding_id,session_id,ticket_id,purpose,expected_state,expected_revision,body,part,group_key)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT (dedupe_key) DO NOTHING`,
        [
          `${key}:${part}`,
          reporter.id,
          reporter.phone,
          reporter.binding_id,
          session?.id ?? null,
          ticketId ?? null,
          purpose,
          session?.state ?? null,
          session?.revision ?? null,
          body,
          part,
          key,
        ],
      );
    }
  }

  async cancelForReporter(id: string): Promise<void> {
    await this.db.query(
      "UPDATE outgoing_messages SET state='cancelled',updated_at=clock_timestamp() WHERE reporter_id=$1 AND state IN ('pending','claimed')",
      [id],
    );
  }

  async cancelDraftMessages(sessionId: string): Promise<void> {
    await this.db.query(
      "UPDATE outgoing_messages SET state='cancelled',updated_at=clock_timestamp() WHERE session_id=$1 AND purpose <> 'acknowledgment' AND state IN ('pending','claimed')",
      [sessionId],
    );
  }

  async claim(): Promise<OutgoingMessage | undefined> {
    return (
      await this.db.query<OutgoingMessage>(
        `WITH candidate AS (
      SELECT o.id FROM outgoing_messages o WHERE o.state='pending' AND o.available_at <= clock_timestamp()
      AND NOT EXISTS (SELECT 1 FROM outgoing_messages earlier WHERE earlier.group_key=o.group_key AND earlier.part<o.part AND earlier.state <> 'accepted')
      ORDER BY o.created_at,o.part,o.id FOR UPDATE SKIP LOCKED LIMIT 1)
      UPDATE outgoing_messages o SET state='claimed',claim_id=$1,claimed_at=clock_timestamp(),attempts=attempts+1,updated_at=clock_timestamp()
      FROM candidate WHERE o.id=candidate.id RETURNING o.*`,
        [randomUUID()],
      )
    ).rows[0];
  }

  async beginDispatch(job: OutgoingMessage): Promise<boolean> {
    const result = await this.db.query(
      "UPDATE outgoing_messages SET state='sending',claimed_at=clock_timestamp(),updated_at=clock_timestamp() WHERE id=$1 AND claim_id=$2 AND state='claimed'",
      [job.id, job.claim_id],
    );
    return result.rowCount === 1;
  }

  async finish(
    job: OutgoingMessage,
    state: 'accepted' | 'cancelled' | 'failed' | 'ambiguous' | 'pending',
    reason: string | null,
    providerId: string | null = null,
  ): Promise<void> {
    await this.db.query(
      `UPDATE outgoing_messages SET state=$3,last_error=$4,provider_message_id=$5,
      available_at=clock_timestamp()+($6 * interval '1 second'), updated_at=clock_timestamp()
      WHERE id=$1 AND claim_id=$2 AND state IN ('claimed','sending')`,
      [job.id, job.claim_id, state, reason, providerId, Math.min(300, 2 ** job.attempts)],
    );
  }

  async recoverAbandonedClaims(): Promise<number> {
    // Claimed work has not crossed the dispatch boundary and is safe to recover.
    await this.db.query(
      "UPDATE outgoing_messages SET state='pending',claim_id=NULL,claimed_at=NULL,updated_at=clock_timestamp() WHERE state='claimed' AND claimed_at < clock_timestamp()-interval '1 minute'",
    );
    // Never steal a live call: HTTP timeout is 10s. A lost claim has ambiguous acceptance;
    // quarantine it instead of automatically duplicating an already accepted message.
    const result = await this.db.query(
      "UPDATE outgoing_messages SET state='ambiguous',last_error='abandoned_dispatch_claim',updated_at=clock_timestamp() WHERE state='sending' AND claimed_at < clock_timestamp()-interval '1 minute'",
    );
    await this.db.query(
      "UPDATE outgoing_messages o SET state='cancelled',last_error='earlier_part_unsent',updated_at=clock_timestamp() WHERE state='pending' AND EXISTS (SELECT 1 FROM outgoing_messages earlier WHERE earlier.group_key=o.group_key AND earlier.part<o.part AND earlier.state IN ('cancelled','failed','ambiguous'))",
    );
    return result.rowCount ?? 0;
  }

  async delivery(update: DeliveryUpdate): Promise<void> {
    await this.db.query(
      `UPDATE outgoing_messages SET delivery_status=$2,delivery_status_at=$3,updated_at=clock_timestamp()
      WHERE provider_message_id=$1 AND (delivery_status_at IS NULL OR delivery_status_at < $3)
      AND (delivery_status IS NULL OR CASE $2 WHEN 'read' THEN 3 WHEN 'delivered' THEN 2 ELSE 1 END >= CASE delivery_status WHEN 'read' THEN 3 WHEN 'delivered' THEN 2 ELSE 1 END)`,
      [update.id, update.status, update.at],
    );
  }
}
