import { test, expect } from '@playwright/test';

/**
 * The folder the diff shows: the tab's by default, or one the session chose —
 * a repository inside a folder that holds several. The header says which and
 * lets it be changed; a jump to the Files view, which still shows the tab's
 * folder, finds the file from there.
 */
async function open(page, query = '') {
  await page.goto(`/tests/browser/diff-find-fixture.html?component=diff&extra=1&file=modified.txt${query}`);
  await expect(page.locator('body')).toHaveAttribute('data-fixture-ready', 'true', { timeout: 15_000 });
  await expect(page.locator('.selected-name')).toHaveText('modified.txt', { timeout: 15_000 });
}

const chip = (page) => page.locator('[data-diff-folder]');
const folderItem = (page, action) => page.locator(`.diff-folder-menu [data-action="${action}"]`);
const calls = (page) => page.evaluate(() => window.diffHidden.diffDirCalls());

test('the header names the tab\'s folder, and another one can be chosen @webkit', async ({ page }) => {
  await open(page);
  await expect(chip(page)).toHaveText('repo');
  await expect(chip(page)).not.toHaveClass(/custom/);

  await chip(page).click();
  await expect(folderItem(page, 'session-folder')).toHaveAttribute('aria-checked', 'true');
  await folderItem(page, 'other-folder').click();

  await expect.poll(() => calls(page)).toEqual(['/repo/picked']);
  await expect(chip(page)).toHaveText('picked');
  await expect(chip(page)).toHaveClass(/custom/);
  await expect(page.locator('.diff-folder-menu')).toHaveCount(0);
});

test('a chosen folder can be left for the session\'s again', async ({ page }) => {
  await open(page, '&folder=inner');
  await expect(chip(page)).toHaveText('inner');
  await expect(chip(page)).toHaveClass(/custom/);

  await chip(page).click();
  await expect(folderItem(page, 'session-folder')).toHaveAttribute('aria-checked', 'false');
  await folderItem(page, 'session-folder').click();
  await expect.poll(() => calls(page)).toEqual(['']);
  await expect(chip(page)).toHaveText('repo');
});

test('Escape closes the folder menu', async ({ page }) => {
  await open(page);
  await chip(page).click();
  await expect(page.locator('.diff-folder-menu')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.locator('.diff-folder-menu')).toHaveCount(0);
});

// The Files view still shows the tab's folder, /repo; the diff shows
// /repo/inner. A file of the diff is found from there under inner/.
test('a jump to the Files view names the file as the Files view sees it', async ({ page }) => {
  await open(page, '&folder=inner');
  await page.locator('.file-list .file-row[data-path="added.txt"]').click({ button: 'right' });
  await page.locator('.diff-file-menu [data-action="show-in-files"]').click();
  await expect.poll(() => page.evaluate(() => window.diffHidden.fileJump()?.path)).toBe('inner/added.txt');
});

// A tab working in a folder of its own chooses its own diff folder.
test('a tab with a folder of its own chooses for itself', async ({ page }) => {
  await open(page, '&scope=tab');
  await expect(chip(page)).toBeEnabled();
  await chip(page).click();
  await expect(folderItem(page, 'session-folder')).toHaveText(/The tab's folder|A fül mappája/);
  await folderItem(page, 'other-folder').click();
  await expect.poll(() => calls(page)).toEqual(['/repo/picked']);
  await expect(chip(page)).toHaveText('picked');
});

// The folders linked to the tab are ready choices.
test('the folders linked to the tab are offered', async ({ page }) => {
  await open(page, '&linked=/repo/lib,/repo/docs');
  await chip(page).click();
  const linked = page.locator('.diff-folder-menu [data-action="linked-folder"]');
  await expect(linked).toHaveCount(2);
  await linked.first().click();
  await expect.poll(() => calls(page)).toEqual(['/repo/lib']);
  await expect(chip(page)).toHaveText('lib');
});

// The repository's other checkouts, each a click away; the one shown is marked.
test('the worktrees of the repository are listed @webkit', async ({ page }) => {
  await open(page, '&worktrees');
  await chip(page).click();
  const trees = page.locator('.diff-folder-menu [data-action="worktree"]');
  await expect(trees).toHaveCount(3);
  await expect(trees.nth(0)).toHaveAttribute('aria-checked', 'true');
  await expect(trees.nth(0)).toContainText('main');
  await expect(trees.nth(1)).toContainText('feature/x');
  await expect(trees.nth(1)).toContainText('/repo-worktrees/feat');
  await expect(trees.nth(2)).toContainText(/detached|leválasztott/i);
  await trees.nth(1).click();
  await expect.poll(() => calls(page)).toEqual(['/repo-worktrees/feat']);
});

test('a repository with one checkout lists no worktrees', async ({ page }) => {
  await open(page);
  await chip(page).click();
  await expect(folderItem(page, 'other-folder')).toBeVisible();
  await expect(page.locator('.diff-folder-menu [data-action="worktree"]')).toHaveCount(0);
});

// The menu opens where it was asked for: under the chip, over the diff, on screen.
// It once had no style of its own and landed below the page, out of sight.
test('the folder menu opens under its chip, on screen @webkit', async ({ page }) => {
  await open(page, '&worktrees');
  await chip(page).click();
  const menu = page.locator('.diff-folder-menu');
  await expect(menu).toBeVisible();
  const style = await menu.evaluate((el) => {
    const css = getComputedStyle(el);
    return { position: css.position, zIndex: css.zIndex };
  });
  expect(style.position).toBe('fixed');
  // Over the diff. (Its colours are the app's theme, which this fixture lacks.)
  expect(Number(style.zIndex)).toBeGreaterThanOrEqual(1000);
  const chipBox = await chip(page).boundingBox();
  const menuBox = await menu.boundingBox();
  const viewport = page.viewportSize();
  expect(Math.abs(menuBox.y - (chipBox.y + chipBox.height + 4))).toBeLessThan(2);
  expect(Math.abs(menuBox.x - chipBox.x)).toBeLessThan(2);
  expect(menuBox.y + menuBox.height).toBeLessThanOrEqual(viewport.height);
});

// More than one checkout is said on the chip itself, not only in its menu.
test('the chip says when the repository has more worktrees @webkit', async ({ page }) => {
  await open(page, '&worktrees');
  const count = chip(page).locator('[data-worktree-count]');
  await expect(count).toHaveText('3');
  await expect(count).toHaveAttribute('title', /3/);
});

test('one checkout: no worktree mark', async ({ page }) => {
  await open(page);
  await expect(chip(page)).toHaveText('repo');
  await expect(chip(page).locator('[data-worktree-count]')).toHaveCount(0);
});

// On a server the folder cannot be changed here yet: no mark points to a menu that
// does not open.
test('no worktree mark where the chip does not open', async ({ page }) => {
  await open(page, '&worktrees&server=box');
  await expect(chip(page)).toBeDisabled();
  await expect(chip(page).locator('[data-worktree-count]')).toHaveCount(0);
});
