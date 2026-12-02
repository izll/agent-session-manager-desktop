import { test, expect } from '@playwright/test';

// The branches on the left say what is not pushed yet, and what waits on the remote.
test('each branch says its unpushed commits @webkit', async ({ page }) => {
  await page.goto('/tests/browser/dialog-chrome-fixture.html?dialog=gitHistory&branchTrack');
  await expect(page.locator('body')).toHaveAttribute('data-fixture-ready', 'true', { timeout: 30_000 });
  const row = (name) => page.locator(`.branch-pane [data-branch="${name}"]`);
  await expect(row('master').locator('[data-unpushed]')).toHaveText(/2/);
  await expect(row('master').locator('[data-behind]')).toHaveText(/1/);
  // Tracking nothing: counted against every remote, and said so.
  await expect(row('feature').locator('[data-unpushed]')).toHaveText(/3/);
  await expect(row('feature').locator('[data-unpushed]')).toHaveAttribute('title', /remote|távoli/i);
  await expect(row('old').locator('[data-gone]')).toBeVisible();
  // Nothing to say: no mark.
  await expect(row('clean').locator('[data-unpushed], [data-behind], [data-gone]')).toHaveCount(0);
});
