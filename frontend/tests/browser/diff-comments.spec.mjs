import { test, expect } from '@playwright/test';

// Comments written on the diff's lines, sent to the tab's agent as one review.
async function open(page, query = '') {
  await page.goto(`/tests/browser/diff-find-fixture.html?component=diff&file=modified.txt${query}`);
  await expect(page.locator('body')).toHaveAttribute('data-fixture-ready', 'true', { timeout: 30_000 });
  await expect(page.locator('.selected-name')).toHaveText('modified.txt', { timeout: 15_000 });
}
const prompts = (page) => page.evaluate(() => window.diffHidden.prompts());

async function comment(page, line, text) {
  await line.hover();
  await line.locator('[data-comment-add]').click();
  await page.locator('[data-comment-input]').fill(text);
  await page.locator('[data-comment-save]').click();
}

// The whole-file view, the default: the editor and the comments stand above the list.
test('comments on lines go to the agent as one message @webkit', async ({ page }) => {
  await page.addInitScript(() => { try { localStorage.clear(); } catch { /* none */ } });
  await open(page);
  await expect(page.locator('.diff-lines.whole-file')).toBeVisible();
  await comment(page, page.locator('.diff-line.add').first(), 'Handle it here.');
  await comment(page, page.locator('.diff-line.remove').first(), 'Why was this removed?');
  await expect(page.locator('[data-diff-comment]')).toHaveCount(2);
  await expect(page.locator('[data-comment-mark]')).toHaveCount(2);
  const send = page.locator('[data-comments-send]');
  await expect(send).toContainText('2');

  await send.click();
  await expect.poll(async () => (await prompts(page)).length).toBe(1);
  const [sessionId, windowIdx, text, project] = (await prompts(page))[0];
  expect([sessionId, windowIdx, project]).toEqual(['s', 0, 'p']);
  expect(text).toContain('modified.txt:6\n> new needle 5\nHandle it here.');
  expect(text).toContain('modified.txt:6 (removed line)\n> old needle 5\nWhy was this removed?');
  // Sent: gone.
  await expect(page.locator('[data-diff-comment]')).toHaveCount(0);
  await expect(send).toHaveCount(0);
});

// The hunk view: the comment stands under its line.
test('a comment not sent yet is kept, and can be removed', async ({ page }) => {
  await page.addInitScript(() => {
    if (!sessionStorage.getItem('cleared')) { localStorage.clear(); sessionStorage.setItem('cleared', '1'); }
  });
  await open(page, '&view=hunks');
  await expect(page.locator('.diff-lines.whole-file')).toHaveCount(0);
  await comment(page, page.locator('.diff-line.add').first(), 'Keep me.');
  await page.reload();
  await expect(page.locator('body')).toHaveAttribute('data-fixture-ready', 'true', { timeout: 30_000 });
  await expect(page.locator('.selected-name')).toHaveText('modified.txt', { timeout: 15_000 });
  const kept = page.locator('.hunk [data-diff-comment]');
  await expect(kept).toContainText('Keep me.');
  await kept.locator('[data-comment-delete]').click();
  await expect(page.locator('[data-diff-comment]')).toHaveCount(0);
});
