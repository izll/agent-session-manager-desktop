import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const { defaultTicks, canCommit, tickedFiles, commitPaths } =
  await import('../src/lib/utils/commitSelection.ts');

const diff = readFileSync(
  new URL('../src/lib/components/MainPanel/Diff.svelte', import.meta.url), 'utf8');
const en = JSON.parse(readFileSync(
  new URL('../src/lib/i18n/locales/en.json', import.meta.url), 'utf8'));

const files = [{ path: 'a.txt' }, { path: 'dir/b.txt' }, { path: 'c.txt' }];

test('every file is ticked to begin with', () => {
  assert.deepEqual([...defaultTicks(files)].sort(), ['a.txt', 'c.txt', 'dir/b.txt']);
  assert.equal(defaultTicks([]).size, 0);
});

test('a commit needs a message and a ticked file', () => {
  const ticked = new Set(['a.txt']);
  assert.equal(canCommit('fix the thing', ticked, false, 0), true);
  assert.equal(canCommit('', ticked, false, 0), false);
  assert.equal(canCommit('   \n\t', ticked, false, 0), false, 'blank is empty');
  assert.equal(canCommit('fix', new Set(), false, 0), false, 'nothing ticked');
});

test('a merge is committed whole, once nothing is conflicted', () => {
  // The ticks are not shown during a merge; none ticked does not matter.
  assert.equal(canCommit('merge it', new Set(), true, 0), true);
  assert.equal(canCommit('merge it', new Set(['a.txt']), true, 2), false, 'still conflicted');
  assert.equal(canCommit('', new Set(), true, 0), false, 'still needs a message');
});

test('the ticks follow the list: a new file is ticked, an unticked one stays unticked', () => {
  const unticked = new Set(['c.txt']);
  const later = [...files, { path: 'new.txt' }];
  assert.deepEqual([...tickedFiles(later, unticked)].sort(), ['a.txt', 'dir/b.txt', 'new.txt']);
  // A file gone from the list is gone from the ticks too.
  assert.deepEqual([...tickedFiles([{ path: 'a.txt' }], unticked)], ['a.txt']);
});

test('a renamed file brings its old path, so the commit holds the whole move', () => {
  const list = [
    { path: 'new-name.txt', oldPath: 'old-name.txt', status: 'renamed' },
    { path: 'a.txt', oldPath: '' },
    { path: 'skip.txt' },
  ];
  assert.deepEqual(commitPaths(list, new Set(['new-name.txt', 'a.txt'])),
    ['new-name.txt', 'old-name.txt', 'a.txt']);
});

test('the Diff view wires the commit box to these rules', () => {
  assert.match(diff, /canCommit\(/);
  assert.match(diff, /App\.GitCommit\(/);
  assert.match(diff, /App\.GetGitCommitState\(/);
  // A push that could not happen opens the push/pull panel.
  assert.match(diff, /<GitSyncPanel/);
  for (const key of ['diff.commit.commit', 'diff.commit.commitAndPush', 'diff.commit.commitMerge',
    'diff.commit.message', 'diff.commit.notPushed']) {
    assert.ok(en[key], `${key} has no English text`);
    assert.ok(diff.includes(`'${key}'`), `${key} is not used by the Diff view`);
  }
});

// Not knowing whether a merge is in progress is not "no merge": the box does
// not commit on a guess, and says why.
test('the commit box waits for the merge state and sends the mode it showed', () => {
  assert.match(diff, /App\.GitCommit\([\s\S]*?commitMessage, paths, merge, push\)/,
    'the mode shown is not sent');
  assert.match(diff, /\$: commitReady = !committing && commitState !== null && canCommit\(/,
    'Commit is offered without knowing the merge state');
  assert.match(diff, /commitStateError = describeBackendError\(e\)/);
  assert.ok(diff.includes("'diff.commit.stateUnknown'"), 'the reason is not shown');
  assert.ok(en['diff.commit.stateUnknown'], 'diff.commit.stateUnknown has no English text');
});
