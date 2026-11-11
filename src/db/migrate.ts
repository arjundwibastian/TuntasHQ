import { createHash } from 'node:crypto';
import { readdir, readFile } from 'node:fs/promises';
import { type Pool } from 'pg';
import { transaction } from './database.js';

export async function migrate(pool: Pool): Promise<void> {
  // Use the source SQL for both tsx and compiled startup commands; ship src/db/migrations.
  const directory = new URL('../../src/db/migrations/', import.meta.url);
  const fallback = new URL('../../../src/db/migrations/', import.meta.url);
  const source = import.meta.url.includes('/dist/') ? fallback : directory;
  const files = (await readdir(source)).filter((name) => /^\d+.*\.sql$/.test(name)).sort();
  await transaction(pool, async (client) => {
    await client.query('SELECT pg_advisory_xact_lock(74810321)');
    await client.query(
      'CREATE TABLE IF NOT EXISTS schema_migrations (name text PRIMARY KEY, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT clock_timestamp())',
    );
    for (const name of files) {
      const sql = await readFile(new URL(name, source), 'utf8');
      const checksum = createHash('sha256').update(sql).digest('hex');
      const existing = await client.query<{ checksum: string }>(
        'SELECT checksum FROM schema_migrations WHERE name=$1',
        [name],
      );
      if (existing.rows[0]) {
        if (existing.rows[0].checksum !== checksum)
          throw new Error(`Applied migration changed: ${name}`);
        continue;
      }
      await client.query(sql);
      await client.query('INSERT INTO schema_migrations(name,checksum) VALUES ($1,$2)', [
        name,
        checksum,
      ]);
    }
  });
}
