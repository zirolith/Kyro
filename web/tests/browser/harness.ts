import { createBrowserSessionCoordinator } from '../../src/features/session/browserSession';
import type { BrowserLockOptions, LockMode } from '../../src/features/session/browserLock';
import {
  createIndexedDbLeaseLock,
  LEASE_DB_NAME,
  LEASE_DB_VERSION,
  LEASE_RECORD_KEY,
  LEASE_STORE_NAME,
  type IndexedDbLeaseLockOptions,
} from '../../src/features/session/indexedDbLeaseLock';
import type { SessionCoordinator, SessionResult, LockOutcome } from '../../src/features/session/types';
import {
  createIndexedDbDraftStore,
  DRAFT_DB_NAME,
  DRAFT_DB_VERSION,
  DRAFT_GENERATION_KEY,
  DRAFT_META_STORE_NAME,
  DRAFT_STORE_NAME,
} from '../../src/features/workspace/drafts/indexedDbDraftStore';
import type { DraftStore } from '../../src/features/workspace/drafts/types';
import type { LanguageId } from '../../src/shared/api/contracts';
import { createFetchTransport } from '../../src/shared/api/transport';
import { createExecutionClient, type ExecutionClient } from '../../src/shared/api/executionClient';
import { createSubmissionSnapshot } from '../../src/features/execution/submission';
import {
  createExecutionPoller,
  type ExecutionPoller,
  type PollerState,
} from '../../src/features/execution/poller';

interface SessionOptions {
  lockMode?: LockMode;
  acquisitionTimeoutMs?: number;
  leaseTtlMs?: number;
  renewIntervalMs?: number;
  acquireTimeoutMs?: number;
  retryMinMs?: number;
  retryMaxMs?: number;
  lockName?: string;
  leaseDbName?: string;
}

interface FinishedLease {
  done: boolean;
  outcome?: LockOutcome<string>;
}

interface HarnessApi {
  sessionCreate(options?: SessionOptions): string;
  sessionEnsure(id: string): Promise<SessionResult>;
  sessionCurrent(id: string): unknown;
  sessionInvalidate(id: string): void;
  sessionRecover(id: string): Promise<SessionResult>;
  sessionDispose(id: string): void;

  leaseRun(options: Omit<IndexedDbLeaseLockOptions, 'factory' | 'now' | 'random' | 'ownerId'>, holdMs: number): Promise<LockOutcome<string>>;
  leaseStart(options: Omit<IndexedDbLeaseLockOptions, 'factory' | 'now' | 'random' | 'ownerId'>, holdMs: number): string;
  leaseResult(id: string): FinishedLease;
  readLeaseRecord(dbName?: string, key?: string): Promise<unknown>;
  writeLeaseRecord(dbName: string | undefined, record: unknown): Promise<void>;

  draftCreate(options?: { dbName?: string; clock?: () => number; openTimeoutMs?: number; factory?: IDBFactory | null }): string;
  draftLoad(id: string, language: LanguageId): Promise<unknown>;
  draftSave(id: string, language: LanguageId, source: string, expectedGeneration: number): Promise<unknown>;
  draftClear(id: string): Promise<unknown>;
  draftDispose(id: string): void;
  putDraftRaw(dbName: string, language: string, value: unknown): Promise<void>;
  getDraftRaw(dbName: string, language: string): Promise<unknown>;
  clearDraftDatabase(dbName?: string): Promise<void>;

  executionCreate(sessionId: string): string;
  executionSubmit(clientId: string, input: { language: LanguageId; source: string; stdin?: string; key?: string }): Promise<unknown>;
  executionGet(clientId: string, jobId: string): Promise<unknown>;
  executionCancel(clientId: string, jobId: string): Promise<unknown>;

  pollerCreate(
    clientId: string,
    options?: Partial<{
      initialDelayMs: number;
      delayFactor: number;
      maxDelayMs: number;
      jitter: number;
      transientInitialDelayMs: number;
      transientFactor: number;
      transientMaxDelayMs: number;
      requestTimeoutMs: number;
      maxWindowMs: number;
    }>,
  ): string;
  pollerStart(id: string, job: unknown): void;
  pollerState(id: string): PollerState;
  pollerRefresh(id: string): void;
  pollerStop(id: string): void;
  pollerEvents(id: string): PollerState[];

  storageSnapshot(): Promise<{
    localStorage: Record<string, string>;
    sessionStorage: Record<string, string>;
    documentCookie: string;
    databases: Array<{ name: string; stores: Record<string, unknown[]> }>;
  }>;
  clearAllStorage(): Promise<void>;
}

