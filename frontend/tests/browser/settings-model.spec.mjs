import { test, expect } from '@playwright/test';

// The model belongs to the agent: its setting is on the Agents tab, with the agent
// tabs' bars, and the choice is saved.
test('the model display is set on the Agents tab @webkit', async ({ page }) => {
  await page.goto('/tests/browser/dialog-chrome-fixture.html?dialog=settings&agents');
  await expect(page.locator('body')).toHaveAttribute('data-fixture-ready', 'true', { timeout: 30_000 });
  await expect(page.locator('[data-setting="status-model-display"]')).toHaveCount(0);

  await page.getByRole('button', { name: /^(Agents|Agentek)$/ }).first().click();
  const row = page.locator('[data-section="agent-bars"] [data-setting="status-model-display"]');
  await expect(row).toBeVisible();
  await expect(row.locator('.select-value')).toHaveText(/Highlighted|Kiemelve/);

  await row.locator('.select-trigger').click();
  await page.locator('body > .select-dropdown').getByRole('button', { name: /^(Plain|Egyszerűen)$/ }).click();
  await expect.poll(() => page.evaluate(() => window.dialogChromeFixture.settingsSaves().at(-1)?.statusModelDisplay)).toBe('plain');
});

// What is about the agents is on the Agents tab; the editor is not a notification.
test('the usage rings are on the Agents tab, the editor has a section of its own', async ({ page }) => {
  await page.goto('/tests/browser/dialog-chrome-fixture.html?dialog=settings&agents');
  await expect(page.locator('body')).toHaveAttribute('data-fixture-ready', 'true', { timeout: 30_000 });
  await expect(page.locator('[data-section="usage-rings"]')).toHaveCount(0);
  await expect(page.locator('[data-section="external-editor"] .setting-input')).toBeVisible();

  await page.getByRole('button', { name: /^(Agents|Agentek)$/ }).first().click();
  await expect(page.locator('[data-section="usage-rings"]')).toBeVisible();
  await expect(page.locator('[data-section="usage-rings"] .setting-item')).toHaveCount(4);
});
