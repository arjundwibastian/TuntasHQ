import { z } from 'zod';

const databaseUrl = z
  .string()
  .url()
  .refine((value) => /^postgres(ql)?:/.test(value), 'Use a PostgreSQL URL');
const databaseEnv = z.object({ DATABASE_URL: databaseUrl });
const runtimeEnv = databaseEnv.extend({
  NODE_ENV: z.enum(['development', 'test', 'production']).default('development'),
  HOST: z.string().min(1).default('127.0.0.1'),
  PORT: z.coerce.number().int().min(1).max(65535).default(3000),
  LOG_LEVEL: z.enum(['silent', 'error', 'warn', 'info', 'debug']).default('info'),
  PORTAL_ORIGIN: z
    .string()
    .url()
    .refine(
      (value) => new URL(value).origin === value,
      'Use an exact origin without a trailing slash',
    )
    .default('http://localhost:5173'),
  META_APP_SECRET: z.string().min(16),
  META_VERIFY_TOKEN: z.string().min(16),
  META_PHONE_NUMBER_ID: z.string().regex(/^\d+$/),
  META_ACCESS_TOKEN: z.string().min(1),
  META_GRAPH_VERSION: z.string().regex(/^v\d+\.0$/),
  META_MAX_FUTURE_SKEW_SECONDS: z.coerce.number().int().min(0).max(120).default(60),
});

export type Config = z.infer<typeof runtimeEnv>;

// Report only failing field names: schema errors must never echo credential values.
function parseEnvironment<T>(
  schema: z.ZodType<T, z.ZodTypeDef, unknown>,
  env: NodeJS.ProcessEnv,
): T {
  const result = schema.safeParse(env);
  if (!result.success) {
    throw new Error(
      `Invalid configuration: ${result.error.issues.map((i) => i.path.join('.')).join(', ')}`,
    );
  }
  return result.data;
}

export function loadConfig(env: NodeJS.ProcessEnv = process.env): Config {
  const config = parseEnvironment(runtimeEnv, env);
  if (config.NODE_ENV === 'production' && !config.PORTAL_ORIGIN.startsWith('https://'))
    throw new Error('Invalid configuration: PORTAL_ORIGIN must use HTTPS in production');
  return config;
}

export function loadDatabaseUrl(env: NodeJS.ProcessEnv = process.env): string {
  return parseEnvironment(databaseEnv, env).DATABASE_URL;
}

export function loadAdminSetup(env: NodeJS.ProcessEnv = process.env): {
  username: string;
  password: string;
} {
  const data = parseEnvironment(
    z.object({
      ADMIN_USERNAME: z.string().trim().min(1).max(100),
      ADMIN_PASSWORD: z.string().min(12).max(1024),
    }),
    env,
  );
  return { username: data.ADMIN_USERNAME, password: data.ADMIN_PASSWORD };
}
