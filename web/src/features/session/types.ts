export interface SessionFingerprint {
  csrfToken: string;
  expiresAt: string;
}

export type SessionReady = {
  ok: true;
  csrfToken: string;
  expiresAt: string;
};

export type SessionFailureKind =
  | 'coordination_unavailable'
  | 'coordination_timeout'
  | 'lock_lost'
  | 'session_request_failed'
  | 'contract_error'
  | 'session_changed'
  | 'aborted';

export type SessionFailure = {
  ok: false;
  kind: SessionFailureKind;
  retryable: boolean;
  status?: number;
};

export type SessionResult = SessionReady | SessionFailure;

export interface SessionCoordinator {
  ensure(signal?: AbortSignal): Promise<SessionResult>;
  recoverAfterCsrfFailure(expected: SessionFingerprint, signal?: AbortSignal): Promise<SessionResult>;
  invalidate(): void;
  current(): SessionReady | null;
}

export type LockFailureKind =
  | 'coordination_unavailable'
  | 'coordination_timeout'
  | 'lock_lost'
  | 'aborted'
  | 'task_failed';

export type LockOutcome<T> = { ok: true; value: T } | { ok: false; kind: LockFailureKind };

export interface BootstrapLock {
  readonly kind: 'web-locks' | 'indexeddb-lease' | 'none';
  runExclusive<T>(task: (signal: AbortSignal) => Promise<T>): Promise<LockOutcome<T>>;
}
