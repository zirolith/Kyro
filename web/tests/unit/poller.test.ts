import { describe, expect, it } from 'vitest';
import {
  createExecutionPoller,
  type ExecutionPoller,
  type PollerScheduler,
} from '../../src/features/execution/poller';
import type { GetExecutionOutcome } from '../../src/shared/api/executionClient';
import type { JobMetadata } from '../../src/shared/api/contracts';
import { makeJob } from '../support/fixtures';

class FakeScheduler implements PollerScheduler {
  time = 0;
  randomValue = 0.5;
  private nextId = 1;
  private readonly timers = new Map<number, { at: number; callback: () => void }>();

  now(): number {
    return this.time;
  }

  setTimeout(callback: () => void, delayMs: number): unknown {
    const id = this.nextId++;
    this.timers.set(id, { at: this.time + delayMs, callback });
    return id;
  }

  clearTimeout(handle: unknown): void {
    this.timers.delete(handle as number);
  }

  random(): number {
    return this.randomValue;
  }

  get pendingTimers(): number {
    return this.timers.size;
  }

  async advance(ms: number): Promise<void> {
    const target = this.time + ms;
    for (;;) {
      let nextId: number | null = null;
      let nextAt = Number.POSITIVE_INFINITY;
      for (const [id, timer] of this.timers) {
        if (timer.at <= target && (timer.at < nextAt || (timer.at === nextAt && id < (nextId ?? Infinity)))) {
          nextId = id;
          nextAt = timer.at;
        }
      }
      if (nextId === null) break;
      const timer = this.timers.get(nextId);
      this.timers.delete(nextId);
      this.time = nextAt;
      timer?.callback();
      await flush();
    }
    this.time = target;
    await flush();
  }
}

async function flush(): Promise<void> {
  for (let i = 0; i < 8; i += 1) await Promise.resolve();
}

interface PendingCall {
  jobId: string;
  signal: AbortSignal | undefined;
  resolve: (outcome: GetExecutionOutcome) => void;
}

function createGetHarness(autoResolveOnAbort = true) {
  const calls: PendingCall[] = [];
  const getExecution = async (
    jobId: string,
    options?: { signal?: AbortSignal },
  ): Promise<GetExecutionOutcome> => {
    return await new Promise<GetExecutionOutcome>((resolve) => {
      const call: PendingCall = { jobId, signal: options?.signal, resolve };
      calls.push(call);
      if (autoResolveOnAbort) {
        options?.signal?.addEventListener(
          'abort',
          () => resolve({ kind: 'failure', error: { kind: 'aborted', retryable: false } }),
          { once: true },
        );
      }
    });
  };
  return {
    calls,
    getExecution,
    resolve(index: number, outcome: GetExecutionOutcome) {
      const call = calls[index];
      if (!call) throw new Error(`missing call ${index}`);
      call.resolve(outcome);
    },
    success(job: JobMetadata): GetExecutionOutcome {
      return { kind: 'success', job };
    },
    failure(error: Extract<GetExecutionOutcome, { kind: 'failure' }>['error']): GetExecutionOutcome {
      return { kind: 'failure', error };
    },
  };
}

function makePoller(
  scheduler: FakeScheduler,
  getExecution: (jobId: string, options?: { signal?: AbortSignal }) => Promise<GetExecutionOutcome>,
  overrides: Partial<Parameters<typeof createExecutionPoller>[0]> = {},
): ExecutionPoller {
  return createExecutionPoller({
    getExecution,
    scheduler,
    ...overrides,
  });
}

