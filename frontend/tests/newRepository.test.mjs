import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { safeRepoName, describeSetup } from '../src/lib/utils/newRepository.ts';

const en = JSON.parse(readFileSync(new URL('../src/lib/i18n/locales/en.json', import.meta.url), 'utf8'));

/** The English text, filled in the way the app's own t() fills it. */
function tr(key, params) {
  let text = en[key] ?? key;
  if (params) text = text.replace(/\{(\w+)\}/g, (_, name) => String(params[name] ?? ''));
  return text;
}

// The same rules as Go's safeRepoName: the dialog's default name is the one
// the backend would accept.
test('a folder name made into a GitHub name', () => {
  assert.equal(safeRepoName('új projekt'), 'uj-projekt');
  assert.equal(safeRepoName('  Árvíz tűrő!! '), 'Arviz-turo');
  assert.equal(safeRepoName('--x--'), 'x');
  assert.equal(safeRepoName(''), '');
  assert.equal(safeRepoName('my.repo_name-2'), 'my.repo_name-2');
  assert.equal(safeRepoName('..hidden..'), 'hidden');
  assert.equal(safeRepoName('Straße / ünnep 2.0'), 'Stra-e-unnep-2.0');
});

test('names GitHub takes, as the backend checks them', async () => {
  const { validGitHubName } = await import('../src/lib/utils/newRepository.ts');
  assert.equal(validGitHubName('izll'), true);
  assert.equal(validGitHubName('my.repo_name-2'), true);
  for (const bad of ['', '-x', '.x', '..', 'a/b', 'a b', 'x'.repeat(101)]) {
    assert.equal(validGitHubName(bad), false, bad);
  }
});

test('the folder a path ends in', async () => {
  const { folderNameOf } = await import('../src/lib/utils/newRepository.ts');
  assert.equal(folderNameOf('/home/me/új projekt/'), 'új projekt');
  assert.equal(folderNameOf('C:\\Users\\me\\proj'), 'proj');
  assert.equal(folderNameOf(''), '');
});

const done = (step) => ({ step, done: true, error: '' });

test('everything done is ok', () => {
  const result = describeSetup({ path: '/p', steps: [done('folder'), done('init'), done('commit')], remoteUrl: '' }, tr);
  assert.equal(result.ok, true);
  assert.equal(result.message, '');
});

test('a published repository says where it went', () => {
  const result = describeSetup({
    path: '/p', steps: [done('folder'), done('init'), done('commit'), done('publish'), done('push')],
    remoteUrl: 'https://github.com/izll/x',
  }, tr);
  assert.equal(result.ok, true);
  assert.match(result.message, /https:\/\/github\.com\/izll\/x/);
});

test('a commit that failed is named, in words', () => {
  const result = describeSetup({
    path: '/p',
    steps: [done('folder'), done('init'), { step: 'commit', done: false, error: 'error.gitIdentityMissing' }],
    remoteUrl: '',
  }, tr);
  assert.equal(result.ok, false);
  assert.match(result.message, /commit/i);
  assert.match(result.message, /name or email/);
  assert.doesNotMatch(result.message, /error\./, 'a key reached the user');
});

test('a failed push points to the branch badge', () => {
  const result = describeSetup({
    path: '/p',
    steps: [done('folder'), done('init'), done('commit'), done('publish'),
      { step: 'push', done: false, error: 'error.repoPushFailed|Permission denied (publickey).' }],
    remoteUrl: 'https://github.com/izll/x',
  }, tr);
  assert.equal(result.ok, false);
  assert.match(result.message, /Permission denied/);
  assert.match(result.message, /branch/i);
});

test('a failed publish points to Publish to GitHub… in the branch menu', () => {
  const result = describeSetup({
    path: '/p',
    steps: [done('init'), { step: 'publish', done: false, error: 'error.ghFailed|Name already exists' }],
    remoteUrl: '',
  }, tr);
  assert.equal(result.ok, false);
  assert.match(result.message, /Name already exists/);
  assert.ok(result.message.includes(en['publishRepo.menuItem']), result.message);
});

test('published without a commit says nothing was pushed yet', () => {
  const result = describeSetup({ path: '/p', steps: [done('init'), done('publish')], remoteUrl: 'https://github.com/izll/x' }, tr);
  assert.equal(result.ok, true);
  assert.equal(result.message.includes(en['repoSetup.nothingPushed']), true, result.message);
});

test('no steps at all is ok and silent', () => {
  assert.deepEqual(describeSetup({ path: '/p', steps: null, remoteUrl: '' }, tr), { ok: true, message: '' });
});

const dialogs = new URL('../src/lib/components/Dialogs/', import.meta.url);
const newSession = readFileSync(new URL('NewSessionDialog.svelte', dialogs), 'utf8');
const publish = readFileSync(new URL('PublishRepositoryDialog.svelte', dialogs), 'utf8');

// Setting up can take a minute (commit, gh, push). A server picked meanwhile
// must not turn the session into a server session in a folder that exists
// only on this computer.
test('the session is made with the server and worktree chosen at submit', () => {
  const beforeSetup = newSession.slice(0, newSession.indexOf('await App.SetUpRepository('));
  assert.match(beforeSetup, /const chosenServerId = serverId;/);
  assert.match(beforeSetup, /const worktree = canUseWorktree && useWorktree;/);
  assert.match(newSession, /createSession\(sessionName, sessionPath, agent, automaticYes, args, chosenServerId,\s*worktree\)/);
});

// Closed mid-way, the folder and the GitHub repository would be made and
// nobody told; the dialog stays until the answer is in.
test('neither dialog closes while it is creating or publishing', () => {
  assert.match(newSession, /<DialogCloseButton on:click=\{close\} disabled=\{settingUp\} \/>/);
  assert.match(newSession, /class="btn-cancel" on:click=\{close\} disabled=\{settingUp\}/);
  assert.match(newSession.slice(newSession.indexOf('function handleKeydown'), newSession.indexOf('function openTemplates')), /settingUp/);
  assert.match(publish, /<DialogCloseButton on:click=\{close\} disabled=\{publishing\} \/>/);
});
