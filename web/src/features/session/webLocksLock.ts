import type { BootstrapLock, LockOutcome } from './types';

export const SESSION_BOOTSTRAP_LOCK_NAME = 'kyro-session-bootstrap-v1';

export interface WebLocksLockOptions {
  lockName?: string;
  acquisitionTimeoutMs?: number;
}

export function hasWebLocks(): boolean {
  return (
    typeof navigator !== 'undefined' &&
    typeof navigator.locks === 'object' &&
    navigator.locks !== null &&
    typeof navigator.locks.request === 'function'
  );
}

class WebLocksLock implements BootstrapLock {
  readonly kind = 'web-locks' as const;
  private readonly lockName: string;
  private readonly acquisitionTimeoutMs: number;

  constructor(options: WebLocksLockOptions = {}) {
    this.lockName = options.lockName ?? SESSION_BOOTSTRAP_LOCK_NAME;
    this.acquisitionTimeoutMs = options.acquisitionTimeoutMs ?? 10_000;
  }

  async runExclusive<T>(task: (signal: AbortSignal) => Promise<T>): Promise<LockOutcome<T>> {
    if (!hasWebLocks()) {
      return { ok: false, kind: 'coordination_unavailable' };
    }

    const acquisition = new AbortController();
    let acquired = false;
    const timer = setTimeout(() => acquisition.abort(), this.acquisitionTimeoutMs);
    try {
      const value = await navigator.locks.request(
        this.lockName,
        { mode: 'exclusive', signal: acquisition.signal },
        async () => {
          acquired = true;
          clearTimeout(timer);
          const taskController = new AbortController();
          return await task(taskController.signal);
        },
      );
      return { ok: true, value };
    } catch {
      if (!acquired) {
        return {
          ok: false,
          kind: acquisition.signal.aborted ? 'coordination_timeout' : 'coordination_unavailable',
        };
      }
      return { ok: false, kind: 'task_failed' };
    } finally {
      clearTimeout(timer);
    }
  }
}

export function createWebLocksLock(options: WebLocksLockOptions = {}): BootstrapLock {
  return new WebLocksLock(options);
}
