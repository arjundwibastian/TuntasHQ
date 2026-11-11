import { type Pool } from 'pg';
import { type Logger } from '../../shared/logger.js';
import { transaction, databaseClock, type DatabaseClock } from '../../db/database.js';
import { ReporterRepository, type Reporter } from '../reporters/repository.js';
import { OutboxRepository } from '../whatsapp/outbox-repository.js';
import { type IncomingMessage } from '../whatsapp/types.js';
import { TicketRepository } from '../tickets/repository.js';
import {
  ConversationRepository,
  type ReportingSession,
  type ExpirationCandidate,
} from './repository.js';
import {
  currentQuestion,
  expirationNotice,
  guidance,
  isActive,
  restart,
  textRequired,
} from './copy.js';

export class ConversationService {
  constructor(
    private readonly pool: Pool,
    private readonly logger: Logger,
    private readonly clock: DatabaseClock = databaseClock,
  ) {}

  async receive(message: IncomingMessage): Promise<void> {
    const result = await transaction(this.pool, async (client) => {
      const conversations = new ConversationRepository(client);
      const outbox = new OutboxRepository(client);
      // Deduplication precedes expiry and every state mutation. The insert rolls back on failure.
      if (!(await conversations.recordEvent(message))) return { outcome: 'duplicate' };
      const reporter = await new ReporterRepository(client).findByPhoneLocked(message.phone);
      const now = await this.clock(client);
      if (!reporter?.active) {
        await conversations.finishEvent(message.id, null, null, now, 'unauthorized');
        return { outcome: 'unauthorized', admittedAt: now };
      }
      let session = await conversations.latest(reporter.id);
      const finish = async (
        outcome: string,
      ): Promise<{
        outcome: string;
        reporterId: string;
        sessionId: string | null;
        admittedAt: Date;
      }> => {
        await conversations.finishEvent(message.id, reporter.id, session?.id ?? null, now, outcome);
        return {
          outcome,
          reporterId: reporter.id,
          sessionId: session?.id ?? null,
          admittedAt: now,
        };
      };
      const latest = await conversations.latestProviderTime(reporter.id);
      // Provider precision is one second; allow events in the binding's creation second.
      if (
        message.providerAt.getTime() <
          Math.floor(reporter.phone_bound_at.getTime() / 1000) * 1000 ||
        (latest && message.providerAt < latest)
      )
        return finish('older_event');
      if (session && isActive(session) && session.expires_at <= now) {
        await this.terminalize(session, 'expired', 'inactivity', conversations, outbox, reporter);
      }
      const text =
        message.content.kind === 'text' || message.content.kind === 'caption'
          ? message.content.text.trim()
          : '';
      const command =
        message.content.kind === 'text' && text.startsWith('/') ? text.toLowerCase() : null;
      if (!session || !isActive(session)) {
        if (command === '/report' && message.providerAt.getTime() + 600_000 > now.getTime()) {
          if (session) await outbox.cancelDraftMessages(session.id);
          session = await conversations.start(reporter, message.providerAt);
          await outbox.enqueue(reporter, 'prompt', currentQuestion(session), message.id, session);
          return finish('started');
        }
        if (message.content.kind !== 'reaction') {
          let reply = guidance;
          if (command === '/cancel') reply = 'Tidak ada laporan aktif untuk dibatalkan.';
          else if (
            command === '/report' ||
            (command === null && (session?.state === 'expired' || session?.state === 'failed'))
          )
            reply = restart;
          // Never associate idle guidance with a submitted draft: no "not created" claim about a saved ticket.
          await outbox.enqueue(reporter, 'guidance', reply, message.id);
        }
        return finish('idle');
      }
      if (command === '/cancel') {
        await this.terminalize(
          session,
          'cancelled',
          'user_cancelled',
          conversations,
          outbox,
          reporter,
        );
        await outbox.enqueue(reporter, 'cancel', 'Laporan dibatalkan.', message.id, session);
        return finish('cancelled');
      }
      session.last_user_message_at =
        message.providerAt > session.last_user_message_at
          ? message.providerAt
          : session.last_user_message_at;
      session.expires_at = new Date(session.last_user_message_at.getTime() + 600_000);
      session.revision += 1;
      let reply: string | undefined;
      let purpose: 'prompt' | 'guidance' = 'guidance';
      if (command === '/report') {
        reply = currentQuestion(session);
        purpose = 'prompt';
      } else if (command !== null) reply = guidance;
      else if (message.content.kind === 'reaction') {
        /* User activity, but never reply to a reaction. */
      } else if (!text || text.includes('\0') || [...text].length > 2000) reply = textRequired;
      else if (session.state === 'waiting_problem') {
        session.problem = text;
        session.state = 'waiting_location';
        reply = currentQuestion(session);
        purpose = 'prompt';
      } else {
        session.location = text;
        const ticket = await new TicketRepository(client).submit(session, reporter);
        session.state = 'submitted';
        session.terminal_reason = 'ticket_created';
        await conversations.save(session);
        await outbox.cancelDraftMessages(session.id);
        await outbox.enqueue(
          reporter,
          'acknowledgment',
          `Laporan ${ticket.reference} berhasil dicatat.\nKendala: ${ticket.problem}\nLokasi: ${ticket.location}`,
          message.id,
          session,
          ticket.id,
        );
        return finish('submitted');
      }
      await conversations.save(session);
      // Non-advancing activity keeps existing failed current-question prompts relevant.
      if (reply) await outbox.enqueue(reporter, purpose, reply, message.id, session);
      return finish('active');
    });
    this.logger.info(
      {
        providerMessageId: message.id,
        providerAt: message.providerAt,
        receivedAt: message.receivedAt,
        contentType: message.content.kind,
        ...result,
      },
      'incoming_processed',
    );
  }

