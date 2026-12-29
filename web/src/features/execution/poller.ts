import { isTerminalStatus, type JobMetadata } from '../../shared/api/contracts';
import type { GetExecutionOutcome } from '../../shared/api/executionClient';

export interface PollerScheduler {
  now(): number;
  setTimeout(callback: () => void, delayMs: number): unknown;
  clearTimeout(handle: unknown): void;
  random(): number;
}

export type PollStopReason =
  | 'terminal'
  | 'window_expired'
  | 'session_expired'
  | 'not_found'
  | 'error'
  | 'stopped';

export interface PollerState {
  status: 'idle' | 'polling' | 'stopped';
  job: JobMetadata | null;
  stopReason?: PollStopReason;
  refreshFailure: boolean;
}

export interface ExecutionPollerOptions {
  getExecution: (jobId: string, options?: { signal?: AbortSignal }) => Promise<GetExecutionOutcome>;
  scheduler?: PollerScheduler;
  initialDelayMs?: number;
  delayFactor?: number;
  maxDelayMs?: number;
  jitter?: number;
  transientInitialDelayMs?: number;
  transientFactor?: number;
  transientMaxDelayMs?: number;
  requestTimeoutMs?: number;
  maxWindowMs?: number;
}

export interface ExecutionPoller {
  start(job: JobMetadata): void;
  refreshNow(): void;
  stop(): void;
  getState(): PollerState;
  subscribe(listener: (state: PollerState) => void): () => void;
}

const DEFAULT_SCHEDULER: PollerScheduler = {
  now: () => Date.now(),
  setTimeout: (callback, delayMs) => globalThis.setTimeout(callback, delayMs),
  clearTimeout: (handle) => globalThis.clearTimeout(handle as ReturnType<typeof setTimeout>),
  random: () => Math.random(),
};

function copyState(state: PollerState): PollerState {
  return {
    status: state.status,
    job: state.job,
    ...(state.stopReason ? { stopReason: state.stopReason } : {}),
    refreshFailure: state.refreshFailure,
  };
}

class Poller implements ExecutionPoller {
  private readonly getExecution: ExecutionPollerOptions['getExecution'];
  private readonly scheduler: PollerScheduler;
  private readonly initialDelayMs: number;
  private readonly delayFactor: number;
  private readonly maxDelayMs: number;
  private readonly jitter: number;
  private readonly transientInitialDelayMs: number;
  private readonly transientFactor: number;
  private readonly transientMaxDelayMs: number;
  private readonly requestTimeoutMs: number;
  private readonly maxWindowMs: number;

  private readonly listeners = new Set<(state: PollerState) => void>();
  private state: PollerState = { status: 'idle', job: null, refreshFailure: false };
  private timerHandle: unknown = null;
  private timerToken = 0;
  private operationToken = 0;
  private inFlight: { controller: AbortController; timeoutHandle: unknown; token: number } | null = null;
  private windowStartedAt = 0;
  private baseDelayMs: number;
  private scheduledBaseDelayMs: number;
  private resetAfterCurrent = false;
  private transientFailures = 0;

  constructor(options: ExecutionPollerOptions) {
    this.getExecution = options.getExecution;
    this.scheduler = options.scheduler ?? DEFAULT_SCHEDULER;
    this.initialDelayMs = options.initialDelayMs ?? 300;
    this.delayFactor = options.delayFactor ?? 1.5;
    this.maxDelayMs = options.maxDelayMs ?? 5_000;
    this.jitter = options.jitter ?? 0.2;
    this.transientInitialDelayMs = options.transientInitialDelayMs ?? 1_000;
    this.transientFactor = options.transientFactor ?? 2;
    this.transientMaxDelayMs = options.transientMaxDelayMs ?? 10_000;
    this.requestTimeoutMs = options.requestTimeoutMs ?? 5_000;
    this.maxWindowMs = options.maxWindowMs ?? 300_000;
    this.baseDelayMs = this.initialDelayMs;
    this.scheduledBaseDelayMs = this.initialDelayMs;
  }

  start(job: JobMetadata): void {
    this.cancelPending();
    this.windowStartedAt = this.scheduler.now();
    this.baseDelayMs = this.initialDelayMs;
    this.scheduledBaseDelayMs = this.initialDelayMs;
    this.resetAfterCurrent = false;
    this.transientFailures = 0;
    this.state = { status: 'polling', job, refreshFailure: false };

    if (isTerminalStatus(job.status)) {
      this.state = { status: 'stopped', job, stopReason: 'terminal', refreshFailure: false };
      this.emit();
      return;
    }
    this.emit();
    this.schedulePoll(this.baseDelayMs);
  }

  refreshNow(): void {
    const job = this.state.job;
    if (!job || isTerminalStatus(job.status)) return;
    this.cancelPending();
    this.windowStartedAt = this.scheduler.now();
    this.baseDelayMs = this.initialDelayMs;
    this.scheduledBaseDelayMs = this.initialDelayMs;
    this.resetAfterCurrent = true;
    this.transientFailures = 0;
    this.state = { status: 'polling', job, refreshFailure: false };
    this.emit();
    void this.poll();
  }

  stop(): void {
    if (this.state.status === 'stopped' && this.state.stopReason === 'stopped') return;
    this.cancelPending();
    this.state = {
      status: 'stopped',
      job: this.state.job,
      stopReason: 'stopped',
      refreshFailure: false,
    };
    this.emit();
  }

  getState(): PollerState {
    return copyState(this.state);
  }

