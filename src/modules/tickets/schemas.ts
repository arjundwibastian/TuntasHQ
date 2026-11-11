import { z } from 'zod';
import { paginationSchema, textSchema } from '../../shared/http/validation.js';

export const ticketListSchema = paginationSchema.extend({
  status: z.enum(['open', 'in_progress', 'resolved']).optional(),
});
export const actionSchema = z.strictObject({ details: textSchema(4000) });
export type TicketListInput = z.infer<typeof ticketListSchema>;
