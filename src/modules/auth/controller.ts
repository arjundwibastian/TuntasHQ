import { type Request, type Response } from 'express';
import { z } from 'zod';
import { type AuthService } from './service.js';

const loginSchema = z.strictObject({
  username: z.string().trim().min(1).max(100),
  password: z.string().min(1).max(1024),
});
export function loginController(auth: AuthService): (req: Request, res: Response) => Promise<void> {
  return async (req, res) => {
    const input = loginSchema.parse(req.body as unknown);
    res.setHeader('Cache-Control', 'no-store');
    res.json(await auth.login(input.username, input.password));
  };
}
