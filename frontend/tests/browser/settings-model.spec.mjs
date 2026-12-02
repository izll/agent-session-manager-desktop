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

  // The effort beside it, on by default.
  const effort = page.locator('[data-section="agent-bars"] [data-setting="status-effort"] .toggle-btn');
  await expect(effort).toHaveClass(/active/);
  await effort.click();
  await expect.poll(() => page.evaluate(() => window.dialogChromeFixture.settingsSaves().at(-1)?.statusHideEffort)).toBe(true);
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

// Where the pull requests and issues are, and whether they count: with Git, on the
// General tab, where the view bar's order is too.
test('the GitHub settings are with Git on the General tab', async ({ page }) => {
  await page.goto('/tests/browser/dialog-chrome-fixture.html?dialog=settings');
  await expect(page.locator('body')).toHaveAttribute('data-fixture-ready', 'true', { timeout: 30_000 });
  // In the view bar by default, so the order lists them.
  await expect(page.locator('[data-setting="view-order"] [data-view="prs"]')).toHaveCount(1);
  await expect(page.locator('[data-section="bars"] [data-setting^="github-"]')).toHaveCount(0);
  const saves = () => page.evaluate(() => window.dialogChromeFixture.settingsSaves());

  const placement = page.locator('[data-section="git"] [data-setting="github-placement"]');
  await expect(placement.locator('.select-value')).toHaveText(/view bar|nézetsáv/i);
  await placement.locator('.select-trigger').click();
  await page.locator('body > .select-dropdown').getByRole('button', { name: /right|jobb/i }).click();
  await expect.poll(async () => (await saves()).at(-1)?.githubPlacement).toBe('icons');

  // Where the session list shows them, for every session that does not choose.
  const sessionCounts = page.locator('[data-section="git"] [data-setting="github-session-counts"]');
  await expect(sessionCounts.locator('.select-value')).toHaveText(/Not shown|Nem látszik/);
  await sessionCounts.locator('.select-trigger').click();
  await page.locator('body > .select-dropdown').getByRole('button', { name: /each tab's row|fül sorában/i }).click();
  await expect.poll(async () => (await saves()).at(-1)?.githubSessionCounts).toBe('tabs');

  const counts = page.locator('[data-section="git"] [data-setting="github-counts"] .toggle-btn');
  await expect(counts).toHaveClass(/active/);
  await counts.click();
  await expect.poll(async () => (await saves()).at(-1)?.githubHideCounts).toBe(true);

  const highlight = page.locator('[data-section="git"] [data-setting="github-highlight-issues"] .toggle-btn');
  await expect(highlight).toHaveClass(/active/);
  await highlight.click();
  await expect.poll(async () => (await saves()).at(-1)?.githubPlainIssues).toBe(true);

  // What is counted: your own, and the reviews asked of you.
  for (const [setting, key, name] of [
    ['github-issue-count', 'githubIssueCount', /assigned to me|hozzám rendelt/i],
    ['github-pr-count', 'githubPrCount', /opened by me|általam nyitott/i],
  ]) {
    const select = page.locator(`[data-section="git"] [data-setting="${setting}"]`);
    await select.locator('.select-trigger').click();
    await page.locator('body > .select-dropdown').getByRole('button', { name }).click();
    await expect.poll(async () => (await saves()).at(-1)?.[key]).toBe('mine');
  }
  const reviews = page.locator('[data-section="git"] [data-setting="github-reviews"] .toggle-btn');
  await expect(reviews).toHaveClass(/active/);
  await reviews.click();
  await expect.poll(async () => (await saves()).at(-1)?.githubHideReviews).toBe(true);

  // On the right, they are no views to order.
  await expect(page.locator('[data-setting="view-order"] [data-view="terminal"]')).toHaveCount(1);
  await expect(page.locator('[data-setting="view-order"] [data-view="prs"]')).toHaveCount(0);
});

// A repository counted otherwise than the rest is listed, and can be given back to
// the settings for every repository.
test('repositories counted otherwise are listed, each with a reset', async ({ page }) => {
  await page.goto('/tests/browser/dialog-chrome-fixture.html?dialog=settings&repoCounts');
  await expect(page.locator('body')).toHaveAttribute('data-fixture-ready', 'true', { timeout: 30_000 });
  const row = page.locator('[data-section="git"] [data-github-repo-override="izll/owned"]');
  await expect(row).toContainText('izll/owned');
  await expect(row).toContainText(/All open|Összes nyitott/);
  await expect(row).toContainText(/Opened by me|Általam nyitott/);
  await row.locator('[data-action="reset"]').click();
  await expect.poll(() => page.evaluate(() => window.dialogChromeFixture.settingsSaves().at(-1)?.githubRepoCounts)).toEqual({});
  await expect(page.locator('[data-github-repo-override]')).toHaveCount(0);
});
