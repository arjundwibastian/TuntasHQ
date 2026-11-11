import { randomBytes, scrypt, timingSafeEqual } from 'node:crypto';

const work = { N: 32768, r: 8, p: 1, maxmem: 64 * 1024 * 1024 };
function derive(password: string, salt: string): Promise<Buffer> {
  return new Promise((resolve, reject) => {
    scrypt(password, salt, 64, work, (error, key) => {
      if (error) reject(error);
      else resolve(key);
    });
  });
}

export async function hashPassword(password: string): Promise<string> {
  const salt = randomBytes(16).toString('hex');
  const key = await derive(password, salt);
  return `scrypt$${work.N}$${work.r}$${work.p}$${salt}$${key.toString('hex')}`;
}

export async function verifyPassword(password: string, encoded: string): Promise<boolean> {
  if (encoded.split('$').length !== 6) return false;
  const [algorithm, n, r, p, salt, digest] = encoded.split('$');
  if (
    algorithm !== 'scrypt' ||
    n !== String(work.N) ||
    r !== String(work.r) ||
    p !== String(work.p) ||
    !salt ||
    !digest ||
    !/^[a-f0-9]{32}$/.test(salt) ||
    !/^[a-f0-9]{128}$/.test(digest)
  )
    return false;
  return timingSafeEqual(await derive(password, salt), Buffer.from(digest, 'hex'));
}