  subscribe(listener: (state: PollerState) => void): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  private emit(): void {
    const snapshot = this.getState();
    for (const listener of this.listeners) {
      try {
        listener(snapshot);
      } catch {
        // Listener failures must not interrupt polling.
      }
    }
  }

  private cancelPending(): void {
    this.timerToken += 1;
    if (this.timerHandle !== null) {
      this.scheduler.clearTimeout(this.timerHandle);
      this.timerHandle = null;
    }
    this.operationToken += 1;
    if (this.inFlight) {
      this.scheduler.clearTimeout(this.inFlight.timeoutHandle);
      this.inFlight.controller.abort();
      this.inFlight = null;
    }
  }

  private windowExpired(): boolean {
    return this.scheduler.now() >= this.windowStartedAt + this.maxWindowMs;
  }

  private schedulePoll(baseDelayMs: number): void {
    if (this.state.status !== 'polling') return;
    if (this.windowExpired()) {
      this.stopWithReason('window_expired');
      return;
    }
    this.scheduledBaseDelayMs = baseDelayMs;
    const jitterRange = baseDelayMs * this.jitter;
    const jittered = baseDelayMs + (this.scheduler.random() * 2 - 1) * jitterRange;
    const remaining = this.windowStartedAt + this.maxWindowMs - this.scheduler.now();
    const delay = Math.max(0, Math.min(jittered, remaining));
    const token = ++this.timerToken;
    this.timerHandle = this.scheduler.setTimeout(() => {
      if (token !== this.timerToken) return;
      this.timerHandle = null;
      void this.poll();
    }, delay);
  }

  private stopWithReason(reason: PollStopReason, job = this.state.job): void {
    this.cancelPending();
    this.state = { status: 'stopped', job, stopReason: reason, refreshFailure: false };
    this.emit();
  }

  private async poll(): Promise<void> {
    if (this.state.status !== 'polling' || this.inFlight) return;
    const current = this.state.job;
    if (!current) return;
    if (isTerminalStatus(current.status)) {
      this.stopWithReason('terminal');
      return;
    }
    if (this.windowExpired()) {
      this.stopWithReason('window_expired');
      return;
    }

    const controller = new AbortController();
    const token = ++this.operationToken;
    let timedOut = false;
    const timeoutHandle = this.scheduler.setTimeout(() => {
      timedOut = true;
      controller.abort();
    }, this.requestTimeoutMs);
    this.inFlight = { controller, timeoutHandle, token };

    let result: GetExecutionOutcome;
    try {
      result = await this.getExecution(current.id, { signal: controller.signal });
    } catch {
      result = { kind: 'failure', error: { kind: 'contract', reason: 'get_threw', retryable: false } };
    }

    if (token !== this.operationToken || this.state.status !== 'polling') return;
    this.scheduler.clearTimeout(this.inFlight.timeoutHandle);
    this.inFlight = null;

    if (result.kind === 'success') {
      if (result.job.id !== current.id) {
        this.stopWithReason('error');
        return;
      }
      const statusChanged = result.job.status !== current.status;
      const wasRefreshing = this.state.refreshFailure;
      const job = result.job;
      this.transientFailures = 0;
      this.state = { status: 'polling', job, refreshFailure: false };
      if (isTerminalStatus(job.status)) {
        this.stopWithReason('terminal', job);
        return;
      }
      if (this.windowExpired()) {
        this.stopWithReason('window_expired', job);
        return;
      }
      const nextBase = this.resetAfterCurrent || statusChanged || wasRefreshing
        ? this.initialDelayMs
        : Math.min(this.scheduledBaseDelayMs * this.delayFactor, this.maxDelayMs);
      this.resetAfterCurrent = false;
      this.baseDelayMs = nextBase;
      this.emit();
      this.schedulePoll(nextBase);
      return;
    }

    const error = result.error;
    if (error.kind === 'http' && error.status === 401) {
      this.stopWithReason('session_expired');
      return;
    }
    if (error.kind === 'http' && error.status === 404) {
      this.stopWithReason('not_found');
      return;
    }
    const transient =
      error.kind === 'network' ||
      error.kind === 'timeout' ||
      (error.kind === 'aborted' && timedOut) ||
      (error.kind === 'http' && (error.status === 429 || error.status >= 500));
    if (!transient) {
      this.stopWithReason('error');
      return;
    }
    if (this.windowExpired()) {
      this.stopWithReason('window_expired');
      return;
    }
    this.transientFailures += 1;
    const transientBase = Math.min(
      this.transientInitialDelayMs * this.transientFactor ** (this.transientFailures - 1),
      this.transientMaxDelayMs,
    );
    this.state = { ...this.state, status: 'polling', refreshFailure: true };
    this.emit();
    this.scheduleTransientPoll(transientBase);
  }

  private scheduleTransientPoll(baseDelayMs: number): void {
    if (this.state.status !== 'polling') return;
    if (this.windowExpired()) {
      this.stopWithReason('window_expired');
      return;
    }
    const jitterRange = baseDelayMs * this.jitter;
    const jittered = baseDelayMs + (this.scheduler.random() * 2 - 1) * jitterRange;
    const remaining = this.windowStartedAt + this.maxWindowMs - this.scheduler.now();
    const delay = Math.max(0, Math.min(jittered, remaining));
    const token = ++this.timerToken;
    this.timerHandle = this.scheduler.setTimeout(() => {
      if (token !== this.timerToken) return;
      this.timerHandle = null;
      void this.poll();
    }, delay);
  }
}

export function createExecutionPoller(options: ExecutionPollerOptions): ExecutionPoller {
  return new Poller(options);
}
