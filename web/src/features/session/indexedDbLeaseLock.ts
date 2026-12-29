import type { BootstrapLock, LockOutcome } from './types';

export const LEASE_DB_NAME = 'kyro-session-coordination';
export const LEASE_DB_VERSION = 1;
export const LEASE_STORE_NAME = 'leases';
export const LEASE_RECORD_KEY = 'kyro-session-bootstrap-v1';

export interface IndexedDbLeaseLockOptions {
  lockName?: string;
  dbName?: string;
  factory?: IDBFactory;
  leaseTtlMs?: number;
  renewIntervalMs?: number;
  acquireTimeoutMs?: number;
  retryMinMs?: number;
  retryMaxMs?: number;
  openTimeoutMs?: number;
  now?: () => number;
  random?: () => number;
  ownerId?: () => string;
}

interface LeaseRecord {
  name: string;
  ownerId: string;
  expiresAt: number;
}

function defaultOwnerId(): string {
  const cryptoApi = globalThis.crypto;
  if (typeof cryptoApi?.randomUUID === 'function') return cryptoApi.randomUUID();
  if (typeof cryptoApi?.getRandomValues === 'function') {
    const bytes = new Uint8Array(16);
    cryptoApi.getRandomValues(bytes);
    return Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('');
  }
  throw new Error('secure_random_unavailable');
}

function isLeaseRecord(value: unknown): value is LeaseRecord {
  return (
    typeof value === 'object' &&
    value !== null &&
    'name' in value &&
    'ownerId' in value &&
    'expiresAt' in value &&
    typeof value.name === 'string' &&
    typeof value.ownerId === 'string' &&
    typeof value.expiresAt === 'number' &&
    Number.isFinite(value.expiresAt)
  );
}

function openLeaseDb(factory: IDBFactory, dbName: string, timeoutMs: number): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    let settled = false;
    const finish = (fn: () => void) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      fn();
    };
    const req = factory.open(dbName, LEASE_DB_VERSION);
    const timer = setTimeout(() => {
      finish(() => reject(new Error('open_timeout')));
    }, timeoutMs);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(LEASE_STORE_NAME)) {
        db.createObjectStore(LEASE_STORE_NAME, { keyPath: 'name' });
      }
    };
    req.onblocked = () => finish(() => reject(new Error('open_blocked')));
    req.onerror = () => finish(() => reject(req.error ?? new Error('open_failed')));
    req.onsuccess = () => {
      const db = req.result;
      if (settled) {
        db.close();
        return;
      }
      finish(() => resolve(db));
    };
  });
}

function transactionDone(tx: IDBTransaction): Promise<void> {
  return new Promise((resolve, reject) => {
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error ?? new Error('transaction_failed'));
    tx.onabort = () => reject(tx.error ?? new Error('transaction_aborted'));
  });
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

class IndexedDbLeaseLock implements BootstrapLock {
  readonly kind = 'indexeddb-lease' as const;
  private readonly lockName: string;
  private readonly dbName: string;
  private readonly factory: IDBFactory | undefined;
  private readonly leaseTtlMs: number;
  private readonly renewIntervalMs: number;
  private readonly acquireTimeoutMs: number;
  private readonly retryMinMs: number;
  private readonly retryMaxMs: number;
  private readonly openTimeoutMs: number;
  private readonly now: () => number;
  private readonly random: () => number;
  private readonly ownerId: () => string;

  constructor(options: IndexedDbLeaseLockOptions) {
    this.lockName = options.lockName ?? LEASE_RECORD_KEY;
    this.dbName = options.dbName ?? LEASE_DB_NAME;
    this.factory = options.factory ?? globalThis.indexedDB;
    this.leaseTtlMs = options.leaseTtlMs ?? 8_000;
    this.renewIntervalMs = options.renewIntervalMs ?? 2_000;
    this.acquireTimeoutMs = options.acquireTimeoutMs ?? 10_000;
    this.retryMinMs = options.retryMinMs ?? 150;
    this.retryMaxMs = options.retryMaxMs ?? 500;
    this.openTimeoutMs = options.openTimeoutMs ?? 2_000;
    this.now = options.now ?? Date.now;
    this.random = options.random ?? Math.random;
    this.ownerId = options.ownerId ?? defaultOwnerId;
  }

