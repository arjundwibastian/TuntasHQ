import { Router, type RequestHandler } from 'express';
import { rateLimit } from 'express-rate-limit';
import { type AuthService } from './service.js';
import { loginController } from './controller.js';

export function authRoutes(auth: AuthService): Router {
  const router = Router();
  router.post(
    '/login',
    rateLimit({
      windowMs: 60_000,
      limit: 5,
      standardHeaders: 'draft-8',
      legacyHeaders: false,
      message: {
        error: {
          code: 'LOGIN_RATE_LIMIT',
          message: 'Too many login attempts; retry in one minute',
        },
      },
    }),
    loginController(auth),
  );
  return router;
}

export function requireAdmin(auth: AuthService): RequestHandler {
  return async (req, res, next) => {
    res.locals.adminId = await auth.authenticate(req.get('authorization'));
    next();
  };
}
