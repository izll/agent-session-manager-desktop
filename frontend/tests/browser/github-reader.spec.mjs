import { test, expect } from '@playwright/test';

// Reading a repository's pull requests and issues, in a window of their own.
async function open(page, query = '') {
  await page.goto(`/tests/browser/github-fixture.html${query}`);
  await expect(page.locator('body')).toHaveAttribute('data-fixture-ready', 'true', { timeout: 30_000 });
}
const calls = (page, method) => page.evaluate((m) => window.githubFixture.calls().filter((c) => c.method === m).map((c) => c.args), method);
const rows = (page) => page.locator('[data-github-row]');

test('the tab\'s open pull requests are listed @webkit', async ({ page }) => {
  await open(page);
  await expect(page.locator('#github-title')).toContainText('izll/demo');
  await expect(page.locator('#github-title')).toContainText(/Pull requests|Pull requestek/);
  await expect(rows(page)).toHaveCount(2);
  await expect(rows(page).first()).toContainText('#12');
  await expect(rows(page).first()).toContainText('Fix the update');
  await expect(rows(page).first()).toContainText('muzsij');
  await expect(rows(page).nth(1)).toContainText(/Draft|Piszkozat/);
  expect(await calls(page, 'ListPullRequests')).toEqual([['izll/demo', 'open', '']]);
});

test('a pull request reads with its discussion, rendered and made safe @webkit', async ({ page }) => {
  await open(page);
  await rows(page).first().click();
  const detail = page.locator('[data-github-detail]');
  await expect(detail.locator('h2', { hasText: 'What' })).toBeVisible();
  await expect(detail).toContainText('Looks good');
  await expect(detail).toContainText('Thanks!');
  // The verdict in the header, and the reviewer's own in the discussion.
  await expect(detail.locator('.discussion [data-review-state="APPROVED"]')).toHaveCount(1);
  expect(await page.evaluate(() => window.pwned)).toBeUndefined();
  await expect(detail.locator('[onerror]')).toHaveCount(0);
  // A link in it opens in the browser.
  await detail.getByRole('link', { name: 'the update' }).click();
  await expect.poll(() => page.evaluate(() => window.githubFixture.opened())).toContain('https://example.com/doc');
});

// An image map's area is a link the click handler would not see: none is left in.
test('an image map cannot take the window elsewhere @webkit', async ({ page }) => {
  await open(page);
  await rows(page).first().click();
  const image = page.locator('[data-github-detail] [data-imagemap]');
  await expect(image).toBeVisible();
  await expect(page.locator('[data-github-detail] area, [data-github-detail] map')).toHaveCount(0);
  await image.click();
  await page.waitForTimeout(300);
  expect(page.url()).toContain('/tests/browser/github-fixture.html');
});

test('its files, and each file\'s diff', async ({ page }) => {
  await open(page);
  await rows(page).first().click();
  await page.locator('[data-github-tab="files"]').click();
  await expect(page.locator('[data-github-file]')).toHaveCount(4);
  await page.locator('[data-github-file="docs/b.md"]').click();
  const diff = page.locator('[data-github-diff]');
  await expect(diff.locator('.add')).toHaveCount(2);
  await expect(diff).not.toContainText('new line');
  await page.locator('[data-github-file="a.go"]').click();
  await expect(diff.locator('.remove')).toHaveText('-old line');
  // A binary file has no patch to show.
  await page.locator('[data-github-file="logo.png"]').click();
  await expect(diff.locator('[data-github-no-patch]')).toBeVisible();
  expect((await calls(page, 'GetPullRequestFiles')).length).toBe(1);
});

test('a vast file is drawn only so far', async ({ page }) => {
  await open(page);
  await rows(page).first().click();
  await page.locator('[data-github-tab="files"]').click();
  await page.locator('[data-github-file="package-lock.json"]').click();
  const diff = page.locator('[data-github-diff]');
  await expect(diff.locator('[data-github-patch-cut]')).toBeVisible();
  expect(await diff.locator('pre > div').count()).toBeLessThan(5001);
});

test('the files are asked for once, however often the tab is switched', async ({ page }) => {
  await open(page, '?slowfiles');
  await rows(page).first().click();
  await page.locator('[data-github-tab="files"]').click();
  await page.locator('[data-github-tab="discussion"]').click();
  await page.locator('[data-github-tab="files"]').click();
  await expect(page.locator('[data-github-file]')).toHaveCount(4);
  expect((await calls(page, 'GetPullRequestFiles')).length).toBe(1);
});

