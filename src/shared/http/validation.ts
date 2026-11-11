import { z } from 'zod';

export const idSchema = z.string().uuid();
export const paginationSchema = z.object({
  page: z.coerce.number().int().min(1).max(1_000_000).default(1),
  limit: z.coerce.number().int().min(1).max(100).default(20),
});
export type Pagination = z.infer<typeof paginationSchema>;

// Count Unicode code points consistently with PostgreSQL char_length.
export function textSchema(limit: number): z.ZodType<string> {
  return z
    .string()
    .trim()
    .refine(
      (value) => !value.includes('\0') && [...value].length >= 1 && [...value].length <= limit,
      `Use nonblank text of at most ${limit} characters without NUL`,
    );
}
