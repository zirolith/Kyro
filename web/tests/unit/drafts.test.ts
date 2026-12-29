import { describe, expect, it, vi } from 'vitest';
import {
  DRAFT_RECORD_SCHEMA_VERSION,
  parseStoredDraft,
} from '../../src/features/workspace/drafts/records';
import { createIndexedDbDraftStore } from '../../src/features/workspace/drafts/indexedDbDraftStore';

describe('stored draft records', () => {
  it('accepts the current schema', () => {
    const record = {
      language: 'python',
      source: 'print(1)',
      schemaVersion: DRAFT_RECORD_SCHEMA_VERSION,
      updatedAt: 123,
    };
    expect(parseStoredDraft(record, 'python')).toEqual({ kind: 'current', record });
  });

  it('migrates the legacy v0 record shape transactionally', () => {
    const legacy = { language: 'c', source: 'int main(void) { return 0; }', updatedAt: 7 };
    expect(parseStoredDraft(legacy, 'c')).toEqual({
      kind: 'legacy',
      migrated: {
        language: 'c',
        source: legacy.source,
        schemaVersion: DRAFT_RECORD_SCHEMA_VERSION,
        updatedAt: 7,
      },
    });
  });

  it('refuses newer schema versions without treating them as corrupt', () => {
    expect(
      parseStoredDraft({ language: 'rust', source: 'fn main(){}', schemaVersion: 2, updatedAt: 1 }, 'rust'),
    ).toEqual({ kind: 'newer', recordVersion: 2 });
  });

  it.each([
    ['wrong language', { language: 'java', source: 'x', schemaVersion: 1, updatedAt: 1 }],
    ['null', null],
    ['missing source', { language: 'python', schemaVersion: 1, updatedAt: 1 }],
    ['negative timestamp', { language: 'python', source: 'x', schemaVersion: 1, updatedAt: -1 }],
    ['extra field', { language: 'python', source: 'x', schemaVersion: 1, updatedAt: 1, stdin: 'secret' }],
    ['bad schema', { language: 'python', source: 'x', schemaVersion: '1', updatedAt: 1 }],
  ])('classifies %s as corrupt', (_name, value) => {
    expect(parseStoredDraft(value, 'python')).toEqual({ kind: 'corrupt' });
  });
});

describe('DraftStore late open completion', () => {
  it('closes a database connection that succeeds after open timeout', async () => {
    const close = vi.fn();
    const db = { close } as unknown as IDBDatabase;
    const request = {
      result: db,
      onupgradeneeded: null as (() => void) | null,
      onsuccess: null as (() => void) | null,
      onerror: null as (() => void) | null,
      onblocked: null as (() => void) | null,
    };
    const factory = { open: () => request } as unknown as IDBFactory;
    const store = createIndexedDbDraftStore({ factory, openTimeoutMs: 10 });
    expect(await store.load('python')).toEqual({ status: 'unavailable' });
    expect(close).not.toHaveBeenCalled();
    request.onsuccess?.();
    expect(close).toHaveBeenCalledTimes(1);
  });
});
