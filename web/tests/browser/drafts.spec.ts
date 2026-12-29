import { expect, test } from '@playwright/test';
import { openHarness } from './apiFixture';

test.describe('IndexedDB DraftStore', () => {
  test('persists source drafts per language and clears atomically with a generation increment', async ({ context }) => {
    const page = await openHarness(context);
    const store = await page.evaluate(() => window.__kyroTest.draftCreate({ dbName: 'kyro-drafts-basic' }));
    expect(await page.evaluate((id) => window.__kyroTest.draftLoad(id, 'python'), store)).toEqual({
      status: 'not_found',
      generation: 0,
    });
    const savedPython = await page.evaluate(
      ({ id }) => window.__kyroTest.draftSave(id, 'python', 'print("hello")', 0),
      { id: store },
    );
    expect(savedPython).toMatchObject({ status: 'saved', generation: 0 });
    expect(await page.evaluate((id) => window.__kyroTest.draftLoad(id, 'python'), store)).toMatchObject({
      status: 'found',
      source: 'print("hello")',
      generation: 0,
    });
    const savedC = await page.evaluate(
      ({ id }) => window.__kyroTest.draftSave(id, 'c', 'int main(void) { return 0; }', 0),
      { id: store },
    );
    expect(savedC).toMatchObject({ status: 'saved', generation: 0 });
    expect(await page.evaluate((id) => window.__kyroTest.draftLoad(id, 'c'), store)).toMatchObject({
      status: 'found',
      source: 'int main(void) { return 0; }',
    });

    expect(await page.evaluate((id) => window.__kyroTest.draftClear(id), store)).toEqual({
      status: 'cleared',
      generation: 1,
    });
    expect(await page.evaluate((id) => window.__kyroTest.draftLoad(id, 'python'), store)).toEqual({
      status: 'not_found',
      generation: 1,
    });
    expect(await page.evaluate((id) => window.__kyroTest.draftLoad(id, 'c'), store)).toEqual({
      status: 'not_found',
      generation: 1,
    });
  });

  test('stale tab write after clear returns cleared_elsewhere and does not recreate the draft', async ({ context }) => {
    const page1 = await openHarness(context);
    const page2 = await openHarness(context);
    const dbName = 'kyro-drafts-cross-tab';
    const store1 = await page1.evaluate((name) => window.__kyroTest.draftCreate({ dbName: name }), dbName);
    const store2 = await page2.evaluate((name) => window.__kyroTest.draftCreate({ dbName: name }), dbName);
    await page1.evaluate((id) => window.__kyroTest.draftSave(id, 'python', 'print(1)', 0), store1);
    expect(await page2.evaluate((id) => window.__kyroTest.draftLoad(id, 'python'), store2)).toMatchObject({
      status: 'found',
      source: 'print(1)',
      generation: 0,
    });
    await page1.evaluate((id) => window.__kyroTest.draftClear(id), store1);
    expect(
      await page2.evaluate((id) => window.__kyroTest.draftSave(id, 'python', 'stale write', 0), store2),
    ).toEqual({ status: 'cleared_elsewhere', generation: 1 });
    expect(await page2.evaluate((id) => window.__kyroTest.draftLoad(id, 'python'), store2)).toEqual({
      status: 'not_found',
      generation: 1,
    });
    expect(
      await page2.evaluate(
        ({ name }) => window.__kyroTest.getDraftRaw(name, 'python'),
        { name: dbName },
      ),
    ).toBeUndefined();
  });

  test('migrates legacy records, preserves newer schema, and handles corrupt records without throwing', async ({
    context,
  }) => {
    const page = await openHarness(context);
    const dbName = 'kyro-drafts-records';
    const store = await page.evaluate((name) => window.__kyroTest.draftCreate({ dbName: name }), dbName);

    await page.evaluate(
      ({ name }) => window.__kyroTest.putDraftRaw(name, 'python', { source: 'legacy', updatedAt: 42 }),
      { name: dbName },
    );
    expect(await page.evaluate((id) => window.__kyroTest.draftLoad(id, 'python'), store)).toMatchObject({
      status: 'found',
      source: 'legacy',
      migrated: true,
    });
    expect(
      await page.evaluate(({ name }) => window.__kyroTest.getDraftRaw(name, 'python'), { name: dbName }),
    ).toMatchObject({ schemaVersion: 1, source: 'legacy' });

    await page.evaluate(
      ({ name }) =>
        window.__kyroTest.putDraftRaw(name, 'rust', { source: 'future', schemaVersion: 2, updatedAt: 1 }),
      { name: dbName },
    );
    expect(await page.evaluate((id) => window.__kyroTest.draftLoad(id, 'rust'), store)).toMatchObject({
      status: 'newer_schema',
      recordVersion: 2,
    });
    expect(await page.evaluate((id) => window.__kyroTest.draftSave(id, 'rust', 'overwrite', 0), store)).toEqual({
      status: 'newer_schema',
    });
    expect(
      await page.evaluate(({ name }) => window.__kyroTest.getDraftRaw(name, 'rust'), { name: dbName }),
    ).toMatchObject({ source: 'future', schemaVersion: 2 });

    await page.evaluate(
      ({ name }) =>
        window.__kyroTest.putDraftRaw(name, 'c', { source: 42, schemaVersion: 1, updatedAt: 1 }),
      { name: dbName },
    );
    expect(await page.evaluate((id) => window.__kyroTest.draftLoad(id, 'c'), store)).toMatchObject({
      status: 'corrupt',
    });
  });

  test('maps unavailable storage to typed failures for all operations', async ({ context }) => {
    const page = await openHarness(context);
    const store = await page.evaluate(() => window.__kyroTest.draftCreate({ factory: null }));
    expect(await page.evaluate((id) => window.__kyroTest.draftLoad(id, 'python'), store)).toEqual({
      status: 'unavailable',
    });
    expect(await page.evaluate((id) => window.__kyroTest.draftSave(id, 'python', 'x', 0), store)).toEqual({
      status: 'unavailable',
    });
    expect(await page.evaluate((id) => window.__kyroTest.draftClear(id), store)).toEqual({
      status: 'unavailable',
    });
  });

  test('maps IndexedDB quota failure to quota_exceeded without throwing', async ({ context }) => {
    const page = await openHarness(context);
    const store = await page.evaluate(() => window.__kyroTest.draftCreate({ dbName: 'kyro-drafts-quota' }));
    const result = await page.evaluate(async (id) => {
      const proto = IDBObjectStore.prototype;
      const original = proto.put;
      proto.put = function patchedPut(
        this: IDBObjectStore,
        ...args: Parameters<IDBObjectStore['put']>
      ): IDBRequest<IDBValidKey> {
        if (this.name === 'drafts') {
          throw new DOMException('quota exceeded', 'QuotaExceededError');
        }
        return original.apply(this, args);
      } as typeof proto.put;
      try {
        return await window.__kyroTest.draftSave(id, 'python', 'print(1)', 0);
      } finally {
        proto.put = original;
      }
    }, store);
    expect(result).toEqual({ status: 'quota_exceeded' });
  });
});
