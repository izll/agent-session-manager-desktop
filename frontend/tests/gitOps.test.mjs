import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const { switchRefusal, errorKey, errorDetail, localizeAgentStates } =
  await import('../src/lib/utils/gitOps.ts');

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8').replace(/\r\n/g, '\n');
const branchOps = read('../../git_branch_ops.go');
const badge = read('../src/lib/components/common/GitBranchBadge.svelte');
const history = read('../src/lib/components/Dialogs/GitHistoryDialog.svelte');
const stashDialog = read('../src/lib/components/Dialogs/StashDialog.svelte');

test('a switch refused for local changes gives its files', () => {
  assert.deepEqual(
    switchRefusal('error.gitSwitchLocalChanges|shared.txt, dir/b.txt'),
    ['shared.txt', 'dir/b.txt']);
  assert.deepEqual(switchRefusal('Error: error.gitSwitchLocalChanges|a.txt'), ['a.txt'],
    'Wails prefixes a rejected promise with "Error: "');
  assert.deepEqual(switchRefusal('error.gitSwitchLocalChanges|'), [],
    'git naming no file is still a local-changes refusal');
});

test('any other failure is not offered a stash', () => {
  assert.equal(switchRefusal('error.gitAgentWorking|Alpha › claude (busy)'), null);
  assert.equal(switchRefusal('error.gitOpFailed|fatal: something'), null);
  assert.equal(switchRefusal('error.gitMergeInProgress'), null);
  assert.equal(switchRefusal('could not read the session'), null);
  assert.equal(switchRefusal(''), null);
});

// The separator the backend joins the files with is the one read back here.
test('the backend joins the refused files the way switchRefusal splits them', () => {
  assert.match(branchOps, /error\.gitSwitchLocalChanges\|%s", keyDetail\(strings\.Join\(files, ", "\)\)/);
});

test('error keys and details are read past the Wails prefix', () => {
  assert.equal(errorKey('Error: error.gitBranchExists|feature'), 'error.gitBranchExists');
  assert.equal(errorDetail('Error: error.gitBranchExists|feature'), 'feature');
  assert.equal(errorKey('plain sentence'), '');
  assert.equal(errorDetail('error.gitMergeInProgress'), '');
});

test('the guard\'s states are put in the user\'s language, names left alone', () => {
  const words = { busy: 'dolgozik', waiting: 'vár' };
  assert.equal(
    localizeAgentStates('Error: error.gitAgentWorking|Alpha › claude (busy), B (busy) › x (waiting)', words),
    'error.gitAgentWorking|Alpha › claude (dolgozik), B (busy) › x (vár)');
  assert.equal(localizeAgentStates('error.gitAgentUnknown|A (busy) › b', words),
    'error.gitAgentUnknown|A (busy) › b', 'only the working refusal carries states');
});

test('every refusal is shown through the backend error translation', () => {
  for (const [name, source] of [['badge', badge], ['history', history], ['stash dialog', stashDialog]]) {
    assert.match(source, /describeGitOpError\(/, `${name} shows git operation errors untranslated`);
  }
});

// Dropping a stash is the one stash action that loses work: it asks first.
test('dropping a stash asks first', () => {
  const drop = stashDialog.slice(stashDialog.indexOf('function askDrop'));
  assert.ok(drop.indexOf('showDropConfirm = true') > 0);
  assert.ok(!/GitStashDrop/.test(drop.slice(0, drop.indexOf('}'))),
    'askDrop drops without asking');
  assert.match(stashDialog, /<ConfirmDialog[\s\S]*bind:show=\{showDropConfirm\}/);
});

test('the badge offers stash and switch only for a local-changes refusal', () => {
  assert.match(badge, /if \(!stashFirst && switchRefusal\(String\(e\)\) !== null\) refusedBranch = name;/,
    'the offer is not tied to the local-changes refusal');
  assert.match(badge, /\{#if refusedBranch === branch\.name\}[\s\S]*?switchTo\(branch\.name, true\)/,
    'no stash-and-switch on the refused row');
  assert.match(badge, /App\.GitSwitchBranch\([\s\S]*?name, stashFirst\)/);
});

// The menu's list was read for one tab; a click acts on that tab, not on
// whichever one is current by the time it lands.
test('the branch menu acts on the target its list was loaded for', () => {
  const body = (name) => {
    const start = badge.indexOf(`async function ${name}(`);
    assert.ok(start >= 0, `${name} is gone`);
    return badge.slice(start, badge.indexOf('\n  }\n', start));
  };
  for (const name of ['switchTo', 'createBranch']) {
    assert.ok(!/currentGitTarget\(\)/.test(body(name)), `${name} acts on the target at click time`);
    assert.match(body(name), /const target = menuTarget;/, `${name} does not act on the menu's target`);
  }
  assert.match(badge, /menuTarget = currentGitTarget\(\);[\s\S]*?loadBranches\(\)/,
    'the menu does not remember the target it was opened for');
  assert.match(badge, /listGitBranches\(target\)/);
});

// A stash is named by its position and its commit: the backend refuses when
// the position names another one by now.
test('stash actions send the commit listed with the reference', () => {
  for (const call of ['GitStashApply', 'GitStashPop', 'GitStashDrop']) {
    assert.match(stashDialog, new RegExp(`App\\.${call}\\([^)]*stash\\.ref, stash\\.hash\\)`),
      `${call} does not send the stash's commit`);
  }
});

// "Merge into main" sends main: the backend refuses if another branch is
// checked out by then.
test('a merge says which branch it was meant to go into', () => {
  const merge = history.slice(history.indexOf('function mergeBranch('));
  assert.match(merge, /const into = currentBranch;/);
  assert.match(merge.slice(0, merge.indexOf('\n  }\n')), /App\.GitMerge\([^)]*name, into\)/);
});
