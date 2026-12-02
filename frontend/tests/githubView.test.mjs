import { test } from 'node:test';
import assert from 'node:assert/strict';
import { capLines, relativeTime, safeLink } from '../src/lib/utils/githubView.ts';

// One file's patch can be a lockfile of tens of thousands of lines: only so many are drawn.
test('a patch is drawn up to a limit of lines', () => {
  assert.deepEqual(capLines([1, 2, 3], 3), { lines: [1, 2, 3], cut: false });
  assert.deepEqual(capLines([1, 2, 3], 2), { lines: [1, 2], cut: true });
  assert.deepEqual(capLines([], 2), { lines: [], cut: false });
});

test('when something happened, in words', () => {
  const now = new Date('2026-12-01T12:00:00Z');
  assert.equal(relativeTime('2026-12-01T11:59:30Z', now, 'en'), 'now');
  assert.equal(relativeTime('2026-12-01T09:00:00Z', now, 'en'), '3 hours ago');
  assert.equal(relativeTime('2026-11-29T12:00:00Z', now, 'en'), '2 days ago');
  assert.equal(relativeTime('2026-11-29T12:00:00Z', now, 'hu'), 'tegnapelőtt');
  assert.equal(relativeTime('not a date', now, 'en'), '');
});

// A link in a description opens in the browser — only a web one.
test('only web links are opened', () => {
  assert.equal(safeLink('https://github.com/a/b/pull/1'), 'https://github.com/a/b/pull/1');
  assert.equal(safeLink('http://example.com'), 'http://example.com/');
  assert.equal(safeLink('javascript:alert(1)'), null);
  assert.equal(safeLink('file:///etc/passwd'), null);
  assert.equal(safeLink('#section'), null);
});

test('where a session shows its counts', async () => {
  const { effectiveGitHubCounts } = await import('../src/lib/utils/githubView.ts');
  assert.equal(effectiveGitHubCounts(undefined, 'tabs'), 'tabs');
  assert.equal(effectiveGitHubCounts('', 'session'), 'session');
  assert.equal(effectiveGitHubCounts('', ''), '');
  assert.equal(effectiveGitHubCounts('off', 'tabs'), '');
  assert.equal(effectiveGitHubCounts('session', ''), 'session');
  assert.equal(effectiveGitHubCounts('tabs', 'session'), 'tabs');
});

// A GitHub patch has no file headers: a line is what its first character says.
test('a patch line is classified by its first character', async () => {
  const { parsePatch } = await import('../src/lib/utils/githubView.ts');
  const lines = parsePatch(['@@ -1,3 +1,3 @@', '-- a removed SQL comment', '--- a removed rule', '+++i', ' kept', '\\ No newline at end of file'].join('\n'));
  assert.deepEqual(lines.map((l) => l.type), ['header', 'remove', 'remove', 'add', 'context', 'meta']);
  assert.equal(lines[1].text, '-- a removed SQL comment');
});

// Which numbers show: every open one or the user's own, and the review requests.
test('the counts shown follow the settings', async () => {
  const { shownCounts } = await import('../src/lib/utils/githubView.ts');
  const raw = { pullRequests: 7, pullRequestsMine: 2, issues: 9, issuesMine: 3, reviewRequests: 1 };
  assert.deepEqual(shownCounts(raw, '', '', true), { pullRequests: 7, issues: 9, reviewRequests: 1 });
  assert.deepEqual(shownCounts(raw, 'mine', 'mine', true), { pullRequests: 2, issues: 3, reviewRequests: 1 });
  assert.deepEqual(shownCounts(raw, 'mine', '', false), { pullRequests: 7, issues: 3, reviewRequests: 0 });
  assert.equal(shownCounts(null, '', '', true), null);
  // An answer from before these existed counts its own as none.
  assert.deepEqual(shownCounts({ pullRequests: 1, issues: 2 }, 'mine', 'mine', true), { pullRequests: 0, issues: 0, reviewRequests: 0 });
});

// A repository's own choice wins over the setting for every repository.
test('a repository counts as its own choice says', async () => {
  const { repoCountModes, sessionShown } = await import('../src/lib/utils/githubView.ts');
  const settings = { githubIssueCount: 'mine', githubPrCount: '', githubRepoCounts: { 'me/owned': { issues: 'all', prs: 'mine' } } };
  assert.deepEqual(repoCountModes('me/owned', settings), { issues: '', prs: 'mine' });
  assert.deepEqual(repoCountModes('other/x', settings), { issues: 'mine', prs: '' });
  assert.deepEqual(repoCountModes('other/x', {}), { issues: '', prs: '' });

  // Summed up, each repository by its own choice, once.
  const counts = {
    'me/owned': { pullRequests: 5, pullRequestsMine: 1, issues: 8, issuesMine: 2, reviewRequests: 1 },
    'other/x': { pullRequests: 3, pullRequestsMine: 0, issues: 4, issuesMine: 1, reviewRequests: 0 },
  };
  assert.deepEqual(sessionShown({ 0: 'me/owned', 1: 'other/x', 2: 'other/x' }, counts, settings, true),
    { pullRequests: 1 + 3, issues: 8 + 1, reviewRequests: 1 });
  assert.equal(sessionShown({ 0: 'none/here' }, counts, settings, true), null);
});
