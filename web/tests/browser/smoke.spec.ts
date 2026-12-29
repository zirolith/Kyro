import { expect, test } from '@playwright/test';

test('production entry mounts an inert React root with no product UI', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', (error) => errors.push(error.message));
  await page.goto('/');
  await page.waitForSelector('#root', { state: 'attached' });
  expect(await page.locator('#root').evaluate((node) => node.childNodes.length)).toBe(0);
  expect((await page.locator('body').innerText()).trim()).toBe('');
  expect(await page.locator('button, input, textarea, canvas, nav, main').count()).toBe(0);
  expect(errors).toEqual([]);
});
