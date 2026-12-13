import { test } from 'node:test';
import assert from 'node:assert/strict';
import { groupByRemote } from '../src/lib/utils/remoteBranches.ts';

const branch = (remote, name) => ({ remote, name: `${remote}/${name}`, hash: 'abc1234', committed: '' });

// The list comes newest first across all remotes; the dialog shows it per
// remote, each remote where its newest branch put it, the branches' order kept.
test('remote branches are grouped by remote in first-seen order', () => {
  const list = [
    branch('origin', 'feature'),
    branch('upstream', 'main'),
    branch('origin', 'main'),
    branch('upstream', 'release'),
  ];
  assert.deepEqual(groupByRemote(list), [
    { remote: 'origin', branches: [list[0], list[2]] },
    { remote: 'upstream', branches: [list[1], list[3]] },
  ]);
});

test('no remote branches make no groups', () => {
  assert.deepEqual(groupByRemote([]), []);
  assert.deepEqual(groupByRemote(null), []);
});

// A row shows the branch without its remote, which the heading above it names.
test('a remote branch is shown without its remote', async () => {
  const { branchWithoutRemote } = await import('../src/lib/utils/remoteBranches.ts');
  assert.equal(branchWithoutRemote(branch('origin', 'feature/x')), 'feature/x');
  assert.equal(branchWithoutRemote(branch('team/main', 'dev')), 'dev');
  assert.equal(branchWithoutRemote({ remote: 'gone', name: 'other/x' }), 'other/x');
});
