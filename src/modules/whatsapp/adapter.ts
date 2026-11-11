import { createHmac, timingSafeEqual } from 'node:crypto';
import { z } from 'zod';
import { AppError } from '../../shared/errors/app-error.js';
import { type IncomingMessage, type DeliveryUpdate, type IncomingContent } from './types.js';

const timestamp = z
  .string()
  .regex(/^\d{1,12}$/)
  .transform((value) => new Date(Number(value) * 1000));
const messageSchema = z.object({
  id: z.string().min(1).max(512),
  from: z.string().regex(/^[1-9]\d{7,14}$/),
  timestamp,
  type: z.string(),
  text: z.object({ body: z.string() }).optional(),
  image: z.object({ caption: z.string().optional() }).optional(),
  group_id: z.unknown().optional(),
});
const statusSchema = z.object({
  id: z.string().min(1),
  status: z.enum(['sent', 'delivered', 'read', 'failed']),
  timestamp,
});
const envelopeSchema = z.object({
  object: z.literal('whatsapp_business_account'),
  entry: z.array(
    z.object({ changes: z.array(z.object({ field: z.string(), value: z.unknown() })) }),
  ),
});
const valueSchema = z.object({
  metadata: z.object({ phone_number_id: z.string() }),
  messages: z.array(messageSchema).optional(),
  statuses: z.array(statusSchema).optional(),
});

const verificationSchema = z.object({
  'hub.mode': z.literal('subscribe'),
  'hub.verify_token': z.string(),
  'hub.challenge': z.string().min(1).max(512),
});

export function verifySubscription(query: unknown, verifyToken: string): string {
  const input = verificationSchema.parse(query);
  const supplied = Buffer.from(input['hub.verify_token']);
  const expected = Buffer.from(verifyToken);
  if (supplied.length !== expected.length || !timingSafeEqual(supplied, expected)) {
    throw new AppError(401, 'INVALID_VERIFY_TOKEN', 'Verification failed');
  }
  return input['hub.challenge'];
}

export function verifySignature(body: Buffer, signature: string | undefined, secret: string): void {
  if (!signature || !/^sha256=[0-9a-f]{64}$/.test(signature))
    throw new AppError(401, 'INVALID_SIGNATURE', 'Invalid webhook signature');
  const expected = createHmac('sha256', secret).update(body).digest();
  if (!timingSafeEqual(expected, Buffer.from(signature.slice(7), 'hex')))
    throw new AppError(401, 'INVALID_SIGNATURE', 'Invalid webhook signature');
}

export function adaptWebhook(
  payload: unknown,
  phoneNumberId: string,
  receivedAt: Date,
  maxFutureSkewSeconds: number,
): { messages: IncomingMessage[]; statuses: DeliveryUpdate[] } {
  const envelope = envelopeSchema.parse(payload);
  const messages: IncomingMessage[] = [];
  const statuses: DeliveryUpdate[] = [];
  for (const entry of envelope.entry) {
    for (const change of entry.changes) {
      if (change.field !== 'messages') continue;
      const value = valueSchema.parse(change.value);
      // Only the configured test endpoint is admitted; other app subscriptions stay isolated.
      if (value.metadata.phone_number_id !== phoneNumberId) continue;
      for (const message of value.messages ?? []) {
        if (message.group_id !== undefined) continue;
        if (message.timestamp.getTime() > receivedAt.getTime() + maxFutureSkewSeconds * 1000) {
          throw new AppError(
            400,
            'FUTURE_TIMESTAMP',
            'Provider timestamp exceeds configured clock skew',
          );
        }
        let content: IncomingContent = { kind: 'unsupported' };
        if (message.type === 'text') {
          if (!message.text)
            throw new AppError(400, 'INVALID_PROVIDER_MESSAGE', 'Text body missing');
          content = { kind: 'text', text: message.text.body };
        } else if (message.type === 'image' && message.image?.caption !== undefined) {
          content = { kind: 'caption', text: message.image.caption };
        } else if (message.type === 'reaction') content = { kind: 'reaction' };
        messages.push({
          id: message.id,
          phone: `+${message.from}`,
          providerAt: message.timestamp,
          receivedAt,
          content,
        });
      }
      for (const status of value.statuses ?? [])
        statuses.push({ id: status.id, status: status.status, at: status.timestamp });
    }
  }
  return { messages, statuses };
}
