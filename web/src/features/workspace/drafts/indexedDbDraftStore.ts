import type { LanguageId } from '../../../shared/api/contracts';
import {
  DRAFT_RECORD_SCHEMA_VERSION,
  parseStoredDraft,
  type DraftRecordV1,
} from './records';
import type {
  DraftClearOutcome,
  DraftLoadOutcome,
  DraftSaveOutcome,
  DraftStore,
} from './types';

export const DRAFT_DB_NAME = 'kyro-drafts';
export const DRAFT_DB_VERSION = 1;
export const DRAFT_STORE_NAME = 'drafts';
export const DRAFT_META_STORE_NAME = 'meta';
export const DRAFT_GENERATION_KEY = 'generation';

export interface IndexedDbDraftStoreOptions {
  factory?: IDBFactory | null;
  dbName?: string;
  clock?: () => number;
  openTimeoutMs?: number;
}

interface GenerationRecord {
  key: string;
  value: number;
}

function isGenerationRecord(value: unknown): value is GenerationRecord {
  return (
    typeof value === 'object' &&
    value !== null &&
    'key' in value &&
    'value' in value &&
    value.key === DRAFT_GENERATION_KEY &&
    typeof value.value === 'number' &&
    Number.isInteger(value.value) &&
    value.value >= 0
  );
}

function isQuotaError(error: unknown): boolean {
  return (
    error instanceof DOMException
      ? error.name === 'QuotaExceededError'
      : typeof error === 'object' &&
        error !== null &&
        'name' in error &&
        error.name === 'QuotaExceededError'
  );
}

function openDraftDb(factory: IDBFactory, dbName: string, timeoutMs: number): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    let settled = false;
    const finish = (fn: () => void) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      fn();
    };
    let request: IDBOpenDBRequest;
    try {
      request = factory.open(dbName, DRAFT_DB_VERSION);
    } catch (error) {
      reject(error);
      return;
    }
    const timer = setTimeout(() => finish(() => reject(new Error('open_timeout'))), timeoutMs);
    request.onupgradeneeded = () => {
      const db = request.result;
      if (!db.objectStoreNames.contains(DRAFT_STORE_NAME)) {
        db.createObjectStore(DRAFT_STORE_NAME, { keyPath: 'language' });
      }
      if (!db.objectStoreNames.contains(DRAFT_META_STORE_NAME)) {
        db.createObjectStore(DRAFT_META_STORE_NAME, { keyPath: 'key' });
      }
    };
    request.onblocked = () => finish(() => reject(new Error('open_blocked')));
    request.onerror = () => finish(() => reject(request.error ?? new Error('open_failed')));
    request.onsuccess = () => {
      const db = request.result;
      if (settled) {
        db.close();
        return;
      }
      finish(() => resolve(db));
    };
  });
}

function waitForTransaction(tx: IDBTransaction): Promise<void> {
  return new Promise((resolve, reject) => {
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error ?? new Error('transaction_failed'));
    tx.onabort = () => reject(tx.error ?? new Error('transaction_aborted'));
  });
}

class IndexedDbDraftStore implements DraftStore {
  private readonly factory: IDBFactory | undefined;
  private readonly dbName: string;
  private readonly clock: () => number;
  private readonly openTimeoutMs: number;

  constructor(options: IndexedDbDraftStoreOptions) {
    this.factory = options.factory === undefined ? globalThis.indexedDB : (options.factory ?? undefined);
    this.dbName = options.dbName ?? DRAFT_DB_NAME;
    this.clock = options.clock ?? Date.now;
    this.openTimeoutMs = options.openTimeoutMs ?? 2_000;
  }

  async load(language: LanguageId): Promise<DraftLoadOutcome> {
    if (!this.factory) return { status: 'unavailable' };
    let db: IDBDatabase | undefined;
    try {
      db = await openDraftDb(this.factory, this.dbName, this.openTimeoutMs);
      const tx = db.transaction([DRAFT_STORE_NAME, DRAFT_META_STORE_NAME], 'readwrite');
      const drafts = tx.objectStore(DRAFT_STORE_NAME);
      const meta = tx.objectStore(DRAFT_META_STORE_NAME);
      const draftRequest = drafts.get(language);
      const generationRequest = meta.get(DRAFT_GENERATION_KEY);

      let parsedDraft: ReturnType<typeof parseStoredDraft> | 'missing' | undefined;
      let generation: number | null = null;

      draftRequest.onsuccess = () => {
        const value = draftRequest.result as unknown;
        if (value === undefined) {
          parsedDraft = 'missing';
          return;
        }
        const parsed = parseStoredDraft(value, language);
        parsedDraft = parsed;
        if (parsed.kind === 'legacy') drafts.put(parsed.migrated);
      };
      generationRequest.onsuccess = () => {
        const raw = generationRequest.result as unknown;
        if (raw === undefined) {
          generation = 0;
        } else if (isGenerationRecord(raw)) {
          generation = raw.value;
        }
      };

      await waitForTransaction(tx);
      if (generation === null || parsedDraft === undefined) return { status: 'unavailable' };
      if (parsedDraft === 'missing') return { status: 'not_found', generation };
      switch (parsedDraft.kind) {
        case 'current':
          return {
            status: 'found',
            source: parsedDraft.record.source,
            updatedAt: parsedDraft.record.updatedAt,
            generation,
          };
        case 'legacy':
          return {
            status: 'found',
            source: parsedDraft.migrated.source,
            updatedAt: parsedDraft.migrated.updatedAt,
            generation,
            migrated: true,
          };
        case 'newer':
          return {
            status: 'newer_schema',
            generation,
            recordVersion: parsedDraft.recordVersion,
          };
        case 'corrupt':
          return { status: 'corrupt', generation };
      }
      return { status: 'unavailable' };
    } catch {
      return { status: 'unavailable' };
    } finally {
      db?.close();
    }
  }

