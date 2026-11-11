import { type Pool } from 'pg';
import { type Logger } from '../../shared/logger.js';
import { transaction, databaseClock, type DatabaseClock } from '../../db/database.js';
import { ReporterRepository } from '../reporters/repository.js';
import { ConversationRepository } from '../conversations/repository.js';
import { isActive } from '../conversations/copy.js';
import { OutboxRepository, type OutgoingMessage } from './outbox-repository.js';
import { type MessageSender, SendFailure, type DeliveryUpdate } from './types.js';

export class OutboxService {
  constructor(
    private readonly pool: Pool,
    private readonly sender: MessageSender,
    private readonly logger: Logger,
    private readonly clock: DatabaseClock = databaseClock,
  ) {}

  async dispatchOne(): Promise<boolean> {
    const job = await new OutboxRepository(this.pool).claim();
    if (!job) return false;
    const repo = new OutboxRepository(this.pool);
    if (!(await this.applicable(job))) {
      await repo.finish(job, 'cancelled', 'no_longer_applicable');
      return true;
    }
    if (!(await repo.beginDispatch(job))) return true;
    // No database transaction or row lock spans the network request. A committed
    // authorization change after this check cannot recall provider-accepted work.
    let providerId: string;
    try {
      providerId = await this.sender.send(job.bound_phone, job.body);
    } catch (error: unknown) {
      const failure =
        error instanceof SendFailure
          ? error
          : new SendFailure('ambiguous', 'unexpected_transport_failure');
      const state =
        failure.category === 'transient' && job.attempts < 5
          ? 'pending'
          : failure.category === 'ambiguous'
            ? 'ambiguous'
            : 'failed';
      await repo.finish(job, state, failure.reason);
      this.logger.warn(
        {
          outgoingId: job.id,
          sessionId: job.session_id,
          state,
          reason: failure.reason,
          attempt: job.attempts,
        },
        'outgoing_failed',
      );
      return true;
    }
    // A persistence failure here leaves a sending claim. Recovery marks it ambiguous;
    // it must never enter the automatic transport retry path above.
    await repo.finish(job, 'accepted', null, providerId);
    this.logger.info(
      { outgoingId: job.id, providerMessageId: providerId, purpose: job.purpose },
      'outgoing_accepted',
    );
    return true;
  }

  async delivery(update: DeliveryUpdate): Promise<void> {
    await new OutboxRepository(this.pool).delivery(update);
  }

  async recover(): Promise<void> {
    const count = await new OutboxRepository(this.pool).recoverAbandonedClaims();
    if (count) this.logger.warn({ count }, 'ambiguous_outgoing_claims_recovered');
  }

  private async applicable(job: OutgoingMessage): Promise<boolean> {
    if (!job.reporter_id) return false;
    return transaction(this.pool, async (client) => {
      const reporter = await new ReporterRepository(client).find(job.reporter_id ?? '', true);
      if (
        !reporter?.active ||
        reporter.phone !== job.bound_phone ||
        reporter.binding_id !== job.binding_id
      )
        return false;
      const now = await this.clock(client);
      const conversations = new ConversationRepository(client);
      const latest = await conversations.latest(reporter.id);
      // Free-text replies require the user-initiated 24-hour service window.
      const lastInbound = await conversations.latestProviderTime(reporter.id);
      if (!lastInbound || now.getTime() - lastInbound.getTime() >= 86_400_000) return false;
      if (job.purpose === 'acknowledgment') {
        const session = job.session_id ? await conversations.find(job.session_id) : undefined;
        return session?.state === 'submitted' && job.ticket_id !== null;
      }
      if (!job.session_id) return !latest || !isActive(latest);
      if (!latest || latest.id !== job.session_id) return false;
      if (job.purpose === 'expiration')
        return latest.state === 'expired' || latest.state === 'failed';
      if (job.purpose === 'cancel')
        return latest.state === 'cancelled' && latest.terminal_reason === 'user_cancelled';
      if (!isActive(latest) || latest.expires_at <= now || latest.state !== job.expected_state)
        return false;
      // A failed question is still relevant after non-advancing user activity.
      return job.purpose === 'prompt' || latest.revision === job.expected_revision;
    });
  }
}
