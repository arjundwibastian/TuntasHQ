export interface Logger {
  info(fields: Record<string, unknown> | string, message?: string): void;
  warn(fields: Record<string, unknown> | string, message?: string): void;
  error(fields: Record<string, unknown> | string, message?: string): void;
}

const sensitive = /password|token|authorization|secret|credential/i;
function redact(value: unknown): unknown {
  if (value instanceof Date) return value.toISOString();
  if (Array.isArray(value)) return value.map((item: unknown) => redact(item));
  if (value !== null && typeof value === 'object') {
    return Object.fromEntries(
      Object.entries(value).map(([key, item]: [string, unknown]) => [
        key,
        sensitive.test(key) ? '[REDACTED]' : redact(item),
      ]),
    );
  }
  return value;
}

export function createLogger(
  level: string,
  write: (line: string) => void = (line) => {
    process.stdout.write(`${line}\n`);
  },
): Logger {
  const priorities: Record<string, number> = {
    debug: 10,
    info: 20,
    warn: 30,
    error: 40,
    silent: 100,
  };
  const log = (
    severity: 'info' | 'warn' | 'error',
    fields: Record<string, unknown> | string,
    message?: string,
  ): void => {
    if ((priorities[severity] ?? 0) < (priorities[level] ?? 20)) return;
    write(
      JSON.stringify({
        level: severity,
        time: new Date().toISOString(),
        message: typeof fields === 'string' ? fields : message,
        fields: typeof fields === 'string' ? undefined : redact(fields),
      }),
    );
  };
  return {
    info: (fields, message) => {
      log('info', fields, message);
    },
    warn: (fields, message) => {
      log('warn', fields, message);
    },
    error: (fields, message) => {
      log('error', fields, message);
    },
  };
}
