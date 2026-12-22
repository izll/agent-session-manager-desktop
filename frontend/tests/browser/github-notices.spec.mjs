import { test, expect } from '@playwright/test';

// What the GitHub watcher told stays in sight: toasts that wait to be opened or
// closed, three at a time, and the header's bell with everything, unread counted.

async function open(page, query = '') {
  await page.goto(`/tests/browser/github-notices-fixture.html${query}`);
  await expect(page.locator('body')).toHaveAttribute('data-fixture-ready', 'true', { timeout: 15_000 });
}

const tell = (page, number, extra = {}) => page.evaluate(([n, e]) => window.noticesFixture.tell(n, e), [number, extra]);
const toasts = (page) => page.locator('.toast');
const bell = (page) => page.locator('[data-github-notices-bell]');
const unread = (page) => page.locator('[data-github-notices-unread]');

/** The toasts from the top, oldest first, without a gap or an overlap, the line under them. */
async function expectStacked(page, numbers) {
  const boxes = await page.locator('.toast, [data-github-toasts-more]').evaluateAll((all) =>
    all.map((el) => ({ text: el.textContent, top: el.getBoundingClientRect().top, bottom: el.getBoundingClientRect().bottom })));
  boxes.sort((a, b) => a.top - b.top);
  expect(boxes.map((box) => box.text.match(/#(\d+) /)?.[1] ?? 'more')).toEqual([...numbers.map(String), 'more']);
  expect(boxes[0].top).toBe(20);
  for (let i = 1; i < boxes.length; i++) {
    expect(boxes[i].top).toBeGreaterThanOrEqual(boxes[i - 1].bottom);
    expect(boxes[i].top - boxes[i - 1].top).toBe(64);
  }
}

test('the fourth toast is "+1 more", none goes by itself, and Close all clears them', async ({ page }) => {
  await page.clock.install();
  await open(page, '?watching');
  for (const n of [1, 2, 3, 4]) await tell(page, n);
  await expect(toasts(page)).toHaveCount(3);
  // The newest three are shown.
  await expect(toasts(page).filter({ hasText: '#1 ' })).toHaveCount(0);
  await expect(toasts(page).filter({ hasText: '#4 ' })).toHaveCount(1);
  await expect(page.locator('[data-github-toasts-more]')).toContainText('+1 more');
  await expectStacked(page, [2, 3, 4]);

  // A minute on, they are all still there.
  await page.clock.fastForward('01:00');
  await expect(toasts(page)).toHaveCount(3);
  await expect(page.locator('[data-github-toasts-more]')).toBeVisible();

  // One closed: the one waiting comes forward and the line goes.
  await toasts(page).filter({ hasText: '#4 ' }).locator('.toast-close').click();
  await expect(toasts(page)).toHaveCount(3);
  await expect(toasts(page).filter({ hasText: '#1 ' })).toHaveCount(1);
  await expect(page.locator('[data-github-toasts-more]')).toHaveCount(0);

  for (const n of [5, 6]) await tell(page, n);
  await expect(page.locator('[data-github-toasts-more]')).toContainText('+2 more');
  await expectStacked(page, [3, 5, 6]);
  await page.locator('[data-github-toasts-close-all]').click();
  await expect(toasts(page)).toHaveCount(0);
  await expect(page.locator('[data-github-toasts-more]')).toHaveCount(0);
  // Closing is not reading: the list still has them unread.
  await expect(unread(page)).toHaveText('6');
});

test('a toast\'s Open opens the item and marks its notice read', async ({ page }) => {
  await open(page, '?watching');
  await tell(page, 7);
  await toasts(page).getByRole('button', { name: 'Open' }).click();
  await expect(toasts(page)).toHaveCount(0);
  expect(await page.evaluate(() => window.noticesFixture.opened())).toEqual(['https://github.com/o/r/issues/7']);
  await expect.poll(() => page.evaluate(() => window.noticesFixture.calls())).toEqual([['MarkGitHubNotificationRead', 'n1']]);
  await expect(unread(page)).toHaveCount(0);
});

test('the bell is hidden with nothing watched and nothing unread', async ({ page }) => {
  await open(page);
  await expect(bell(page)).toHaveCount(0);
  await tell(page, 1);
  await expect(bell(page)).toBeVisible();
  await expect(unread(page)).toHaveText('1');
  await bell(page).click();
  await page.locator('[data-github-notices-mark-all]').click();
  // Read, and nothing watched: it goes again.
  await expect(bell(page)).toHaveCount(0);
});

test('the bell shows while a repository is watched, unread or not', async ({ page }) => {
  await open(page, '?watching');
  await expect(bell(page)).toBeVisible();
  await expect(unread(page)).toHaveCount(0);
  await bell(page).click();
  await expect(page.locator('[data-github-notices-panel]')).toContainText('Nothing yet');
});

test('the list is newest first, keeps "and N more", and a click opens and marks read', async ({ page }) => {
  await open(page, '?watching');
  await tell(page, 2);
  await tell(page, 9, { more: 3 });
  await expect(unread(page)).toHaveText('2');
  await bell(page).click();
  const rows = page.locator('[data-github-notice]');
  await expect(rows).toHaveCount(2);
  await expect(rows.nth(0)).toContainText('#9');
  await expect(rows.nth(0)).toContainText('3 more');
  await expect(rows.nth(0)).toContainText('5 minutes ago');
  await expect(rows.nth(1)).toContainText('#2');

  await rows.nth(1).click();
  await expect(page.locator('[data-github-notices-panel]')).toHaveCount(0);
  expect(await page.evaluate(() => window.noticesFixture.opened())).toEqual(['https://github.com/o/r/issues/2']);
  await expect(unread(page)).toHaveText('1');

  await bell(page).click();
  await page.locator('[data-github-notices-mark-all]').click();
  await expect(unread(page)).toHaveCount(0);
  await expect(page.locator('[data-github-notices-mark-all]')).toBeDisabled();
  expect(await page.evaluate(() => window.noticesFixture.calls())).toContainEqual(['MarkAllGitHubNotificationsRead']);
});
