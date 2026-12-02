import { test, expect } from '@playwright/test';

// The pull requests and the issues: two views of the view bar by default, or two
// buttons on its right; each with its open count, unless that is turned off.
async function open(page, query = '') {
  await page.goto(`/tests/browser/project-layout-fixture.html?dictation=0${query}`);
  await expect(page.locator('body')).toHaveAttribute('data-fixture-ready', 'true', { timeout: 30_000 });
}
const shownOrder = (page) => page.locator('.view-tabs-left [data-view]')
  .evaluateAll((tabs) => tabs.map((tab) => tab.getAttribute('data-view')));
const fixture = (page, name, ...args) =>
  page.evaluate(([n, a]) => window.projectLayoutFixture[n](...a), [name, args]);

test('in the view bar by default, after the diff, each with its count', async ({ page }) => {
  await open(page, '&github');
  await expect.poll(() => shownOrder(page)).toEqual(['terminal', 'notes', 'tasks', 'browser', 'diff', 'prs', 'issues']);
  await expect(page.locator('[data-view="prs"] [data-github-count]')).toHaveText('3');
  // None open is worth knowing too.
  await expect(page.locator('[data-view="issues"] [data-github-count]')).toHaveText('0');
  await expect(page.locator('.view-tabs-right [data-github-button]')).toHaveCount(0);
});

test('a view shows the list in the panel', async ({ page }) => {
  await open(page, '&github');
  await page.locator('[data-view="prs"]').click();
  await expect(page.locator('[data-view="prs"]')).toHaveClass(/active/);
  const reader = page.locator('.view-panel.active [data-github-reader="prs"]');
  await expect(reader.locator('[data-github-row]')).toHaveCount(1);
  await expect(page.locator('[data-github-dialog]')).toHaveCount(0);
});

test('on the right, two buttons open a window', async ({ page }) => {
  await open(page, '&github&githubPlacement=icons');
  await expect.poll(() => shownOrder(page)).toEqual(['terminal', 'notes', 'tasks', 'browser', 'diff']);
  await expect(page.locator('[data-github-button="prs"] [data-github-count]')).toHaveText('3');
  await expect(page.locator('[data-github-button="issues"] [data-github-count]')).toHaveText('0');
  await page.locator('[data-github-button="issues"]').click();
  await expect(page.locator('#github-title')).toContainText(/Issues|Issue-k/);
  await expect.poll(async () => (await fixture(page, 'githubCalls')).some((c) => c[0] === 'ListIssues')).toBe(true);
});

test('the counts can be turned off', async ({ page }) => {
  await open(page, '&github&githubHideCounts');
  await expect(page.locator('[data-view="prs"]')).toBeVisible();
  await expect(page.locator('[data-github-count]')).toHaveCount(0);
  expect((await fixture(page, 'githubCalls')).filter((c) => c[0] === 'GitHubOpenCounts')).toEqual([]);
});

test('when gh cannot count, the views are there without a number', async ({ page }) => {
  await open(page, '&github&githubCountsFail');
  await expect(page.locator('[data-view="issues"]')).toBeVisible();
  await expect(page.locator('[data-github-count]')).toHaveCount(0);
});

test('not on GitHub: neither views nor buttons', async ({ page }) => {
  await open(page, '&githubPlacement=icons');
  await expect.poll(() => shownOrder(page)).toEqual(['terminal', 'notes', 'tasks', 'browser', 'diff']);
  await expect(page.locator('[data-github-button]')).toHaveCount(0);
});

// Moved to the right while one of them is on screen: the terminal comes back.
test('moving them off the bar leaves no empty panel', async ({ page }) => {
  await open(page, '&github');
  await page.locator('[data-view="issues"]').click();
  await fixture(page, 'setSettings', { githubPlacement: 'icons' });
  await expect(page.locator('[data-view="terminal"]')).toHaveClass(/active/);
});

test('stepping through the views takes them in, only when they are shown', async ({ page }) => {
  await open(page, '&github');
  await page.locator('[data-view="diff"]').click();
  await page.keyboard.press('Control+Shift+PageDown');
  await expect(page.locator('[data-view="prs"]')).toHaveClass(/active/);
  await fixture(page, 'setSettings', { githubPlacement: 'icons' });
  await page.locator('[data-view="diff"]').click();
  await page.keyboard.press('Control+Shift+PageDown');
  await expect(page.locator('[data-view="terminal"]')).toHaveClass(/active/);
});

