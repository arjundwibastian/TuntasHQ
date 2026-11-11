import { loadAdminSetup, loadDatabaseUrl } from '../src/config/env.js';
import { createPool } from '../src/db/database.js';
import { setupAdmin } from '../src/modules/auth/service.js';

const pool = createPool(loadDatabaseUrl());
try {
  const input = loadAdminSetup();
  await setupAdmin(pool, input.username, input.password);
  console.log('Single admin created.');
} finally {
  await pool.end();
}
