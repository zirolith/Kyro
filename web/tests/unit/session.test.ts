import { describe, expect, it, vi } from 'vitest';
import { createBootstrapLock } from '../../src/features/session/browserLock';
import { createSessionCoordinator } from '../../src/features/session/coordinator';
import type { BootstrapLock, LockOutcome } from '../../src/features/session/types';
import type { ApiOutcome } from '../../src/shared/api/errors';
import { VALID_CSRF, VALID_SESSION } from '../support/fixtures';

function readyOutcome(): ApiOutcome<typeof VALID_SESSION> {
  return { ok: true, value: VALID_SESSION, status: 200, replayed: false };
}

function createFakeLock(kind: BootstrapLock['kind'] = 'web-locks'): BootstrapLock & { calls: number } {
  return {
    kind,
    calls: 0,
    async runExclusive<T>(task: (signal: AbortSignal) => Promise<T>): Promise<LockOutcome<T>> {
      this.calls += 1;
      return { ok: true, value: await task(new AbortController().signal) };
    },
  };
}

describe('SessionCoordinator', () => {
  it('keeps CSRF only in memory and shares one in-tab bootstrap across concurrent callers', async () => {
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const bootstrap = vi.fn(async () => {
      await gate;
      return readyOutcome();
    });
    const lock = createFakeLock();
    const coordinator = createSessionCoordinator({ lock, bootstrap });

    const a = coordinator.ensure();
    const b = coordinator.ensure();
    await Promise.resolve();
    expect(lock.calls).toBe(1);
    expect(bootstrap).toHaveBeenCalledTimes(1);
    release();
    const [ra, rb] = await Promise.all([a, b]);
    expect(ra).toEqual({ ok: true, csrfToken: VALID_CSRF, expiresAt: VALID_SESSION.expires_at });
    expect(rb).toEqual(ra);
    expect(await coordinator.ensure()).toEqual(ra);
    expect(bootstrap).toHaveBeenCalledTimes(1);
    expect(coordinator.current()).toEqual(ra);
  });

  it('does not let one caller abort poison the shared bootstrap', async () => {
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const bootstrap = vi.fn(async () => {
      await gate;
      return readyOutcome();
    });
    const coordinator = createSessionCoordinator({ lock: createFakeLock(), bootstrap });
    const abort = new AbortController();
    const abortedCall = coordinator.ensure(abort.signal);
    const liveCall = coordinator.ensure();
    abort.abort();
    expect(await abortedCall).toEqual({ ok: false, kind: 'aborted', retryable: false });
    release();
    expect(await liveCall).toMatchObject({ ok: true, csrfToken: VALID_CSRF });
  });

  it('maps lock and bootstrap failures without caching a token', async () => {
    const unavailableLock: BootstrapLock = {
      kind: 'none',
      runExclusive: async () => ({ ok: false, kind: 'coordination_unavailable' }),
    };
    const bootstrap = vi.fn(async () => readyOutcome());
    const unavailable = createSessionCoordinator({ lock: unavailableLock, bootstrap });
    expect(await unavailable.ensure()).toEqual({
      ok: false,
      kind: 'coordination_unavailable',
      retryable: false,
    });
    expect(bootstrap).not.toHaveBeenCalled();
    expect(unavailable.current()).toBeNull();

    const failing = createSessionCoordinator({
      lock: createFakeLock(),
      bootstrap: async () => ({ ok: false, error: { kind: 'network', retryable: true } }),
    });
    expect(await failing.ensure()).toEqual({ ok: false, kind: 'session_request_failed', retryable: true });
    expect(failing.current()).toBeNull();

    const timeoutLock: BootstrapLock = {
      kind: 'indexeddb-lease',
      runExclusive: async () => ({ ok: false, kind: 'coordination_timeout' }),
    };
    const timeout = createSessionCoordinator({ lock: timeoutLock, bootstrap });
    expect(await timeout.ensure()).toEqual({ ok: false, kind: 'coordination_timeout', retryable: true });
  });

  it('fails closed when no browser coordination implementation exists', async () => {
    const lock = createBootstrapLock({ mode: 'none' });
    const bootstrap = vi.fn(async () => readyOutcome());
    const coordinator = createSessionCoordinator({ lock, bootstrap });
    expect(await coordinator.ensure()).toEqual({
      ok: false,
      kind: 'coordination_unavailable',
      retryable: false,
    });
    expect(bootstrap).not.toHaveBeenCalled();
  });

  it('recovers only once from CSRF failure when the same session fingerprint remains valid', async () => {
    const lock = createFakeLock();
    const bootstrap = vi.fn(async (): Promise<ApiOutcome<typeof VALID_SESSION>> => readyOutcome());
    const coordinator = createSessionCoordinator({ lock, bootstrap });
    const initial = await coordinator.ensure();
    expect(initial.ok).toBe(true);
    if (!initial.ok) throw new Error('expected ready');

    const before = coordinator.current();
    if (!before) throw new Error('expected current');
    const recovered = await coordinator.recoverAfterCsrfFailure({
      csrfToken: before.csrfToken,
      expiresAt: before.expiresAt,
    });
    expect(recovered).toEqual({ ok: true, csrfToken: VALID_CSRF, expiresAt: VALID_SESSION.expires_at });
    expect(lock.calls).toBe(2);
  });

  it('rejects CSRF recovery when the bootstrap returns a different session fingerprint', async () => {
    const responses: Array<ApiOutcome<typeof VALID_SESSION>> = [
      readyOutcome(),
      {
        ok: true,
        value: {
          csrf_token: 'CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC',
          expires_at: '2027-02-28T00:00:00Z',
        },
        status: 200,
        replayed: false,
      },
    ];
    const coordinator = createSessionCoordinator({
      lock: createFakeLock(),
      bootstrap: async () => responses.shift() ?? readyOutcome(),
    });
    const initial = await coordinator.ensure();
    if (!initial.ok) throw new Error('expected ready');
    const result = await coordinator.recoverAfterCsrfFailure({
      csrfToken: initial.csrfToken,
      expiresAt: initial.expiresAt,
    });
    expect(result).toEqual({ ok: false, kind: 'session_changed', retryable: false });
    expect(coordinator.current()).toBeNull();
  });

  it('returns session_changed when invalidated while bootstrap is pending, without caching the stale result', async () => {
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    let calls = 0;
    const bootstrap = vi.fn(async () => {
      calls += 1;
      if (calls === 1) await gate;
      return readyOutcome();
    });
    const lock = createFakeLock();
    const coordinator = createSessionCoordinator({ lock, bootstrap });
    const pending = coordinator.ensure();
    await Promise.resolve();
    expect(lock.calls).toBe(1);
    coordinator.invalidate();
    release();
    expect(await pending).toEqual({ ok: false, kind: 'session_changed', retryable: false });
    expect(coordinator.current()).toBeNull();
    expect(await coordinator.ensure()).toMatchObject({ ok: true, csrfToken: VALID_CSRF });
    expect(bootstrap).toHaveBeenCalledTimes(2);
  });

  it('returns session_changed when invalidated while CSRF recovery is pending', async () => {
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    let calls = 0;
    const bootstrap = vi.fn(async () => {
      calls += 1;
      if (calls === 2) await gate;
      return readyOutcome();
    });
    const coordinator = createSessionCoordinator({ lock: createFakeLock(), bootstrap });
    const initial = await coordinator.ensure();
    if (!initial.ok) throw new Error('expected ready');
    const recovery = coordinator.recoverAfterCsrfFailure({
      csrfToken: initial.csrfToken,
      expiresAt: initial.expiresAt,
    });
    await Promise.resolve();
    coordinator.invalidate();
    release();
    expect(await recovery).toEqual({ ok: false, kind: 'session_changed', retryable: false });
    expect(coordinator.current()).toBeNull();
  });

  it('does not allow recovery without matching cached session identity', async () => {
    const bootstrap = vi.fn(async () => readyOutcome());
    const coordinator = createSessionCoordinator({ lock: createFakeLock(), bootstrap });
    expect(
      await coordinator.recoverAfterCsrfFailure({
        csrfToken: VALID_CSRF,
        expiresAt: VALID_SESSION.expires_at,
      }),
    ).toEqual({ ok: false, kind: 'session_changed', retryable: false });
    expect(bootstrap).not.toHaveBeenCalled();
  });

  it('invalidates cached credentials so the next explicit ensure bootstraps again', async () => {
    let count = 0;
    const coordinator = createSessionCoordinator({
      lock: createFakeLock(),
      bootstrap: async () => {
        count += 1;
        return readyOutcome();
      },
    });
    await coordinator.ensure();
    coordinator.invalidate();
    expect(coordinator.current()).toBeNull();
    await coordinator.ensure();
    expect(count).toBe(2);
  });

  it('clears and hides an expired cached session from current()', async () => {
    let now = Date.parse('2027-01-01T00:00:00Z');
    const bootstrap = vi.fn(async (): Promise<ApiOutcome<typeof VALID_SESSION>> => ({
      ok: true,
      value: { csrf_token: VALID_CSRF, expires_at: '2027-01-02T00:00:00Z' },
      status: 200,
      replayed: false,
    }));
    const coordinator = createSessionCoordinator({
      lock: createFakeLock(),
      bootstrap,
      now: () => now,
    });
    expect(await coordinator.ensure()).toMatchObject({ ok: true });
    now = Date.parse('2027-01-02T00:00:00Z');
    expect(coordinator.current()).toBeNull();
    expect(coordinator.current()).toBeNull();
    expect(bootstrap).toHaveBeenCalledTimes(1);
  });

  it('does not return an expired cached session from ensure() and bootstraps a fresh one', async () => {
    let now = Date.parse('2027-01-01T00:00:00Z');
    const bootstrap = vi
      .fn<() => Promise<ApiOutcome<typeof VALID_SESSION>>>()
      .mockResolvedValueOnce({
        ok: true,
        value: { csrf_token: VALID_CSRF, expires_at: '2027-01-02T00:00:00Z' },
        status: 200,
        replayed: false,
      })
      .mockResolvedValueOnce({
        ok: true,
        value: { csrf_token: VALID_CSRF, expires_at: '2027-01-03T00:00:00Z' },
        status: 200,
        replayed: false,
      });
    const coordinator = createSessionCoordinator({
      lock: createFakeLock(),
      bootstrap,
      now: () => now,
    });
    const first = await coordinator.ensure();
    expect(first).toMatchObject({ ok: true, expiresAt: '2027-01-02T00:00:00Z' });
    now = Date.parse('2027-01-02T00:00:01Z');
    const refreshed = await coordinator.ensure();
    expect(refreshed).toEqual({
      ok: true,
      csrfToken: VALID_CSRF,
      expiresAt: '2027-01-03T00:00:00Z',
    });
    expect(bootstrap).toHaveBeenCalledTimes(2);
  });

  it('refuses CSRF recovery for an expired cached session and requires explicit fresh ensure()', async () => {
    let now = Date.parse('2027-01-01T00:00:00Z');
    const bootstrap = vi
      .fn<() => Promise<ApiOutcome<typeof VALID_SESSION>>>()
      .mockResolvedValueOnce({
        ok: true,
        value: { csrf_token: VALID_CSRF, expires_at: '2027-01-02T00:00:00Z' },
        status: 200,
        replayed: false,
      })
      .mockResolvedValueOnce({
        ok: true,
        value: { csrf_token: VALID_CSRF, expires_at: '2027-01-03T00:00:00Z' },
        status: 200,
        replayed: false,
      });
    const coordinator = createSessionCoordinator({
      lock: createFakeLock(),
      bootstrap,
      now: () => now,
    });
    const initial = await coordinator.ensure();
    if (!initial.ok) throw new Error('expected ready');
    now = Date.parse('2027-01-02T00:00:01Z');
    expect(
      await coordinator.recoverAfterCsrfFailure({
        csrfToken: initial.csrfToken,
        expiresAt: initial.expiresAt,
      }),
    ).toEqual({ ok: false, kind: 'session_changed', retryable: false });
    expect(bootstrap).toHaveBeenCalledTimes(1);
    expect(coordinator.current()).toBeNull();
    expect(await coordinator.ensure()).toEqual({
      ok: true,
      csrfToken: VALID_CSRF,
      expiresAt: '2027-01-03T00:00:00Z',
    });
    expect(bootstrap).toHaveBeenCalledTimes(2);
  });

  it('returns session_changed for a bootstrap invalidated while pending even when the lock fails', async () => {
    let releaseLock!: (outcome: LockOutcome<unknown>) => void;
    let started!: () => void;
    const entered = new Promise<void>((resolve) => {
      started = resolve;
    });
    const lock: BootstrapLock = {
      kind: 'web-locks',
      runExclusive: async <T>(): Promise<LockOutcome<T>> => {
        started();
        return await new Promise<LockOutcome<T>>((resolve) => {
          releaseLock = resolve as (outcome: LockOutcome<unknown>) => void;
        });
      },
    };
    const bootstrap = vi.fn(async () => readyOutcome());
    const coordinator = createSessionCoordinator({ lock, bootstrap });
    const pending = coordinator.ensure();
    await entered;
    coordinator.invalidate();
    releaseLock({ ok: false, kind: 'coordination_unavailable' });
    expect(await pending).toEqual({ ok: false, kind: 'session_changed', retryable: false });
    expect(coordinator.current()).toBeNull();
  });

  it('returns session_changed for a bootstrap invalidated while pending even when the API bootstrap fails', async () => {
    let releaseBootstrap!: () => void;
    let started!: () => void;
    const entered = new Promise<void>((resolve) => {
      started = resolve;
    });
    const bootstrap = vi.fn(async (): Promise<ApiOutcome<typeof VALID_SESSION>> => {
      started();
      await new Promise<void>((resolve) => {
        releaseBootstrap = resolve;
      });
      return { ok: false, error: { kind: 'network', retryable: true } };
    });
    const coordinator = createSessionCoordinator({ lock: createFakeLock(), bootstrap });
    const pending = coordinator.ensure();
    await entered;
    coordinator.invalidate();
    releaseBootstrap();
    expect(await pending).toEqual({ ok: false, kind: 'session_changed', retryable: false });
    expect(coordinator.current()).toBeNull();
  });

  it('returns session_changed for CSRF recovery invalidated while pending even when the lock fails', async () => {
    let releaseLock!: (outcome: LockOutcome<unknown>) => void;
    let recoveryStarted!: () => void;
    const entered = new Promise<void>((resolve) => {
      recoveryStarted = resolve;
    });
    let calls = 0;
    const lock: BootstrapLock = {
      kind: 'web-locks',
      runExclusive: async <T>(task: (signal: AbortSignal) => Promise<T>): Promise<LockOutcome<T>> => {
        calls += 1;
        if (calls === 1) return { ok: true, value: await task(new AbortController().signal) };
        recoveryStarted();
        return await new Promise<LockOutcome<T>>((resolve) => {
          releaseLock = resolve as (outcome: LockOutcome<unknown>) => void;
        });
      },
    };
    const coordinator = createSessionCoordinator({
      lock,
      bootstrap: async () => readyOutcome(),
    });
    const initial = await coordinator.ensure();
    if (!initial.ok) throw new Error('expected ready');
    const recovery = coordinator.recoverAfterCsrfFailure({
      csrfToken: initial.csrfToken,
      expiresAt: initial.expiresAt,
    });
    await entered;
    coordinator.invalidate();
    releaseLock({ ok: false, kind: 'coordination_unavailable' });
    expect(await recovery).toEqual({ ok: false, kind: 'session_changed', retryable: false });
    expect(coordinator.current()).toBeNull();
  });

  it('returns session_changed for CSRF recovery invalidated while pending even when the API bootstrap fails', async () => {
    let releaseBootstrap!: () => void;
    let recoveryStarted!: () => void;
    const entered = new Promise<void>((resolve) => {
      recoveryStarted = resolve;
    });
    let calls = 0;
    const bootstrap = vi.fn(async (): Promise<ApiOutcome<typeof VALID_SESSION>> => {
      calls += 1;
      if (calls === 1) return readyOutcome();
      recoveryStarted();
      await new Promise<void>((resolve) => {
        releaseBootstrap = resolve;
      });
      return { ok: false, error: { kind: 'network', retryable: true } };
    });
    const coordinator = createSessionCoordinator({
      lock: createFakeLock(),
      bootstrap,
    });
    const initial = await coordinator.ensure();
    if (!initial.ok) throw new Error('expected ready');
    const recovery = coordinator.recoverAfterCsrfFailure({
      csrfToken: initial.csrfToken,
      expiresAt: initial.expiresAt,
    });
    await entered;
    coordinator.invalidate();
    releaseBootstrap();
    expect(await recovery).toEqual({ ok: false, kind: 'session_changed', retryable: false });
    expect(coordinator.current()).toBeNull();
  });
});
