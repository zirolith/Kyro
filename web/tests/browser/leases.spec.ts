import { expect, test } from '@playwright/test';
import { openHarness } from './apiFixture';

const LEASE_KEY = 'kyro-session-bootstrap-v1';

test.describe('IndexedDB lease coordination', () => {
  test('releases the lease after completion', async ({ context }) => {
    const page = await openHarness(context);
    const outcome = await page.evaluate(
      (key) =>
        window.__kyroTest.leaseRun(
          {
            lockName: key,
            leaseTtlMs: 1000,
            renewIntervalMs: 150,
            acquireTimeoutMs: 3000,
            retryMinMs: 20,
            retryMaxMs: 50,
          },
          0,
        ),
      LEASE_KEY,
    );
    expect(outcome).toEqual({ ok: true, value: 'task-completed' });
    const record = await page.evaluate((key) => window.__kyroTest.readLeaseRecord(undefined as unknown as string, key), LEASE_KEY);
    expect(record).toBeUndefined();
  });

  test('recovers an expired lease after the holding tab closes', async ({ context }) => {
    const holder = await openHarness(context);
    const waiter = await openHarness(context);
    const started = await holder.evaluate(
      (key) =>
        window.__kyroTest.leaseStart(
          {
            lockName: key,
            leaseTtlMs: 400,
            renewIntervalMs: 80,
            acquireTimeoutMs: 3000,
            retryMinMs: 20,
            retryMaxMs: 50,
          },
          20_000,
        ),
      LEASE_KEY,
    );
    expect(typeof started).toBe('string');
    await expect
      .poll(async () =>
        holder.evaluate(
          (key) => window.__kyroTest.readLeaseRecord(undefined as unknown as string, key),
          LEASE_KEY,
        ),
      )
      .toMatchObject({ name: LEASE_KEY });

    await holder.close();
    const before = Date.now();
    const outcome = await waiter.evaluate(
      (key) =>
        window.__kyroTest.leaseRun(
          {
            lockName: key,
            leaseTtlMs: 300,
            renewIntervalMs: 80,
            acquireTimeoutMs: 3000,
            retryMinMs: 20,
            retryMaxMs: 50,
          },
          0,
        ),
      LEASE_KEY,
    );
    expect(outcome).toEqual({ ok: true, value: 'task-completed' });
    expect(Date.now() - before).toBeGreaterThanOrEqual(100);
    const record = await waiter.evaluate(
      (key) => window.__kyroTest.readLeaseRecord(undefined as unknown as string, key),
      LEASE_KEY,
    );
    expect(record).toBeUndefined();
  });

  test('returns lock_lost when the lease expires before task completion without deleting the expired record', async ({
    context,
  }) => {
    const page = await openHarness(context);
    const started = await page.evaluate(
      (key) =>
        window.__kyroTest.leaseStart(
          {
            lockName: key,
            leaseTtlMs: 120,
            renewIntervalMs: 60_000,
            acquireTimeoutMs: 3000,
            retryMinMs: 20,
            retryMaxMs: 50,
          },
          320,
        ),
      LEASE_KEY,
    );
    await expect
      .poll(async () =>
        page.evaluate(
          (key) => window.__kyroTest.readLeaseRecord(undefined as unknown as string, key),
          LEASE_KEY,
        ),
      )
      .toMatchObject({ name: LEASE_KEY });

    await page.waitForTimeout(180);
    await expect
      .poll(() => page.evaluate((id) => window.__kyroTest.leaseResult(id), started))
      .toMatchObject({ done: true, outcome: { ok: false, kind: 'lock_lost' } });
    const record = await page.evaluate(
      (key) => window.__kyroTest.readLeaseRecord(undefined as unknown as string, key),
      LEASE_KEY,
    );
    expect(record).toMatchObject({ name: LEASE_KEY });
    expect((record as { expiresAt: number }).expiresAt).toBeLessThanOrEqual(Date.now());
  });

  test('returns lock_lost if the lease expires and another owner takes over before task completion', async ({
    context,
  }) => {
    const page = await openHarness(context);
    const started = await page.evaluate(
      (key) =>
        window.__kyroTest.leaseStart(
          {
            lockName: key,
            leaseTtlMs: 120,
            renewIntervalMs: 60_000,
            acquireTimeoutMs: 3000,
            retryMinMs: 20,
            retryMaxMs: 50,
          },
          350,
        ),
      LEASE_KEY,
    );
    await expect
      .poll(async () =>
        page.evaluate(
          (key) => window.__kyroTest.readLeaseRecord(undefined as unknown as string, key),
          LEASE_KEY,
        ),
      )
      .toMatchObject({ name: LEASE_KEY });

    await page.waitForTimeout(180);
    await page.evaluate(
      ({ key, ownerId, expiresAt }) =>
        window.__kyroTest.writeLeaseRecord(undefined as unknown as string, { name: key, ownerId, expiresAt }),
      { key: LEASE_KEY, ownerId: 'new-owner-after-expiry', expiresAt: Date.now() + 30_000 },
    );

    await expect
      .poll(() => page.evaluate((id) => window.__kyroTest.leaseResult(id), started))
      .toMatchObject({ done: true, outcome: { ok: false, kind: 'lock_lost' } });
    const record = await page.evaluate(
      (key) => window.__kyroTest.readLeaseRecord(undefined as unknown as string, key),
      LEASE_KEY,
    );
    expect(record).toMatchObject({ name: LEASE_KEY, ownerId: 'new-owner-after-expiry' });
  });

  test('loses the lease on ownership takeover and never deletes the new owner record on release', async ({ context }) => {
    const page = await openHarness(context);
    const started = await page.evaluate(
      (key) =>
        window.__kyroTest.leaseStart(
          {
            lockName: key,
            leaseTtlMs: 1500,
            renewIntervalMs: 80,
            acquireTimeoutMs: 3000,
            retryMinMs: 20,
            retryMaxMs: 50,
          },
          10_000,
        ),
      LEASE_KEY,
    );
    await expect
      .poll(async () =>
        page.evaluate(
          (key) => window.__kyroTest.readLeaseRecord(undefined as unknown as string, key),
          LEASE_KEY,
        ),
      )
      .toMatchObject({ name: LEASE_KEY });

    await page.evaluate(
      ({ key, ownerId, expiresAt }) =>
        window.__kyroTest.writeLeaseRecord(undefined as unknown as string, { name: key, ownerId, expiresAt }),
      { key: LEASE_KEY, ownerId: 'intruder-owner', expiresAt: Date.now() + 30_000 },
    );

    await expect
      .poll(() => page.evaluate((id) => window.__kyroTest.leaseResult(id), started))
      .toMatchObject({ done: true, outcome: { ok: false, kind: 'lock_lost' } });
    const record = await page.evaluate(
      (key) => window.__kyroTest.readLeaseRecord(undefined as unknown as string, key),
      LEASE_KEY,
    );
    expect(record).toMatchObject({ name: LEASE_KEY, ownerId: 'intruder-owner' });
  });
});
