import { loadDatabaseUrl } from '../src/config/env.js';
import { createPool } from '../src/db/database.js';
import { migrate } from '../src/db/migrate.js';

const pool = createPool(loadDatabaseUrl());
try {
  await migrate(pool);
  console.log('Migrations applied.');
} finally {
  await pool.end();
}