// Switching away while a pull request loads leaves nothing stuck on "Loading".
test('a detail left behind does not hang', async ({ page }) => {
  await open(page, '?slowdetail');
  await rows(page).first().click();
  await page.locator('[data-github-state] .select-trigger').click();
  await page.locator('body > .select-dropdown').getByRole('button', { name: /^(Closed|Lezárt)$/ }).click();
  await page.waitForTimeout(900);
  await expect(page.locator('[data-github-detail]')).not.toContainText(/Loading|Betöltés/);
});

// Opened again on another tab before the first answer came: the late answer is dropped.
test('a late answer from the tab before is not shown', async ({ page }) => {
  await open(page, '?slowrepo');
  await page.evaluate(() => window.githubHost.reopen(1));
  await expect(page.locator('[data-github-error]')).toBeVisible();
  await page.waitForTimeout(1200);
  await expect(page.locator('#github-title')).not.toContainText('izll/demo');
  await expect(rows(page)).toHaveCount(0);
});

test('issues, filtered and searched', async ({ page }) => {
  await open(page, '?issues');
  await expect(page.locator('#github-title')).toContainText(/Issues|Issue-k/);
  await expect(rows(page)).toHaveCount(1);
  await rows(page).first().click();
  await expect(page.locator('[data-github-detail]')).toContainText('Can you send the log?');
  await page.locator('[data-github-state] .select-trigger').click();
  await page.locator('body > .select-dropdown').getByRole('button', { name: /^(Closed|Lezárt)$/ }).click();
  const search = page.locator('[data-github-search]');
  await search.fill('crash');
  await search.press('Enter');
  await expect.poll(() => calls(page, 'ListIssues')).toContainEqual(['izll/demo', 'closed', 'crash']);
});

test('opens in the browser', async ({ page }) => {
  await open(page);
  await rows(page).first().click();
  await page.locator('[data-github-open]').click();
  await expect.poll(() => page.evaluate(() => window.githubFixture.opened())).toContain('https://github.com/izll/demo/pull/12');
});

test('without a repository, or without gh, it says why', async ({ page }) => {
  await open(page, '?norepo');
  await expect(page.locator('[data-github-error]')).toContainText(/origin/);
  await open(page, '?ghmissing');
  await expect(page.locator('[data-github-error]')).toContainText(/gh/);
});

test('Escape closes it, right away', async ({ page }) => {
  await open(page);
  await expect(page.locator('[data-github-dialog]')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.locator('[data-github-dialog]')).toHaveCount(0);
});

// The list shows what the count beside its button counts: your own, if Settings say
// so; and can be turned to all, your own, or the reviews asked of you.
test('the list opens on what is counted, and can be narrowed', async ({ page }) => {
  await open(page);
  await expect(page.locator('[data-github-scope="all"]')).toHaveAttribute('aria-pressed', 'true');
  expect((await calls(page, 'ListPullRequests')).at(-1)).toEqual(['izll/demo', 'open', '']);

  await open(page, '?prMine');
  await expect(page.locator('[data-github-scope="mine"]')).toHaveAttribute('aria-pressed', 'true');
  await expect.poll(async () => (await calls(page, 'ListPullRequests')).at(-1)).toEqual(['izll/demo', 'open', 'author:@me']);
  await page.locator('[data-github-scope="reviews"]').click();
  await expect.poll(async () => (await calls(page, 'ListPullRequests')).at(-1)).toEqual(['izll/demo', 'open', 'review-requested:@me']);
  // A search of one's own goes with it.
  const search = page.locator('[data-github-search]');
  await search.fill('fix');
  await search.press('Enter');
  await expect.poll(async () => (await calls(page, 'ListPullRequests')).at(-1)).toEqual(['izll/demo', 'open', 'fix review-requested:@me']);
  await page.locator('[data-github-scope="all"]').click();
  await expect.poll(async () => (await calls(page, 'ListPullRequests')).at(-1)).toEqual(['izll/demo', 'open', 'fix']);
});