const sessionCoordinators = new Map<string, SessionCoordinator>();
const leaseResults = new Map<string, FinishedLease>();
let leaseResultSeq = 0;
const draftStores = new Map<string, DraftStore>();
let draftSeq = 0;
const executionClients = new Map<string, { client: ExecutionClient; session: SessionCoordinator }>();
let executionSeq = 0;
const pollers = new Map<string, { poller: ExecutionPoller; events: PollerState[] }>();
let pollerSeq = 0;

function makeSession(id: string, options: SessionOptions = {}): SessionCoordinator {
  const lock: BrowserLockOptions = {
    mode: options.lockMode ?? 'auto',
    ...(options.acquisitionTimeoutMs !== undefined
      ? { webLocks: { acquisitionTimeoutMs: options.acquisitionTimeoutMs } }
      : {}),
    lease: {
      ...(options.leaseTtlMs !== undefined ? { leaseTtlMs: options.leaseTtlMs } : {}),
      ...(options.renewIntervalMs !== undefined ? { renewIntervalMs: options.renewIntervalMs } : {}),
      ...(options.acquireTimeoutMs !== undefined ? { acquireTimeoutMs: options.acquireTimeoutMs } : {}),
      ...(options.retryMinMs !== undefined ? { retryMinMs: options.retryMinMs } : {}),
      ...(options.retryMaxMs !== undefined ? { retryMaxMs: options.retryMaxMs } : {}),
      ...(options.lockName !== undefined ? { lockName: options.lockName } : {}),
      ...(options.leaseDbName !== undefined ? { dbName: options.leaseDbName } : {}),
    },
  };
  const coordinator = createBrowserSessionCoordinator({
    lock,
    fetch: { fetchImpl: globalThis.fetch.bind(globalThis) },
  });
  sessionCoordinators.set(id, coordinator);
  return coordinator;
}

function openRawDb(name: string, stores: string[]): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(name, DRAFT_DB_VERSION);
    req.onupgradeneeded = () => {
      const db = req.result;
      for (const store of stores) {
        if (!db.objectStoreNames.contains(store)) db.createObjectStore(store, { keyPath: store === DRAFT_STORE_NAME ? 'language' : store === DRAFT_META_STORE_NAME ? 'key' : 'name' });
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error('open failed'));
  });
}

function requestToPromise<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error ?? new Error('request failed'));
  });
}

function txDone(tx: IDBTransaction): Promise<void> {
  return new Promise((resolve, reject) => {
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error ?? new Error('tx failed'));
    tx.onabort = () => reject(tx.error ?? new Error('tx aborted'));
  });
}