// The list just loaded and the number beside it agree: loading it counts afresh.
test('loading the list brings the count up to date', async ({ page }) => {
  await open(page, '&github');
  await expect(page.locator('[data-view="prs"] [data-github-count]')).toHaveText('3');
  await fixture(page, 'setOpenPullRequests', 4);
  await page.locator('[data-view="prs"]').click();
  await expect(page.locator('[data-view="prs"] [data-github-count]')).toHaveText('4');
  const fresh = (await fixture(page, 'githubCalls')).filter((c) => c[0] === 'GitHubOpenCounts' && c[2] === true);
  expect(fresh.length).toBeGreaterThan(0);

  // And so does its refresh button.
  await fixture(page, 'setOpenPullRequests', 5);
  // The layout fixture gives the panel no height, so the button is clicked as such.
  await page.locator('.view-panel.active [data-github-reader="prs"] .tool-btn').evaluate((button) => button.click());
  await expect(page.locator('[data-view="prs"] [data-github-count]')).toHaveText('5');
});

test('in the window too, the button\'s count follows the list', async ({ page }) => {
  await open(page, '&github&githubPlacement=icons');
  await expect(page.locator('[data-github-button="prs"] [data-github-count]')).toHaveText('3');
  await fixture(page, 'setOpenPullRequests', 7);
  await page.locator('[data-github-button="prs"]').click();
  await expect(page.locator('[data-github-button="prs"] [data-github-count]')).toHaveText('7');
});

test('with the counts off, a list loaded asks for none', async ({ page }) => {
  await open(page, '&github&githubHideCounts');
  await page.locator('[data-view="prs"]').click();
  await expect(page.locator('[data-github-row]')).toHaveCount(1);
  await page.waitForTimeout(300);
  expect((await fixture(page, 'githubCalls')).filter((c) => c[0] === 'GitHubOpenCounts')).toEqual([]);
});

test('beside the views and buttons, open issues stand out too', async ({ page }) => {
  await open(page, '&github&githubIssues=2');
  await expect(page.locator('[data-view="issues"] [data-github-count]')).toHaveAttribute('data-highlight', 'true');
  await expect(page.locator('[data-view="prs"] [data-github-count]')).not.toHaveAttribute('data-highlight', 'true');
  await open(page, '&github&githubIssues=2&githubPlacement=icons');
  await expect(page.locator('[data-github-button="issues"] [data-github-count]')).toHaveAttribute('data-highlight', 'true');
  await open(page, '&github');
  await expect(page.locator('[data-view="issues"] [data-github-count]')).not.toHaveAttribute('data-highlight', 'true');
});

// Your own pull requests and issues, if that is what Settings count; and the pull
// requests waiting for your review, beside the pull requests, when there are any.
test('your own, and the reviews asked of you', async ({ page }) => {
  await open(page, '&github&githubPrCount=mine&githubIssueCount=mine&githubIssues=4&githubReviews=2');
  await expect(page.locator('[data-view="prs"] [data-github-count]')).toHaveText('1');
  await expect(page.locator('[data-view="issues"] [data-github-count]')).toHaveText('0');
  await expect(page.locator('[data-view="prs"] [data-github-reviews]')).toHaveText(/2/);
  await open(page, '&github&githubReviews=2&githubPlacement=icons');
  await expect(page.locator('[data-github-button="prs"] [data-github-count]')).toHaveText('3');
  await expect(page.locator('[data-github-button="prs"] [data-github-reviews]')).toHaveText(/2/);
  // None asked, or hidden: no mark.
  await open(page, '&github');
  await expect(page.locator('[data-view="prs"] [data-github-count]')).toHaveText('3');
  await expect(page.locator('[data-github-reviews]')).toHaveCount(0);
  await open(page, '&github&githubReviews=2&githubHideReviews');
  await expect(page.locator('[data-view="prs"] [data-github-count]')).toHaveText('3');
  await expect(page.locator('[data-github-reviews]')).toHaveCount(0);
});

test('the count beside the view follows the repository\'s own choice', async ({ page }) => {
  await open(page, '&github&githubRepoPrs=mine');
  await expect(page.locator('[data-view="prs"] [data-github-count]')).toHaveText('1');
  await open(page, '&github&githubPrCount=mine&githubRepoPrs=all');
  await expect(page.locator('[data-view="prs"] [data-github-count]')).toHaveText('3');
});

// A folder of several repositories, none chosen: the views are there, with no number
// beside them — there is no one repository to count.
test('repositories under the tab\'s folder bring the views, without a count', async ({ page }) => {
  await open(page, '&githubNear');
  await expect.poll(() => shownOrder(page)).toEqual(['terminal', 'notes', 'tasks', 'browser', 'diff', 'prs', 'issues']);
  await expect(page.locator('[data-github-count]')).toHaveCount(0);
});
