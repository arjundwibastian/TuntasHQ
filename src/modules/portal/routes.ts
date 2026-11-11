import { Router, type RequestHandler, type CookieOptions } from 'express';
import { rateLimit } from 'express-rate-limit';
import { type Config } from '../../config/env.js';
import { AppError } from '../../shared/errors/app-error.js';
import { idSchema } from '../../shared/http/validation.js';
import { portalLoginSchema, portalTicketQuery } from './schemas.js';
import { type PortalService } from './service.js';

export const portalCookie = 'tuntashq_reporter';
function readToken(cookie: string | undefined): string | undefined {
  return cookie
    ?.split(';')
    .map((part) => part.trim())
    .find((part) => part.startsWith(`${portalCookie}=`))
    ?.slice(portalCookie.length + 1);
}
export function portalRoutes(service: PortalService, config: Config): Router {
  const router = Router();
  const cookie: CookieOptions = {
    httpOnly: true,
    secure: config.NODE_ENV === 'production',
    sameSite: 'strict',
    path: '/api/portal',
  };
  const mutationGuard: RequestHandler = (req, _res, next) => {
    if (req.get('origin') !== config.PORTAL_ORIGIN || req.get('x-tuntashq-request') !== '1')
      throw new AppError(403, 'ORIGIN_REJECTED', 'Permintaan tidak diizinkan.');
    next();
  };
  router.post(
    '/auth/login',
    mutationGuard,
    rateLimit({
      windowMs: 60_000,
      limit: 5,
      standardHeaders: 'draft-8',
      legacyHeaders: false,
      message: {
        error: {
          code: 'LOGIN_RATE_LIMIT',
          message: 'Terlalu banyak percobaan. Coba lagi dalam satu menit.',
        },
      },
    }),
    async (req, res) => {
      const parsed = portalLoginSchema.safeParse(req.body as unknown);
      if (!parsed.success)
        throw new AppError(401, 'INVALID_CREDENTIALS', 'Username atau kata sandi tidak valid.');
      const { account, token } = await service.login(parsed.data.username, parsed.data.password);
      res.cookie(portalCookie, token, { ...cookie, maxAge: 3_600_000 }).json(account);
    },
  );
  // Idempotent logout also clears an already-expired browser cookie.
  router.post('/auth/logout', mutationGuard, async (req, res) => {
    await service.logout(readToken(req.get('cookie')));
    res.clearCookie(portalCookie, cookie).status(204).end();
  });
  router.use(async (req, res, next) => {
    try {
      res.locals.reporter = await service.authenticate(readToken(req.get('cookie')));
      next();
    } catch (error: unknown) {
      if (error instanceof AppError && error.status === 401) res.clearCookie(portalCookie, cookie);
      next(error);
    }
  });
  router.get('/auth/me', (_req, res) => {
    res.json(res.locals.reporter as unknown);
  });
  router.get('/tickets', async (req, res) => {
    res.json(await service.list(portalTicketQuery.parse(req.query)));
  });
  router.get('/tickets/:id', async (req, res) => {
    res.json(await service.ticket(idSchema.parse(req.params.id)));
  });
  router.use((_req, res) => {
    res.status(404).json({ error: { code: 'NOT_FOUND', message: 'Endpoint tidak ditemukan.' } });
  });
  return router;
}
