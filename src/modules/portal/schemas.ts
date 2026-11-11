import { z } from 'zod';
import { paginationSchema } from '../../shared/http/validation.js';
import { usernameSchema } from '../reporters/schemas.js';
export const portalLoginSchema = z.strictObject({
  username: usernameSchema,
  password: z.string().min(1).max(1024),
});
export const portalTicketQuery = paginationSchema
  .extend({
    q: z
      .string()
      .trim()
      .max(200)
      .refine((value) => !value.includes('\0'))
      .optional(),
    department: z
      .string()
      .min(1)
      .max(200)
      .refine((value) => !value.includes('\0'))
      .optional(),
    status: z.enum(['open', 'in_progress', 'resolved']).optional(),
  })
  .strict();
export type PortalTicketQuery = z.infer<typeof portalTicketQuery>;
