import { test, expect } from '@playwright/test';

// Closing the window with sessions running here asks what to do with them.
async function open(page) {
  await page.goto('/tests/browser/quit-dialog-fixture.html');
  await expect(page.locator('body')).toHaveAttribute('data-fixture-ready', 'true', { timeout: 15_000 });
}
const dialog = (page) => page.locator('[data-quit-dialog]');
const choices = (page) => page.evaluate(() => window.quitFixture.choices());

test('it asks only when the window asks, and says how many run @webkit', async ({ page }) => {
  await open(page);
  await expect(dialog(page)).toHaveCount(0);
  await page.evaluate(() => window.quitFixture.request(3));
  await expect(dialog(page)).toBeVisible();
  await expect(dialog(page)).toContainText('3');
});

test('stopping them is the answer, and the question goes', async ({ page }) => {
  await open(page);
  await page.evaluate(() => window.quitFixture.request(2));
  await page.locator('[data-quit-stop]').click();
  await expect.poll(() => choices(page)).toEqual([{ stop: true, remember: false }]);
  await expect(dialog(page)).toHaveCount(0);
});

test('keeping them can be remembered', async ({ page }) => {
  await open(page);
  await page.evaluate(() => window.quitFixture.request(1));
  await page.locator('[data-quit-remember]').check();
  await page.locator('[data-quit-keep]').click();
  await expect.poll(() => choices(page)).toEqual([{ stop: false, remember: true }]);
});

test('a remembered tick does not carry over to the next time it asks', async ({ page }) => {
  await open(page);
  await page.evaluate(() => window.quitFixture.request(1));
  await page.locator('[data-quit-remember]').check();
  await page.locator('[data-quit-cancel]').click();
  await page.evaluate(() => window.quitFixture.request(1));
  await expect(page.locator('[data-quit-remember]')).not.toBeChecked();
});

test('cancelling, by button or Escape, quits nothing', async ({ page }) => {
  await open(page);
  await page.evaluate(() => window.quitFixture.request(1));
  await page.locator('[data-quit-cancel]').click();
  await expect(dialog(page)).toHaveCount(0);
  await page.evaluate(() => window.quitFixture.request(1));
  await expect(dialog(page)).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(dialog(page)).toHaveCount(0);
  expect(await choices(page)).toEqual([]);
});
