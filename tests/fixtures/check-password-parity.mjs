import { execFileSync } from 'node:child_process';
import { verifyPassword } from '../../src/modules/auth/password.ts';

const fixture = JSON.parse(
  execFileSync('go', ['run', './tests/fixtures/go-hash'], { encoding: 'utf8', windowsHide: true }),
);
if (!(await verifyPassword(fixture.password, fixture.hash)))
  throw new Error('Go hash rejected by original Node verifier');
console.log('PASS: Go scrypt hash authenticated by original Node verifier (synthetic password).');
import console from 'node:console';