test('issues: all, or assigned to you', async ({ page }) => {
  await open(page, '?issues&issueMine');
  await expect(page.locator('[data-github-scope="mine"]')).toHaveAttribute('aria-pressed', 'true');
  await expect(page.locator('[data-github-scope="reviews"]')).toHaveCount(0);
  await expect.poll(async () => (await calls(page, 'ListIssues')).at(-1)).toEqual(['izll/demo', 'open', 'assignee:@me']);
});

// One repository counted otherwise than the rest: the one you own, in full.
test('a repository can count otherwise, and its list opens so', async ({ page }) => {
  await open(page, '?issues&issueMine&repoIssues=all');
  const counting = page.locator('[data-github-repo-count]');
  await expect(counting.locator('.select-value')).toHaveText(/^(All open|Összes nyitott)$/);
  await expect(page.locator('[data-github-scope="all"]')).toHaveAttribute('aria-pressed', 'true');
  await expect.poll(async () => (await calls(page, 'ListIssues')).at(-1)).toEqual(['izll/demo', 'open', '']);

  await counting.locator('.select-trigger').click();
  await page.locator('body > .select-dropdown').getByRole('button', { name: /^(Assigned to me|Hozzám rendelt)$/ }).click();
  await expect.poll(() => page.evaluate(() => window.githubSettings().githubRepoCounts['izll/demo'])).toEqual({ issues: 'mine' });
  await expect(page.locator('[data-github-scope="mine"]')).toHaveAttribute('aria-pressed', 'true');
  await expect.poll(async () => (await calls(page, 'ListIssues')).at(-1)).toEqual(['izll/demo', 'open', 'assignee:@me']);

  // Back to the setting for every repository: its own choice is gone.
  await counting.locator('.select-trigger').click();
  await page.locator('body > .select-dropdown').getByRole('button', { name: /^(As in Settings|Ahogy a Beállításokban)/ }).click();
  await expect.poll(() => page.evaluate(() => window.githubSettings().githubRepoCounts['izll/demo'])).toBeUndefined();
});

// Several repositories near the tab — the ones right under its folder: the reader can
// be turned to any of them, the diff's own first.
test('the reader can be turned to another repository near the tab @webkit', async ({ page }) => {
  await open(page, '?choices');
  const select = page.locator('[data-github-repo-select]');
  await expect(select.locator('.select-value')).toContainText('izll/demo');
  await select.locator('.select-trigger').click();
  await page.locator('body > .select-dropdown').getByRole('button', { name: /izll\/second/ }).click();
  await expect.poll(async () => (await calls(page, 'ListPullRequests')).at(-1)?.[0]).toBe('izll/second');
  await expect(page.locator('#github-title')).toContainText('izll/second');
});

test('with no repository of its own, the first one near it is read', async ({ page }) => {
  await open(page, '?norepo&choices');
  await expect(page.locator('[data-github-error]')).toHaveCount(0);
  await expect.poll(async () => (await calls(page, 'ListPullRequests')).at(-1)?.[0]).toBe('izll/second');
});

test('one repository: nothing to choose', async ({ page }) => {
  await open(page);
  await expect(rows(page)).toHaveCount(2);
  await expect(page.locator('[data-github-repo-select]')).toHaveCount(0);
});

// Another folder chosen for the diff: the reader reads its repository.
test('a folder chosen for the diff turns the reader too', async ({ page }) => {
  await open(page, '?moving');
  await expect.poll(async () => (await calls(page, 'ListPullRequests')).at(-1)?.[0]).toBe('izll/demo');
  await page.evaluate(() => window.githubFixture.moveDiff());
  await expect.poll(async () => (await calls(page, 'ListPullRequests')).at(-1)?.[0]).toBe('izll/moved');
});

// The list does not wait for the look under the tab's folder.
test('the list comes before the repositories near it', async ({ page }) => {
  await open(page, '?slowchoices&choices');
  await expect(rows(page)).toHaveCount(2, { timeout: 1500 });
  await expect(page.locator('[data-github-repo-select]')).toBeVisible({ timeout: 6000 });
});

// The diff's folder not on GitHub, others near it: they are read, and it is said why.
test('why another repository is shown is said', async ({ page }) => {
  await open(page, '?gitlab&choices&norepo');
  await expect(page.locator('[data-github-note]')).toContainText('gitlab.com');
  await expect.poll(async () => (await calls(page, 'ListPullRequests')).at(-1)?.[0]).toBe('izll/second');
});
