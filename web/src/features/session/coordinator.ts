import type { SessionResponse } from '../../shared/api/contracts';
import type { ApiFailure, ApiOutcome } from '../../shared/api/errors';
import type {
  BootstrapLock,
  LockFailureKind,
  SessionCoordinator,
  SessionFailure,
  SessionFingerprint,
  SessionReady,
  SessionResult,
} from './types';

export interface SessionCoordinatorOptions {
  lock: BootstrapLock;
  bootstrap: (signal: AbortSignal) => Promise<ApiOutcome<SessionResponse>>;
  now?: () => number;
}

function failure(kind: SessionFailure['kind'], retryable: boolean, status?: number): SessionFailure {
  return status === undefined ? { ok: false, kind, retryable } : { ok: false, kind, retryable, status };
}

function mapLockFailure(kind: LockFailureKind): SessionFailure {
  switch (kind) {
    case 'coordination_unavailable':
      return failure('coordination_unavailable', false);
    case 'coordination_timeout':
      return failure('coordination_timeout', true);
    case 'lock_lost':
      return failure('lock_lost', true);
    case 'aborted':
      return failure('aborted', false);
    case 'task_failed':
      return failure('session_request_failed', true);
  }
}

function mapApiFailure(apiFailure: ApiFailure): SessionFailure {
  switch (apiFailure.kind) {
    case 'network':
    case 'timeout':
      return failure('session_request_failed', true);
    case 'aborted':
      return failure('aborted', false);
    case 'contract':
      return failure('contract_error', false);
    case 'http':
      return failure('session_request_failed', apiFailure.retryable, apiFailure.status);
  }
}

function readyFromApi(response: SessionResponse): SessionReady {
  return { ok: true, csrfToken: response.csrf_token, expiresAt: response.expires_at };
}

function sameFingerprint(a: SessionFingerprint, b: SessionFingerprint): boolean {
  return a.csrfToken === b.csrfToken && a.expiresAt === b.expiresAt;
}

function observeWithSignal(result: Promise<SessionResult>, signal?: AbortSignal): Promise<SessionResult> {
  if (!signal) return result;
  if (signal.aborted) return Promise.resolve(failure('aborted', false));
  return new Promise((resolve) => {
    let settled = false;
    const finish = (value: SessionResult) => {
      if (settled) return;
      settled = true;
      signal.removeEventListener('abort', onAbort);
      resolve(value);
    };
    const onAbort = () => finish(failure('aborted', false));
    signal.addEventListener('abort', onAbort, { once: true });
    void result.then(finish, () => finish(failure('session_request_failed', true)));
  });
}

class Coordinator implements SessionCoordinator {
  private cached: SessionReady | null = null;
  private pending: Promise<SessionResult> | null = null;
  private epoch = 0;
  private readonly now: () => number;

  constructor(private readonly options: SessionCoordinatorOptions) {
    this.now = options.now ?? Date.now;
  }

  current(): SessionReady | null {
    if (!this.cached) return null;
    if (this.isExpired(this.cached)) {
      this.invalidate();
      return null;
    }
    return this.cached;
  }

  private isExpired(ready: SessionReady): boolean {
    const expiresAt = Date.parse(ready.expiresAt);
    return !Number.isFinite(expiresAt) || expiresAt <= this.now();
  }

  invalidate(): void {
    this.epoch += 1;
    this.cached = null;
    this.pending = null;
  }

  ensure(signal?: AbortSignal): Promise<SessionResult> {
    const cached = this.current();
    if (cached) return Promise.resolve(cached);
    if (!this.pending) {
      const pending = this.bootstrapUnderLock();
      this.pending = pending;
      void pending.finally(() => {
        if (this.pending === pending) this.pending = null;
      });
    }
    return observeWithSignal(this.pending, signal);
  }

  async recoverAfterCsrfFailure(
    expected: SessionFingerprint,
    signal?: AbortSignal,
  ): Promise<SessionResult> {
    const cached = this.current();
    if (!cached || !sameFingerprint(cached, expected)) {
      return failure('session_changed', false);
    }
    return observeWithSignal(this.recover(expected), signal);
  }

  private async bootstrapUnderLock(): Promise<SessionResult> {
    const epoch = this.epoch;
    let lockResult;
    try {
      lockResult = await this.options.lock.runExclusive((signal) => this.options.bootstrap(signal));
    } catch {
      if (epoch !== this.epoch) return failure('session_changed', false);
      return failure('session_request_failed', true);
    }
    if (epoch !== this.epoch) return failure('session_changed', false);
    if (!lockResult.ok) return mapLockFailure(lockResult.kind);

    const bootstrapped = lockResult.value;
    if (!bootstrapped.ok) return mapApiFailure(bootstrapped.error);

    const ready = readyFromApi(bootstrapped.value);
    if (this.isExpired(ready)) {
      return failure('session_changed', false);
    }
    this.cached = ready;
    return ready;
  }

  private async recover(expected: SessionFingerprint): Promise<SessionResult> {
    const epoch = this.epoch;
    let lockResult;
    try {
      lockResult = await this.options.lock.runExclusive((signal) => this.options.bootstrap(signal));
    } catch {
      if (epoch !== this.epoch) return failure('session_changed', false);
      this.invalidate();
      return failure('session_request_failed', true);
    }
    if (epoch !== this.epoch) return failure('session_changed', false);
    if (!lockResult.ok) {
      this.invalidate();
      return mapLockFailure(lockResult.kind);
    }
    const bootstrapped = lockResult.value;
    if (!bootstrapped.ok) {
      this.invalidate();
      return mapApiFailure(bootstrapped.error);
    }
    const ready = readyFromApi(bootstrapped.value);
    if (this.isExpired(ready)) {
      this.invalidate();
      return failure('session_changed', false);
    }
    if (!sameFingerprint(ready, expected)) {
      this.invalidate();
      return failure('session_changed', false);
    }
    this.cached = ready;
    return ready;
  }
}

export function createSessionCoordinator(options: SessionCoordinatorOptions): SessionCoordinator {
  return new Coordinator(options);
}
