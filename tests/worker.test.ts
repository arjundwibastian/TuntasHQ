import assert from 'node:assert/strict';
import { test } from 'node:test';
import { setTimeout } from 'node:timers/promises';
import { runWorker } from '../src/workers/worker.js';
import { createLogger } from '../src/shared/logger.js';

void test('deadline polling continues during a slow outgoing call and shutdown drains it', async () => {
  const controller = new AbortController();
  let polls = 0;
  let sends = 0;
  let release: () => void = () => {
    throw new Error('Dispatch was not started');
  };
  const blocked = new Promise<void>((resolve) => {
    release = resolve;
  });
  let observePoll: () => void = () => {
    throw new Error('Observer was not initialized');
  };
  const secondPoll = new Promise<void>((resolve) => {
    observePoll = resolve;
  });
  const running = runWorker(
    {
      expireDue: async () => {
        polls += 1;
        if (polls === 2) observePoll();
        return 0;
      },
    },
    {
      recover: async () => {},
      dispatchOne: async () => {
        sends += 1;
        await blocked;
        return true;
      },
    },
    createLogger('silent'),
    controller.signal,
  );
  try {
    await Promise.race([
      secondPoll,
      setTimeout(2500).then(() => {
        throw new Error('Deadline polling stalled behind outgoing call');
      }),
    ]);
    assert.ok(polls >= 2);
    assert.equal(sends, 1);
  } finally {
    controller.abort();
    release();
    await running;
  }
});