async function readLeaseRecord(dbName = LEASE_DB_NAME, key = LEASE_RECORD_KEY): Promise<unknown> {
  const db = await new Promise<IDBDatabase>((resolve, reject) => {
    const req = indexedDB.open(dbName, LEASE_DB_VERSION);
    req.onupgradeneeded = () => {
      if (!req.result.objectStoreNames.contains(LEASE_STORE_NAME)) {
        req.result.createObjectStore(LEASE_STORE_NAME, { keyPath: 'name' });
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error('open failed'));
  });
  try {
    const tx = db.transaction(LEASE_STORE_NAME, 'readonly');
    return await requestToPromise(tx.objectStore(LEASE_STORE_NAME).get(key));
  } finally {
    db.close();
  }
}

async function writeLeaseRecord(dbName: string | undefined, record: unknown): Promise<void> {
  const resolvedDbName = dbName ?? LEASE_DB_NAME;
  const db = await new Promise<IDBDatabase>((resolve, reject) => {
    const req = indexedDB.open(resolvedDbName, LEASE_DB_VERSION);
    req.onupgradeneeded = () => {
      if (!req.result.objectStoreNames.contains(LEASE_STORE_NAME)) {
        req.result.createObjectStore(LEASE_STORE_NAME, { keyPath: 'name' });
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error('open failed'));
  });
  try {
    const tx = db.transaction(LEASE_STORE_NAME, 'readwrite');
    tx.objectStore(LEASE_STORE_NAME).put(record);
    await txDone(tx);
  } finally {
    db.close();
  }
}

async function storageSnapshot(): Promise<{
  localStorage: Record<string, string>;
  sessionStorage: Record<string, string>;
  documentCookie: string;
  databases: Array<{ name: string; stores: Record<string, unknown[]> }>;
}> {
  const local: Record<string, string> = {};
  for (let i = 0; i < localStorage.length; i += 1) {
    const key = localStorage.key(i);
    if (key !== null) local[key] = localStorage.getItem(key) ?? '';
  }
  const session: Record<string, string> = {};
  for (let i = 0; i < sessionStorage.length; i += 1) {
    const key = sessionStorage.key(i);
    if (key !== null) session[key] = sessionStorage.getItem(key) ?? '';
  }
  const names = new Set<string>([DRAFT_DB_NAME, LEASE_DB_NAME]);
  if (typeof indexedDB.databases === 'function') {
    for (const info of await indexedDB.databases()) {
      if (info.name) names.add(info.name);
    }
  }
  const databases: Array<{ name: string; stores: Record<string, unknown[]> }> = [];
  for (const name of names) {
    const db = await new Promise<IDBDatabase | null>((resolve) => {
      const req = indexedDB.open(name);
      req.onsuccess = () => resolve(req.result);
      req.onerror = () => resolve(null);
      req.onblocked = () => resolve(null);
    });
    if (!db) continue;
    const stores: Record<string, unknown[]> = {};
    for (const storeName of Array.from(db.objectStoreNames)) {
      const tx = db.transaction(storeName, 'readonly');
      const values = await requestToPromise(tx.objectStore(storeName).getAll());
      stores[storeName] = values as unknown[];
    }
    db.close();
    databases.push({ name, stores });
  }
  return { localStorage: local, sessionStorage: session, documentCookie: document.cookie, databases };
}

async function clearAllStorage(): Promise<void> {
  localStorage.clear();
  sessionStorage.clear();
  const names = new Set<string>([DRAFT_DB_NAME, LEASE_DB_NAME]);
  if (typeof indexedDB.databases === 'function') {
    for (const info of await indexedDB.databases()) {
      if (info.name) names.add(info.name);
    }
  }
  await Promise.all(
    Array.from(names, (name) => new Promise<void>((resolve) => {
      const req = indexedDB.deleteDatabase(name);
      req.onsuccess = () => resolve();
      req.onerror = () => resolve();
      req.onblocked = () => resolve();
    })),
  );
}

const harness: HarnessApi = {
  sessionCreate(options = {}) {
    const id = `session-${sessionCoordinators.size + 1}-${Math.random().toString(36).slice(2)}`;
    makeSession(id, options);
    return id;
  },
  async sessionEnsure(id) {
    const coordinator = sessionCoordinators.get(id);
    if (!coordinator) throw new Error('unknown session');
    return await coordinator.ensure();
  },
  sessionCurrent(id) {
    return sessionCoordinators.get(id)?.current() ?? null;
  },
  sessionInvalidate(id) {
    sessionCoordinators.get(id)?.invalidate();
  },
  async sessionRecover(id) {
    const coordinator = sessionCoordinators.get(id);
    const current = coordinator?.current();
    if (!coordinator || !current) return { ok: false, kind: 'session_changed', retryable: false };
    return await coordinator.recoverAfterCsrfFailure({
      csrfToken: current.csrfToken,
      expiresAt: current.expiresAt,
    });
  },
  sessionDispose(id) {
    sessionCoordinators.delete(id);
  },

  async leaseRun(options, holdMs) {
    const lock = createIndexedDbLeaseLock(options);
    return await lock.runExclusive(async (signal) => {
      await new Promise<void>((resolve) => {
        const timer = setTimeout(resolve, holdMs);
        signal.addEventListener(
          'abort',
          () => {
            clearTimeout(timer);
            resolve();
          },
          { once: true },
        );
      });
      return 'task-completed';
    });
  },
  leaseStart(options, holdMs) {
    const id = `lease-${++leaseResultSeq}`;
    leaseResults.set(id, { done: false });
    void harness.leaseRun(options, holdMs).then((outcome) => {
      leaseResults.set(id, { done: true, outcome });
      return outcome;
    });
    return id;
  },
  leaseResult(id) {
    return leaseResults.get(id) ?? { done: false };
  },
  readLeaseRecord,
  writeLeaseRecord,

  draftCreate(options = {}) {
    const id = `draft-${++draftSeq}`;
    const store = createIndexedDbDraftStore({
      ...(options.dbName !== undefined ? { dbName: options.dbName } : {}),
      ...(options.clock !== undefined ? { clock: options.clock } : {}),
      ...(options.openTimeoutMs !== undefined ? { openTimeoutMs: options.openTimeoutMs } : {}),
      ...(options.factory !== undefined ? { factory: options.factory } : {}),
    });
    draftStores.set(id, store);
    return id;
  },
  async draftLoad(id, language) {
    const store = draftStores.get(id);
    if (!store) throw new Error('unknown draft store');
    return await store.load(language);
  },
  async draftSave(id, language, source, expectedGeneration) {
    const store = draftStores.get(id);
    if (!store) throw new Error('unknown draft store');
    return await store.save(language, source, expectedGeneration);
  },
  async draftClear(id) {
    const store = draftStores.get(id);
    if (!store) throw new Error('unknown draft store');
    return await store.clearAll();
  },
  draftDispose(id) {
    draftStores.delete(id);
  },
  async putDraftRaw(dbName, language, value) {
    const db = await openRawDb(dbName, [DRAFT_STORE_NAME, DRAFT_META_STORE_NAME]);
    try {
      const tx = db.transaction(DRAFT_STORE_NAME, 'readwrite');
      tx.objectStore(DRAFT_STORE_NAME).put({ ...(typeof value === 'object' && value !== null ? value : { value }), language });
      await txDone(tx);
    } finally {
      db.close();
    }
  },
  async getDraftRaw(dbName, language) {
    const db = await openRawDb(dbName, [DRAFT_STORE_NAME, DRAFT_META_STORE_NAME]);
    try {
      const tx = db.transaction(DRAFT_STORE_NAME, 'readonly');
      return await requestToPromise(tx.objectStore(DRAFT_STORE_NAME).get(language));
    } finally {
      db.close();
    }
  },
  async clearDraftDatabase(dbName = DRAFT_DB_NAME) {
    await new Promise<void>((resolve) => {
      const req = indexedDB.deleteDatabase(dbName);
      req.onsuccess = () => resolve();
      req.onerror = () => resolve();
      req.onblocked = () => resolve();
    });
  },

  executionCreate(sessionId) {
    const session = sessionCoordinators.get(sessionId);
    if (!session) throw new Error('unknown session');
    const id = `execution-${++executionSeq}`;
    const client = createExecutionClient(createFetchTransport(), session);
    executionClients.set(id, { client, session });
    return id;
  },
  async executionSubmit(clientId, input) {
    const entry = executionClients.get(clientId);
    if (!entry) throw new Error('unknown execution client');
    const snapshot = createSubmissionSnapshot(
      { language: input.language, source: input.source, ...(input.stdin !== undefined ? { stdin: input.stdin } : {}) },
      input.key !== undefined ? { keyGenerator: () => input.key as string } : {},
    );
    return await entry.client.submit(snapshot);
  },
  async executionGet(clientId, jobId) {
    const entry = executionClients.get(clientId);
    if (!entry) throw new Error('unknown execution client');
    return await entry.client.getExecution(jobId);
  },
  async executionCancel(clientId, jobId) {
    const entry = executionClients.get(clientId);
    if (!entry) throw new Error('unknown execution client');
    return await entry.client.cancelExecution(jobId);
  },

  pollerCreate(clientId, options = {}) {
    const entry = executionClients.get(clientId);
    if (!entry) throw new Error('unknown execution client');
    const id = `poller-${++pollerSeq}`;
    const events: PollerState[] = [];
    const poller = createExecutionPoller({
      getExecution: (jobId, opts) => entry.client.getExecution(jobId, opts),
      ...options,
    });
    poller.subscribe((state) => events.push(state));
    pollers.set(id, { poller, events });
    return id;
  },
  pollerStart(id, job) {
    const entry = pollers.get(id);
    if (!entry) throw new Error('unknown poller');
    entry.poller.start(job as Parameters<ExecutionPoller['start']>[0]);
  },
  pollerState(id) {
    const entry = pollers.get(id);
    if (!entry) throw new Error('unknown poller');
    return entry.poller.getState();
  },
  pollerRefresh(id) {
    pollers.get(id)?.poller.refreshNow();
  },
  pollerStop(id) {
    pollers.get(id)?.poller.stop();
  },
  pollerEvents(id) {
    return pollers.get(id)?.events ?? [];
  },

  storageSnapshot,
  clearAllStorage,
};

declare global {
  interface Window {
    __kyroTest: HarnessApi;
  }
}

window.__kyroTest = harness;

export { DRAFT_GENERATION_KEY };