describe('ExecutionPoller', () => {
  it('polls with 300ms initial delay, 1.5x growth, and resets on status change', async () => {
    const scheduler = new FakeScheduler();
    const get = createGetHarness();
    const poller = makePoller(scheduler, get.getExecution);
    const queued = makeJob({ status: 'queued' });
    poller.start(queued);

    expect(get.calls).toHaveLength(0);
    await scheduler.advance(299);
    expect(get.calls).toHaveLength(0);
    await scheduler.advance(1);
    expect(get.calls).toHaveLength(1);

    get.resolve(0, get.success(queued));
    await flush();
    await scheduler.advance(449);
    expect(get.calls).toHaveLength(1);
    await scheduler.advance(1);
    expect(get.calls).toHaveLength(2);

    get.resolve(1, get.success(queued));
    await flush();
    await scheduler.advance(674);
    expect(get.calls).toHaveLength(2);
    await scheduler.advance(1);
    expect(get.calls).toHaveLength(3);

    const processing = makeJob({ status: 'mock_processing', phase: 'mock_processing' });
    get.resolve(2, get.success(processing));
    await flush();
    expect(poller.getState().job?.status).toBe('mock_processing');
    await scheduler.advance(299);
    expect(get.calls).toHaveLength(3);
    await scheduler.advance(1);
    expect(get.calls).toHaveLength(4);

    const completed = makeJob({ status: 'completed', phase: 'cleanup' });
    const states: string[] = [];
    poller.subscribe((state) => states.push(`${state.status}:${state.stopReason ?? ''}`));
    get.resolve(3, get.success(completed));
    await flush();
    expect(poller.getState()).toEqual({
      status: 'stopped',
      job: completed,
      stopReason: 'terminal',
      refreshFailure: false,
    });
    expect(scheduler.pendingTimers).toBe(0);
    expect(states.at(-1)).toBe('stopped:terminal');
  });

  it('applies jitter bounds around the capped base delay', async () => {
    const scheduler = new FakeScheduler();
    scheduler.randomValue = 1;
    const get = createGetHarness();
    const poller = makePoller(scheduler, get.getExecution, { jitter: 0.2 });
    poller.start(makeJob());
    await scheduler.advance(359);
    expect(get.calls).toHaveLength(0);
    await scheduler.advance(1);
    expect(get.calls).toHaveLength(1);
  });

  it('keeps last confirmed state and backs off transient failures, then resumes normal schedule', async () => {
    const scheduler = new FakeScheduler();
    const get = createGetHarness();
    const poller = makePoller(scheduler, get.getExecution, { maxWindowMs: 60_000 });
    const queued = makeJob();
    poller.start(queued);
    await scheduler.advance(300);
    get.resolve(0, get.failure({ kind: 'network', retryable: true }));
    await flush();
    expect(poller.getState()).toMatchObject({ status: 'polling', job: queued, refreshFailure: true });
    await scheduler.advance(999);
    expect(get.calls).toHaveLength(1);
    await scheduler.advance(1);
    expect(get.calls).toHaveLength(2);

    get.resolve(1, get.failure({ kind: 'timeout', retryable: true }));
    await flush();
    await scheduler.advance(1999);
    expect(get.calls).toHaveLength(2);
    await scheduler.advance(1);
    expect(get.calls).toHaveLength(3);

    get.resolve(2, get.success(queued));
    await flush();
    expect(poller.getState().refreshFailure).toBe(false);
    await scheduler.advance(299);
    expect(get.calls).toHaveLength(3);
    await scheduler.advance(1);
    expect(get.calls).toHaveLength(4);
  });

  it('aborts a timed-out request and retries within the transient policy', async () => {
    const scheduler = new FakeScheduler();
    const get = createGetHarness();
    const poller = makePoller(scheduler, get.getExecution, { maxWindowMs: 60_000 });
    poller.start(makeJob());
    await scheduler.advance(300);
    expect(get.calls[0]?.signal?.aborted).toBe(false);
    await scheduler.advance(5_000);
    expect(get.calls[0]?.signal?.aborted).toBe(true);
    expect(poller.getState().refreshFailure).toBe(true);
    await scheduler.advance(1_000);
    expect(get.calls).toHaveLength(2);
  });

  const stopCases: Array<[string, Extract<GetExecutionOutcome, { kind: 'failure' }>['error'], string]> = [
    ['401 unauthorized', { kind: 'http', status: 401, code: 'unauthorized', message: 'x', requestId: 'r', fields: [], retryable: false }, 'session_expired'],
    ['404 not_found', { kind: 'http', status: 404, code: 'not_found', message: 'x', requestId: 'r', fields: [], retryable: false }, 'not_found'],
    ['400 invalid', { kind: 'http', status: 400, code: 'invalid_request', message: 'x', requestId: 'r', fields: [], retryable: false }, 'error'],
    ['contract error', { kind: 'contract', reason: 'bad', retryable: false }, 'error'],
  ];
  it.each(stopCases)('stops polling on %s without scheduling a retry', async (_name, error, expectedReason) => {
    const scheduler = new FakeScheduler();
    const get = createGetHarness();
    const poller = makePoller(scheduler, get.getExecution);
    poller.start(makeJob());
    await scheduler.advance(300);
    get.resolve(0, get.failure(error));
    await flush();
    expect(poller.getState()).toMatchObject({ status: 'stopped', stopReason: expectedReason });
    expect(scheduler.pendingTimers).toBe(0);
    await scheduler.advance(10_000);
    expect(get.calls).toHaveLength(1);
  });

  it('does not overlap requests and aborts/stops cleanly with no events after stop', async () => {
    const scheduler = new FakeScheduler();
    const get = createGetHarness(false);
    const poller = makePoller(scheduler, get.getExecution);
    poller.start(makeJob());
    await scheduler.advance(300);
    expect(get.calls).toHaveLength(1);
    await scheduler.advance(50_000);
    expect(get.calls).toHaveLength(1);
    expect(scheduler.pendingTimers).toBe(0);

    const events: number[] = [];
    poller.subscribe(() => events.push(1));
    poller.stop();
    expect(get.calls[0]?.signal?.aborted).toBe(true);
    expect(poller.getState()).toMatchObject({ status: 'stopped', stopReason: 'stopped' });
    const countAfterStop = events.length;
    get.resolve(0, get.success(makeJob({ status: 'completed', phase: 'cleanup' })));
    await flush();
    expect(events).toHaveLength(countAfterStop);
    expect(scheduler.pendingTimers).toBe(0);
  });

  it('stops at the five-minute window and refreshNow starts a new bounded window immediately', async () => {
    const scheduler = new FakeScheduler();
    const get = createGetHarness();
    const poller = makePoller(scheduler, get.getExecution, {
      maxWindowMs: 1_000,
      initialDelayMs: 300,
      delayFactor: 1.5,
      transientInitialDelayMs: 1_000,
    });
    const queued = makeJob();
    poller.start(queued);
    await scheduler.advance(300);
    get.resolve(0, get.success(queued));
    await flush();
    await scheduler.advance(450);
    get.resolve(1, get.success(queued));
    await flush();
    await scheduler.advance(250);
    expect(get.calls).toHaveLength(2);
    expect(poller.getState()).toMatchObject({ status: 'stopped', stopReason: 'window_expired' });

    poller.refreshNow();
    expect(get.calls).toHaveLength(3);
    get.resolve(2, get.success(queued));
    await flush();
    expect(poller.getState().status).toBe('polling');
    expect('stopReason' in poller.getState()).toBe(false);
    await scheduler.advance(300);
    expect(get.calls).toHaveLength(4);
  });

  it('does not schedule timers for a job that starts terminal', () => {
    const scheduler = new FakeScheduler();
    const get = createGetHarness();
    const poller = makePoller(scheduler, get.getExecution);
    const completed = makeJob({ status: 'completed', phase: 'cleanup' });
    poller.start(completed);
    expect(poller.getState()).toEqual({
      status: 'stopped',
      job: completed,
      stopReason: 'terminal',
      refreshFailure: false,
    });
    expect(scheduler.pendingTimers).toBe(0);
    expect(get.calls).toHaveLength(0);
  });
});
