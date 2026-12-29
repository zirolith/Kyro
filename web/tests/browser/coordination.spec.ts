import { expect, test } from '@playwright/test';
import { installSessionApi, openHarness, type InstalledSessionApi } from './apiFixture';

interface EnsureResult {
  ok: boolean;
  csrfToken?: string;
  expiresAt?: string;
  kind?: string;
}

async function runConcurrentBootstrap(
  context: Parameters<typeof openHarness>[0],
  lockMode: 'web-locks' | 'indexeddb-lease',
): Promise<{ api: InstalledSessionApi; first: EnsureResult; second: EnsureResult }> {
  let releaseFirst!: () => void;
  const firstGate = new Promise<void>((resolve) => {
    releaseFirst = resolve;
  });
  const api = await installSessionApi(context, {
    beforeResponse: async (callNumber) => {
      if (callNumber === 1) await firstGate;
    },
  });
  const page1 = await openHarness(context);
  const page2 = await openHarness(context);
  const hasWebLocks = await page1.evaluate(() => typeof navigator.locks?.request === 'function');
  expect(hasWebLocks).toBe(true);

  const session1 = await page1.evaluate(
    (mode) =>
      window.__kyroTest.sessionCreate({
        lockMode: mode,
        leaseTtlMs: 800,
        renewIntervalMs: 150,
        acquireTimeoutMs: 5_000,
        retryMinMs: 20,
        retryMaxMs: 60,
      }),
    lockMode,
  );
  const session2 = await page2.evaluate(
    (mode) =>
      window.__kyroTest.sessionCreate({
        lockMode: mode,
        leaseTtlMs: 800,
        renewIntervalMs: 150,
        acquireTimeoutMs: 5_000,
        retryMinMs: 20,
        retryMaxMs: 60,
      }),
    lockMode,
  );

  const firstPromise = page1.evaluate((id) => window.__kyroTest.sessionEnsure(id), session1);
  await expect.poll(() => api.calls.requests).toBe(1);
  const secondPromise = page2.evaluate((id) => window.__kyroTest.sessionEnsure(id), session2);
  await page2.waitForTimeout(150);
  expect(api.calls.requests).toBe(1);
  expect(api.calls.maxConcurrent).toBe(1);
  expect(api.calls.methods[0]).toBe('POST');
  expect(api.calls.origins[0]).toBe('http://127.0.0.1:4173');
  expect(api.calls.bodies[0]).toBe('');

  releaseFirst();
  const [first, second] = (await Promise.all([firstPromise, secondPromise])) as [EnsureResult, EnsureResult];
  expect(first.ok).toBe(true);
  expect(second.ok).toBe(true);
  expect(first.csrfToken).toBeTruthy();
  expect(second.csrfToken).toBe(first.csrfToken);
  expect(second.expiresAt).toBe(first.expiresAt);
  expect(api.calls.requests).toBe(2);
  expect(api.calls.maxConcurrent).toBe(1);
  expect(api.calls.sessionsCreated).toBe(1);
  return { api, first, second };
}

test.describe('cross-tab session bootstrap', () => {
  test('Web Locks serializes concurrent first bootstrap and reuses the session', async ({ context }) => {
    const { api } = await runConcurrentBootstrap(context, 'web-locks');
    expect(api.calls.sessionsCreated).toBe(1);
    expect(api.calls.requests).toBe(2);
  });

  test('forced IndexedDB lease fallback serializes concurrent bootstrap even with Web Locks present', async ({ context }) => {
    const { api } = await runConcurrentBootstrap(context, 'indexeddb-lease');
    expect(api.calls.sessionsCreated).toBe(1);
    expect(api.calls.requests).toBe(2);
  });

  test('established session is reused by a later tab without creating a second session', async ({ context }) => {
    const api = await installSessionApi(context);
    const page1 = await openHarness(context);
    const page2 = await openHarness(context);
    const session1 = await page1.evaluate(() => window.__kyroTest.sessionCreate({ lockMode: 'web-locks' }));
    const created = (await page1.evaluate((id) => window.__kyroTest.sessionEnsure(id), session1)) as EnsureResult;
    expect(created.ok).toBe(true);
    const session2 = await page2.evaluate(() => window.__kyroTest.sessionCreate({ lockMode: 'web-locks' }));
    const reused = (await page2.evaluate((id) => window.__kyroTest.sessionEnsure(id), session2)) as EnsureResult;
    expect(reused.ok).toBe(true);
    expect(reused.csrfToken).toBe(created.csrfToken);
    expect(api.calls.requests).toBe(2);
    expect(api.calls.sessionsCreated).toBe(1);
    expect(api.calls.maxConcurrent).toBe(1);
  });

  test('fails closed without calling the API when both coordination mechanisms are unavailable', async ({ context }) => {
    const api = await installSessionApi(context);
    const page = await openHarness(context);
    await page.evaluate(() => {
      Object.defineProperty(window, 'indexedDB', { value: undefined, configurable: true });
      Object.defineProperty(navigator, 'locks', { value: undefined, configurable: true });
    });
    const session = await page.evaluate(() => window.__kyroTest.sessionCreate({ lockMode: 'auto' }));
    const result = (await page.evaluate((id) => window.__kyroTest.sessionEnsure(id), session)) as EnsureResult;
    expect(result).toEqual({ ok: false, kind: 'coordination_unavailable', retryable: false });
    expect(api.calls.requests).toBe(0);
  });
});