  async expire(candidate: ExpirationCandidate): Promise<boolean> {
    return transaction(this.pool, async (client) => {
      const reporter = await new ReporterRepository(client).find(candidate.reporter_id, true);
      if (!reporter?.active) return false;
      const repo = new ConversationRepository(client);
      const session = await repo.find(candidate.id);
      const now = await this.clock(client);
      if (
        !session ||
        session.reporter_id !== reporter.id ||
        !isActive(session) ||
        session.revision !== candidate.revision ||
        session.expires_at > now ||
        session.binding_id !== reporter.binding_id
      )
        return false;
      await this.terminalize(
        session,
        'expired',
        'inactivity',
        repo,
        new OutboxRepository(client),
        reporter,
      );
      return true;
    });
  }

  async expireDue(): Promise<number> {
    const due = await new ConversationRepository(this.pool).due(100);
    let count = 0;
    for (const candidate of due) if (await this.expire(candidate)) count += 1;
    return count;
  }

  async failDraft(
    reporterId: string,
    sessionId: string,
    revision: number,
    reason: string,
  ): Promise<void> {
    await transaction(this.pool, async (client) => {
      const reporter = await new ReporterRepository(client).find(reporterId, true);
      if (!reporter?.active) return;
      const repo = new ConversationRepository(client);
      const session = await repo.find(sessionId);
      if (
        !session ||
        session.reporter_id !== reporter.id ||
        !isActive(session) ||
        session.revision !== revision ||
        session.binding_id !== reporter.binding_id
      )
        return;
      await this.terminalize(
        session,
        'failed',
        reason,
        repo,
        new OutboxRepository(client),
        reporter,
      );
    });
    this.logger.error({ reporterId, sessionId, reason }, 'draft_processing_failed');
  }

  private async terminalize(
    session: ReportingSession,
    state: 'expired' | 'cancelled' | 'failed',
    reason: string,
    repo: ConversationRepository,
    outbox: OutboxRepository,
    reporter: Reporter,
  ): Promise<void> {
    session.state = state;
    session.terminal_reason = reason;
    session.revision += 1;
    await repo.save(session);
    await outbox.cancelDraftMessages(session.id);
    if (state !== 'cancelled')
      await outbox.enqueue(
        reporter,
        'expiration',
        expirationNotice,
        `terminal:${session.id}`,
        session,
      );
  }
}
