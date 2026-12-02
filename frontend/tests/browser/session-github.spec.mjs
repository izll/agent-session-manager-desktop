import { test, expect } from '@playwright/test';

// The open pull requests and issues in the session list: per session, off by
// default; in each tab's row, or summed up in the session's own.
async function open(page, query = '') {
  await page.goto(`/tests/browser/session-github-fixture.html${query}`);
  await expect(page.locator('body')).toHaveAttribute('data-fixture-ready', 'true', { timeout: 30_000 });
}
const item = (page, id) => page.locator(`[data-session-id="${id}"]`).first();
const calls = (page) => page.evaluate(() => window.sessionGitHubFixture.calls());

test('in each tab\'s row, its own repository\'s', async ({ page }) => {
  await open(page);
  const session = item(page, 'tabs');
  const first = session.locator('[data-tab-row="0"]');
  await expect(first.locator('[data-github-badge="prs"]')).toHaveText('2');
  await expect(first.locator('[data-github-badge="issues"]')).toHaveText('5');
  // A tab with no status text still gets its row for the counts.
  const second = session.locator('[data-tab-row="1"]');
  await expect(second.locator('[data-github-badge="prs"]')).toHaveText('1');
  await expect(second.locator('[data-github-badge="issues"]')).toHaveText('0');
  await expect(session.locator('.session-main [data-github-badge]')).toHaveCount(0);
});

test('summed up in the session\'s row, each repository once', async ({ page }) => {
  await open(page);
  const session = item(page, 'sum');
  await expect(session.locator('.session-main [data-github-badge="prs"]')).toHaveText('3');
  await expect(session.locator('.session-main [data-github-badge="issues"]')).toHaveText('5');
  await expect(session.locator('[data-tab-row] [data-github-badge]')).toHaveCount(0);
});

// Stopped, a session has no tab rows: the sum stands in the session's own.
test('a stopped session shows them in its own row', async ({ page }) => {
  await open(page);
  await expect(item(page, 'stopped').locator('.session-main [data-github-badge="prs"]')).toHaveText('3');
});

test('off by default, and nothing is asked for it', async ({ page }) => {
  await open(page);
  await expect(item(page, 'tabs').locator('[data-github-badge]').first()).toBeVisible();
  await expect(item(page, 'off').locator('[data-github-badge]')).toHaveCount(0);
  expect((await calls(page)).filter((c) => c[0] === 'GitHubReposOfSession').map((c) => c[1])).not.toContain('off');
  // One count per repository, however many sessions show it.
  const counted = (await calls(page)).filter((c) => c[0] === 'GitHubOpenCounts').map((c) => c[1]);
  expect(counted.filter((r) => r === 'a/x').length).toBeLessThanOrEqual(1);
});

test('the counts turned off in Settings hide them here too', async ({ page }) => {
  await open(page, '?hidden');
  await expect(item(page, 'tabs').locator('[data-tab-row="0"]')).toBeVisible();
  await expect(page.locator('[data-github-badge]')).toHaveCount(0);
  // Nor is anything asked for them.
  expect((await calls(page)).filter((c) => c[0] === 'GitHubReposOfSession')).toEqual([]);
});

test('set from the session\'s menu', async ({ page }) => {
  await open(page);
  await item(page, 'off').click({ button: 'right' });
  const menu = page.locator('body > .context-menu');
  // No choice of its own: it follows Settings.
  await expect(menu.locator('[data-github-counts="default"]')).toHaveAttribute('aria-checked', 'true');
  await expect(menu.locator('[data-github-counts="off"]')).toHaveAttribute('aria-checked', 'false');
  await menu.locator('[data-github-counts="off"]').click();
  await expect.poll(async () => (await calls(page)).filter((c) => c[0] === 'SetSessionGitHubCounts'))
    .toEqual([['SetSessionGitHubCounts', 'off', 'off', 'project-a']]);
});

// Before the favourite's star, as asked.
test('the counts stand before the star', async ({ page }) => {
  await open(page);
  const badges = item(page, 'sum').locator('.session-main .badges');
  await expect(badges.locator('.badge.favorite')).toBeVisible();
  const order = await badges.evaluate((el) => [...el.querySelectorAll('[data-github-badge="prs"], .badge.favorite')]
    .map((node) => (node.matches('.badge.favorite') ? 'star' : 'counts')));
  expect(order).toEqual(['counts', 'star']);
});

// Set in Settings for every session that does not choose; one can still say no.
test('the setting for every session, and a session\'s own no', async ({ page }) => {
  await open(page, '?global=tabs');
  const following = item(page, 'off');
  await expect(following.locator('[data-tab-row="0"] [data-github-badge="prs"]')).toHaveText('2');
  await expect(item(page, 'optout').locator('[data-github-badge]')).toHaveCount(0);
  expect((await calls(page)).filter((c) => c[0] === 'GitHubReposOfSession').map((c) => c[1])).not.toContain('optout');

  await open(page, '?global=session');
  await expect(item(page, 'off').locator('.session-main [data-github-badge="issues"]')).toHaveText('5');
  // Its own choice wins over the setting.
  await expect(item(page, 'tabs').locator('[data-tab-row="0"] [data-github-badge="prs"]')).toHaveText('2');
});

