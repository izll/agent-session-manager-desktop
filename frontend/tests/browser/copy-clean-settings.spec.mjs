import { test, expect } from '@playwright/test';

// Copied text is tidied for the agents that wrap their own output — Claude and Codex
// by default — and the choice is made per agent, under a switch for all of it.
async function open(page) {
  await page.goto('/tests/browser/dialog-chrome-fixture.html?dialog=settings&agents');
  await expect(page.locator('body')).toHaveAttribute('data-fixture-ready', 'true', { timeout: 15_000 });
}
const chip = (page, type) => page.locator(`[data-copy-clean-agent="${type}"]`);
const lastSave = (page) => page.evaluate(() => window.dialogChromeFixture.settingsSaves().at(-1));

test('Claude and Codex are tidied by default, the rest not @webkit', async ({ page }) => {
  await open(page);
  await expect(chip(page, 'claude')).toHaveAttribute('aria-pressed', 'true');
  await expect(chip(page, 'codex')).toHaveAttribute('aria-pressed', 'true');
  await expect(chip(page, 'gemini')).toHaveAttribute('aria-pressed', 'false');
  await expect(chip(page, 'terminal')).toHaveAttribute('aria-pressed', 'false');
});

test('an agent can be added and removed', async ({ page }) => {
  await open(page);
  await chip(page, 'gemini').click();
  await expect.poll(async () => (await lastSave(page))?.terminalCopyCleanAgents).toEqual(['claude', 'codex', 'gemini']);
  await expect(chip(page, 'gemini')).toHaveAttribute('aria-pressed', 'true');
  await chip(page, 'claude').click();
  await expect.poll(async () => (await lastSave(page))?.terminalCopyCleanAgents).toEqual(['codex', 'gemini']);
});

test('with the switch off, the agents cannot be chosen', async ({ page }) => {
  await open(page);
  await page.locator('[data-setting="copy-clean"]').click();
  await expect(chip(page, 'codex')).toBeDisabled();
});
