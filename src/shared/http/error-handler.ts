import { type ErrorRequestHandler } from 'express';
import { type Logger } from '../logger.js';
import { ZodError } from 'zod';
import { AppError, errorCode } from '../errors/app-error.js';

export function errorHandler(logger: Logger): ErrorRequestHandler {
  return (error: unknown, _req, res, _next) => {
    // Express identifies error middleware by its four-argument arity.
    void _next;
    if (error instanceof AppError) {
      res.status(error.status).json({ error: { code: error.code, message: error.message } });
      return;
    }
    if (error instanceof ZodError) {
      res.status(400).json({
        error: {
          code: 'INVALID_INPUT',
          message: 'Invalid request input',
          fields: error.issues.map((issue) => issue.path.join('.')),
        },
      });
      return;
    }
    if (
      typeof error === 'object' &&
      error !== null &&
      'type' in error &&
      (error.type === 'entity.parse.failed' || error.type === 'entity.too.large')
    ) {
      res
        .status(400)
        .json({ error: { code: 'INVALID_BODY', message: 'Malformed or oversized request body' } });
      return;
    }
    // SQL errors may contain private content in detail/message; log only their code.
    logger.error(
      { errorCode: errorCode(error), requestId: res.locals.requestId as unknown },
      'request_failed',
    );
    res.status(500).json({
      error: { code: 'INTERNAL_ERROR', message: 'Request could not be saved; retry later' },
    });
  };
}