test('the menu says what Settings choose', async ({ page }) => {
  await open(page, '?global=session');
  await item(page, 'off').click({ button: 'right' });
  await expect(page.locator('body > .context-menu [data-github-counts="default"]'))
    .toContainText(/Summed up in the session's row|Összeadva a munkamenet sorában/);
});

// Changed in Settings while the list is open: the sessions that follow it take it up.
test('a change of the setting reaches the sessions at once', async ({ page }) => {
  await open(page);
  await expect(item(page, 'off').locator('[data-github-badge]')).toHaveCount(0);
  await page.evaluate(() => window.sessionGitHubFixture.setGlobal('session'));
  await expect(item(page, 'off').locator('.session-main [data-github-badge="prs"]')).toHaveText('2');
  await page.evaluate(() => window.sessionGitHubFixture.setGlobal(''));
  await expect(item(page, 'off').locator('[data-github-badge]')).toHaveCount(0);
});

// Open issues stand out — above zero, and unless asked not to.
test('open issues are highlighted, none are not', async ({ page }) => {
  await open(page);
  const tabs = item(page, 'tabs');
  await expect(tabs.locator('[data-tab-row="0"] [data-github-badge="issues"]')).toHaveAttribute('data-highlight', 'true');
  await expect(tabs.locator('[data-tab-row="1"] [data-github-badge="issues"]')).not.toHaveAttribute('data-highlight', 'true');
  await expect(tabs.locator('[data-tab-row="0"] [data-github-badge="prs"]')).not.toHaveAttribute('data-highlight', 'true');
  await expect(item(page, 'sum').locator('.session-main [data-github-badge="issues"]')).toHaveAttribute('data-highlight', 'true');

  await open(page, '?plain');
  await expect(item(page, 'tabs').locator('[data-tab-row="0"] [data-github-badge="issues"]')).toHaveText('5');
  await expect(page.locator('[data-github-badge][data-highlight="true"]')).toHaveCount(0);
});

// A tab row hidden by its own switch has no place for counts: they go to the session's.
test('a hidden tab row\'s counts stand in the session\'s row', async ({ page }) => {
  await open(page);
  const session = item(page, 'hiddentab');
  await expect(session.locator('[data-tab-row="0"] [data-github-badge="prs"]')).toHaveText('2');
  await expect(session.locator('.session-main [data-github-badge="prs"]')).toHaveText('1');
  await expect(session.locator('.session-main [data-github-badge="issues"]')).toHaveText('0');
  await expect(item(page, 'hiddensingle').locator('.session-main [data-github-badge="issues"]')).toHaveText('5');
});

// A session whose tabs could not be read yet (its server not answering) is asked
// again within a minute, not after the five-minute round.
test('a repository not found yet is looked for again soon', async ({ page }) => {
  await page.clock.install();
  await open(page, '?late');
  await expect(item(page, 'tabs').locator('[data-github-badge]')).toHaveCount(0);
  await page.clock.runFor(61_000);
  await page.evaluate(() => window.sessionGitHubFixture.touch());
  await expect(item(page, 'tabs').locator('[data-tab-row="0"] [data-github-badge="prs"]')).toHaveText('2');
});

// What Settings count shows here too; the reviews asked of you stand beside them.
test('your own counts and the reviews asked of you, in the session list', async ({ page }) => {
  await open(page, '?mine');
  const row = item(page, 'tabs').locator('[data-tab-row="0"]');
  await expect(row.locator('[data-github-badge="prs"]')).toHaveText('1');
  await expect(row.locator('[data-github-badge="issues"]')).toHaveText('4');
  await expect(row.locator('[data-github-badge="reviews"]')).toHaveText('1');
  // None asked in that repository: no review mark.
  await expect(item(page, 'tabs').locator('[data-tab-row="1"] [data-github-badge="reviews"]')).toHaveCount(0);
  // Summed up in the session's own row.
  await expect(item(page, 'sum').locator('.session-main [data-github-badge="reviews"]')).toHaveText('1');
});

// The repository is the one the diff shows: choosing another folder for it reads again.
test('a folder chosen for the diff is read again', async ({ page }) => {
  await open(page);
  await expect(item(page, 'tabs').locator('[data-tab-row="0"] [data-github-badge="prs"]')).toHaveText('2');
  const asked = async () => (await calls(page)).filter((c) => c[0] === 'GitHubReposOfSession' && c[1] === 'tabs').length;
  const before = await asked();
  await page.evaluate(() => window.sessionGitHubFixture.setDiffDir('tabs', '/fixture/tabs/inner'));
  await expect.poll(asked).toBe(before + 1);
});

// Each repository by its own choice: yours in full, the others your own.
test('each repository counts as it chooses, in tab rows and summed up', async ({ page }) => {
  await open(page, '?mine&owned');
  const tabs = item(page, 'tabs');
  await expect(tabs.locator('[data-tab-row="0"] [data-github-badge="prs"]')).toHaveText('2');
  await expect(tabs.locator('[data-tab-row="0"] [data-github-badge="issues"]')).toHaveText('5');
  await expect(tabs.locator('[data-tab-row="1"] [data-github-badge="prs"]')).toHaveText('0');
  // a/x in full (2 + 5), a/y your own (0 + 0).
  await expect(item(page, 'sum').locator('.session-main [data-github-badge="prs"]')).toHaveText('2');
  await expect(item(page, 'sum').locator('.session-main [data-github-badge="issues"]')).toHaveText('5');
});

test('a folder chosen for one tab\'s diff is read again', async ({ page }) => {
  await open(page);
  await expect(item(page, 'tabs').locator('[data-tab-row="0"] [data-github-badge="prs"]')).toHaveText('2');
  const asked = async () => (await calls(page)).filter((c) => c[0] === 'GitHubReposOfSession' && c[1] === 'tabs').length;
  const before = await asked();
  await page.evaluate(() => window.sessionGitHubFixture.setTabDiffDir('tabs', 1, '/fixture/tabs/other'));
  await expect.poll(asked).toBe(before + 1);
});