  async runExclusive<T>(task: (signal: AbortSignal) => Promise<T>): Promise<LockOutcome<T>> {
    if (!this.factory) return { ok: false, kind: 'coordination_unavailable' };
    let ownerId: string;
    try {
      ownerId = this.ownerId();
    } catch {
      return { ok: false, kind: 'coordination_unavailable' };
    }
    if (!ownerId) return { ok: false, kind: 'coordination_unavailable' };

    let db: IDBDatabase;
    try {
      db = await openLeaseDb(this.factory, this.dbName, this.openTimeoutMs);
    } catch {
      return { ok: false, kind: 'coordination_unavailable' };
    }
    db.onversionchange = () => db.close();

    try {
      const acquired = await this.acquire(db, ownerId);
      if (acquired === 'timeout') return { ok: false, kind: 'coordination_timeout' };
      if (acquired === 'unavailable') return { ok: false, kind: 'coordination_unavailable' };

      const taskController = new AbortController();
      let leaseLost = false;
      let renewal: Promise<void> | null = null;
      const renewTimer = setInterval(() => {
        if (renewal) return;
        renewal = this.renew(db, ownerId)
          .then((kept) => {
            if (!kept) {
              leaseLost = true;
              taskController.abort();
            }
          })
          .catch(() => {
            leaseLost = true;
            taskController.abort();
          })
          .finally(() => {
            renewal = null;
          });
      }, this.renewIntervalMs);

      let taskResult: { ok: true; value: T } | { ok: false };
      try {
        taskResult = { ok: true, value: await task(taskController.signal) };
      } catch {
        taskResult = { ok: false };
      }

      clearInterval(renewTimer);
      if (renewal) await renewal;

      if (!leaseLost) {
        let stillOwned = false;
        try {
          stillOwned = await this.finalizeOwnership(db, ownerId);
        } catch {
          stillOwned = false;
        }
        if (!stillOwned) {
          leaseLost = true;
          taskController.abort();
        }
      }

      if (leaseLost) return { ok: false, kind: 'lock_lost' };
      if (!taskResult.ok) return { ok: false, kind: 'task_failed' };
      return { ok: true, value: taskResult.value };
    } finally {
      db.close();
    }
  }

  private async acquire(db: IDBDatabase, ownerId: string): Promise<'acquired' | 'timeout' | 'unavailable'> {
    const deadline = this.now() + this.acquireTimeoutMs;
    for (;;) {
      let acquired: boolean;
      try {
        acquired = await this.tryAcquire(db, ownerId);
      } catch {
        return 'unavailable';
      }
      if (acquired) return 'acquired';
      const remaining = deadline - this.now();
      if (remaining <= 0) return 'timeout';
      const jitter = this.retryMinMs + this.random() * (this.retryMaxMs - this.retryMinMs);
      await sleep(Math.max(1, Math.min(jitter, remaining)));
    }
  }

  private async tryAcquire(db: IDBDatabase, ownerId: string): Promise<boolean> {
    const tx = db.transaction(LEASE_STORE_NAME, 'readwrite');
    const store = tx.objectStore(LEASE_STORE_NAME);
    const getRequest = store.get(this.lockName);
    let acquired = false;
    getRequest.onsuccess = () => {
      const existing = getRequest.result as unknown;
      const now = this.now();
      if (!isLeaseRecord(existing) || existing.expiresAt <= now) {
        const record: LeaseRecord = { name: this.lockName, ownerId, expiresAt: now + this.leaseTtlMs };
        store.put(record);
        acquired = true;
      }
    };
    await transactionDone(tx);
    return acquired;
  }

  private async renew(db: IDBDatabase, ownerId: string): Promise<boolean> {
    const tx = db.transaction(LEASE_STORE_NAME, 'readwrite');
    const store = tx.objectStore(LEASE_STORE_NAME);
    const getRequest = store.get(this.lockName);
    let kept = false;
    getRequest.onsuccess = () => {
      const existing = getRequest.result as unknown;
      const now = this.now();
      if (isLeaseRecord(existing) && existing.ownerId === ownerId && existing.expiresAt > now) {
        store.put({ name: this.lockName, ownerId, expiresAt: now + this.leaseTtlMs });
        kept = true;
      }
    };
    await transactionDone(tx);
    return kept;
  }

  private async finalizeOwnership(db: IDBDatabase, ownerId: string): Promise<boolean> {
    const tx = db.transaction(LEASE_STORE_NAME, 'readwrite');
    const store = tx.objectStore(LEASE_STORE_NAME);
    const getRequest = store.get(this.lockName);
    let owned = false;
    getRequest.onsuccess = () => {
      const existing = getRequest.result as unknown;
      const now = this.now();
      if (isLeaseRecord(existing) && existing.ownerId === ownerId && existing.expiresAt > now) {
        store.delete(this.lockName);
        owned = true;
      }
    };
    await transactionDone(tx);
    return owned;
  }
}

export function createIndexedDbLeaseLock(options: IndexedDbLeaseLockOptions = {}): BootstrapLock {
  return new IndexedDbLeaseLock(options);
}