  async save(language: LanguageId, source: string, expectedGeneration: number): Promise<DraftSaveOutcome> {
    if (!this.factory) return { status: 'unavailable' };
    let db: IDBDatabase | undefined;
    let forcedOutcome: DraftSaveOutcome | null = null;
    try {
      db = await openDraftDb(this.factory, this.dbName, this.openTimeoutMs);
      const tx = db.transaction([DRAFT_STORE_NAME, DRAFT_META_STORE_NAME], 'readwrite');
      const drafts = tx.objectStore(DRAFT_STORE_NAME);
      const meta = tx.objectStore(DRAFT_META_STORE_NAME);
      const draftRequest = drafts.get(language);
      const generationRequest = meta.get(DRAFT_GENERATION_KEY);

      let generation = 0;
      let invalidMeta = false;
      let draftReady = false;
      let generationReady = false;
      let outcome: DraftSaveOutcome | null = null;

      const finalize = () => {
        if (!draftReady || !generationReady) return;
        if (invalidMeta) {
          outcome = { status: 'unavailable' };
          return;
        }
        if (generation !== expectedGeneration) {
          outcome = { status: 'cleared_elsewhere', generation };
          return;
        }
        const parsed = parseStoredDraft(draftRequest.result as unknown, language);
        if (parsed.kind === 'newer') {
          outcome = { status: 'newer_schema' };
          return;
        }
        const updatedAt = this.clock();
        const record: DraftRecordV1 = {
          language,
          source,
          schemaVersion: DRAFT_RECORD_SCHEMA_VERSION,
          updatedAt,
        };
        try {
          drafts.put(record);
          outcome = { status: 'saved', generation, updatedAt };
        } catch (error) {
          forcedOutcome = isQuotaError(error) ? { status: 'quota_exceeded' } : { status: 'unavailable' };
          try {
            tx.abort();
          } catch {
            // Transaction may already be inactive.
          }
        }
      };

      draftRequest.onsuccess = () => {
        draftReady = true;
        finalize();
      };
      generationRequest.onsuccess = () => {
        const raw = generationRequest.result as unknown;
        if (raw === undefined) {
          generation = 0;
        } else if (isGenerationRecord(raw)) {
          generation = raw.value;
        } else {
          invalidMeta = true;
        }
        generationReady = true;
        finalize();
      };

      await waitForTransaction(tx);
      return forcedOutcome ?? outcome ?? { status: 'unavailable' };
    } catch (error) {
      if (forcedOutcome) return forcedOutcome;
      return isQuotaError(error) ? { status: 'quota_exceeded' } : { status: 'unavailable' };
    } finally {
      db?.close();
    }
  }

  async clearAll(): Promise<DraftClearOutcome> {
    if (!this.factory) return { status: 'unavailable' };
    let db: IDBDatabase | undefined;
    try {
      db = await openDraftDb(this.factory, this.dbName, this.openTimeoutMs);
      const tx = db.transaction([DRAFT_STORE_NAME, DRAFT_META_STORE_NAME], 'readwrite');
      const drafts = tx.objectStore(DRAFT_STORE_NAME);
      const meta = tx.objectStore(DRAFT_META_STORE_NAME);
      const generationRequest = meta.get(DRAFT_GENERATION_KEY);
      let nextGeneration = 1;
      let invalidMeta = false;

      generationRequest.onsuccess = () => {
        const raw = generationRequest.result as unknown;
        let current = 0;
        if (raw !== undefined) {
          if (isGenerationRecord(raw)) {
            current = raw.value;
          } else {
            invalidMeta = true;
          }
        }
        if (invalidMeta) return;
        nextGeneration = current + 1;
        drafts.clear();
        meta.put({ key: DRAFT_GENERATION_KEY, value: nextGeneration } satisfies GenerationRecord);
      };

      await waitForTransaction(tx);
      if (invalidMeta) return { status: 'unavailable' };
      return { status: 'cleared', generation: nextGeneration };
    } catch {
      return { status: 'unavailable' };
    } finally {
      db?.close();
    }
  }
}

export function createIndexedDbDraftStore(options: IndexedDbDraftStoreOptions = {}): DraftStore {
  return new IndexedDbDraftStore(options);
}
