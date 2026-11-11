import { z } from 'zod';
import { type Config } from '../../config/env.js';
import { type MessageSender, SendFailure } from './types.js';

const acceptedSchema = z.object({ messages: z.array(z.object({ id: z.string().min(1) })).min(1) });

export function createMetaSender(config: Config, fetcher: typeof fetch = fetch): MessageSender {
  return {
    async send(phone: string, text: string): Promise<string> {
      let response: Response;
      try {
        response = await fetcher(
          `https://graph.facebook.com/${config.META_GRAPH_VERSION}/${config.META_PHONE_NUMBER_ID}/messages`,
          {
            method: 'POST',
            headers: {
              Authorization: `Bearer ${config.META_ACCESS_TOKEN}`,
              'Content-Type': 'application/json',
            },
            body: JSON.stringify({
              messaging_product: 'whatsapp',
              recipient_type: 'individual',
              to: phone.slice(1),
              type: 'text',
              text: { body: text, preview_url: false },
            }),
            signal: AbortSignal.timeout(10_000),
          },
        );
      } catch {
        // Acceptance is unknown on transport errors. Automatic resend could duplicate a reply.
        throw new SendFailure('ambiguous', 'transport_outcome_unknown');
      }
      if (!response.ok) {
        await response.body?.cancel().catch(() => undefined);
        throw new SendFailure(
          response.status === 429 || response.status >= 500 ? 'transient' : 'permanent',
          `meta_http_${response.status}`,
        );
      }
      let payload: unknown;
      try {
        payload = await response.json();
      } catch {
        throw new SendFailure('ambiguous', 'invalid_acceptance_response');
      }
      const parsed = acceptedSchema.safeParse(payload);
      const first = parsed.success ? parsed.data.messages[0] : undefined;
      if (!first) throw new SendFailure('ambiguous', 'missing_provider_message_id');
      return first.id;
    },
  };
}
