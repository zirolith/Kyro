import { createIndexedDbLeaseLock, type IndexedDbLeaseLockOptions } from './indexedDbLeaseLock';
import type { BootstrapLock, LockOutcome } from './types';
import { createWebLocksLock, hasWebLocks, type WebLocksLockOptions } from './webLocksLock';

export type LockMode = 'auto' | 'web-locks' | 'indexeddb-lease' | 'none';

export interface BrowserLockOptions {
  mode?: LockMode;
  webLocks?: WebLocksLockOptions;
  lease?: IndexedDbLeaseLockOptions;
}

class FailClosedLock implements BootstrapLock {
  readonly kind = 'none' as const;
  async runExclusive<T>(): Promise<LockOutcome<T>> {
    return { ok: false, kind: 'coordination_unavailable' };
  }
}

export function hasIndexedDb(): boolean {
  return typeof indexedDB !== 'undefined' && typeof indexedDB.open === 'function';
}

export function createBootstrapLock(options: BrowserLockOptions = {}): BootstrapLock {
  const mode = options.mode ?? 'auto';
  if (mode === 'none') return new FailClosedLock();
  if (mode === 'web-locks') return createWebLocksLock(options.webLocks);
  if (mode === 'indexeddb-lease') return createIndexedDbLeaseLock(options.lease);
  if (hasWebLocks()) return createWebLocksLock(options.webLocks);
  if (hasIndexedDb()) return createIndexedDbLeaseLock(options.lease);
  return new FailClosedLock();
}
