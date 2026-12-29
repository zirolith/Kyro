import { describe, expect, it, vi } from 'vitest';
import { createIndexedDbLeaseLock } from '../../src/features/session/indexedDbLeaseLock';

describe('IndexedDB lease lock fail-closed paths', () => {
  it('fails closed when secure owner identity cannot be generated', async () => {
    const open = vi.fn();
    const factory = { open } as unknown as IDBFactory;
    const lock = createIndexedDbLeaseLock({
      factory,
      ownerId: () => {
        throw new Error('no secure random');
      },
    });
    expect(await lock.runExclusive(async () => 'ok')).toEqual({
      ok: false,
      kind: 'coordination_unavailable',
    });
    expect(open).not.toHaveBeenCalled();
  });

  it('does not fall back to Math.random when crypto is unavailable', async () => {
    const open = vi.fn();
    const factory = { open } as unknown as IDBFactory;
    vi.stubGlobal('crypto', undefined);
    try {
      const lock = createIndexedDbLeaseLock({ factory });
      expect(await lock.runExclusive(async () => 'ok')).toEqual({
        ok: false,
        kind: 'coordination_unavailable',
      });
      expect(open).not.toHaveBeenCalled();
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('closes a late open success after the open timeout', async () => {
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
    const lock = createIndexedDbLeaseLock({
      factory,
      ownerId: () => 'owner-1',
      openTimeoutMs: 10,
    });
    expect(await lock.runExclusive(async () => 'ok')).toEqual({
      ok: false,
      kind: 'coordination_unavailable',
    });
    expect(close).not.toHaveBeenCalled();
    request.onsuccess?.();
    expect(close).toHaveBeenCalledTimes(1);
  });
});
