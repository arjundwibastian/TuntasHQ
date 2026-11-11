import { z } from 'zod';
import { textSchema } from '../../shared/http/validation.js';

// Explicit international format: do not guess a country code from a local number.
export const phoneSchema = z
  .string()
  .trim()
  .transform((value) => value.replace(/[\s()-]/g, ''))
  .pipe(
    z.string().regex(/^\+[1-9]\d{7,14}$/, 'Use an international phone number, e.g. +6281234567890'),
  );
const fields = { departmentName: textSchema(200), phone: phoneSchema, active: z.boolean() };
export const createReporterSchema = z.strictObject({
  ...fields,
  active: fields.active.default(true),
});
export const updateReporterSchema = z
  .strictObject(fields)
  .partial()
  .refine((value) => Object.keys(value).length > 0, 'Provide a change');
export type ReporterInput = z.infer<typeof createReporterSchema>;
export type ReporterUpdate = z.infer<typeof updateReporterSchema>;
