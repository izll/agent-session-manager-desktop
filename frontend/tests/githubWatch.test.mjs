import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  normalWatch, isWatched, watchLabel, toastText, readerKind, sameRepo, openRequestDue, GITHUB_OPEN_READER_TTL_MS,
  unreadCount, visibleToasts, MOST_TOASTS, noticeText, bellShown,
} from '../src/lib/utils/githubWatch.ts';

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8');
// A stand-in for $t: the key, and what was put into it.
const tr = (key, vars) => (vars ? `${key}${JSON.stringify(vars)}` : key);

test('a subscription keeps what there is: all or mine, and review requests on', () => {
  assert.deepEqual(normalWatch({ issues: 'all', prs: 'mine', reviews: true }), { issues: 'all', prs: 'mine', reviews: true });
  assert.deepEqual(normalWatch({ issues: 'bogus', prs: '', reviews: 'yes' }), {});
  assert.deepEqual(normalWatch(undefined), {});
  assert.deepEqual(normalWatch(null), {});
  assert.equal(isWatched({}), false);
  assert.equal(isWatched({ reviews: true }), true);
  assert.equal(isWatched({ issues: 'nonsense' }), false);
});

test('what a repository is watched for, in words', () => {
  assert.equal(watchLabel({}, tr), 'githubWatch.off');
  assert.equal(watchLabel({ issues: 'all' }, tr), 'githubWatch.labelIssues{"mode":"githubWatch.all"}');
  assert.equal(
    watchLabel({ issues: 'mine', prs: 'all', reviews: true }, tr),
    'githubWatch.labelIssues{"mode":"githubWatch.mine"} · githubWatch.labelPrs{"mode":"githubWatch.all"} · githubWatch.labelReviews',
  );
});

test('a toast says what came, where, and how many more', () => {
  const issue = { repo: 'o/r', kind: 'issue', number: 123, title: 'It breaks', url: 'https://github.com/o/r/issues/123', more: 0 };
  assert.equal(toastText(issue, tr), 'githubWatch.toastIssue{"number":123,"repo":"o/r","title":"It breaks"}');
  assert.equal(toastText({ ...issue, kind: 'pr' }, tr), 'githubWatch.toastPr{"number":123,"repo":"o/r","title":"It breaks"}');
  assert.equal(toastText({ ...issue, kind: 'review' }, tr), 'githubWatch.toastReview{"number":123,"repo":"o/r","title":"It breaks"}');
  assert.equal(toastText({ ...issue, more: 3 }, tr),
    'githubWatch.toastIssue{"number":123,"repo":"o/r","title":"It breaks"} githubWatch.toastMore{"count":3}');
  // After a long pause the look did not reach back far enough: the count is a floor.
  assert.equal(toastText({ ...issue, more: 295, moreAtLeast: true }, tr),
    'githubWatch.toastIssue{"number":123,"repo":"o/r","title":"It breaks"} githubWatch.toastMoreAtLeast{"count":295}');
});

test('which reader an item opens in, and one repository whatever its case', () => {
  assert.equal(readerKind('issue'), 'issues');
  assert.equal(readerKind('pr'), 'prs');
  assert.equal(readerKind('review'), 'prs');
  assert.equal(sameRepo('Owner/Name', 'owner/name'), true);
  assert.equal(sameRepo('owner/name', 'owner/other'), false);
  assert.equal(sameRepo('', ''), false);
});

test('the toast listens for new items and stops only its own listener when it goes', () => {
  const source = read('../src/lib/components/common/GitHubWatchToasts.svelte');
  // EventsOff would take every listener of the event away, not just this one's.
  assert.match(source, /(\w+)\s*=\s*EventsOn\('github:new-item'/);
  const name = source.match(/(\w+)\s*=\s*EventsOn\('github:new-item'/)[1];
  const destroy = source.slice(source.indexOf('onDestroy('));
  assert.match(destroy, new RegExp(`\\b${name}\\?\\.\\(\\)|\\b${name}\\(\\)`));
  assert.doesNotMatch(source, /EventsOff\(/);
  // Open, on github.com when no tab is of the repository, is the store's (openGitHubItem).
  assert.match(source, /openGitHubItem\(entry\.item\)/);
  assert.match(read('../src/App.svelte'), /<GitHubWatchToasts\b/);
});

test('every language says "N+ more"', () => {
  for (const lang of ['ar', 'cs', 'de', 'en', 'es', 'fr', 'hu', 'it', 'ja', 'ko', 'nl', 'pl', 'pt-br', 'ru', 'sv', 'th', 'tr', 'uk', 'vi', 'zh-cn']) {
    const messages = JSON.parse(read(`../src/lib/i18n/locales/${lang}.json`));
    assert.match(messages['githubWatch.toastMoreAtLeast'] ?? '', /\{count\}/, lang);
  }
});

test('a toast\'s Open is opened once, and not when it is old', () => {
  const request = { repo: 'O/R', kind: 'issues', number: 7, at: 1_000 };
  const due = (over = {}) => openRequestDue(request,
    { kind: 'issues', repo: 'o/r', loading: false, opened: null, now: 2_000, ...over });
  assert.equal(due(), true);
  assert.equal(due({ opened: request }), false);
  assert.equal(due({ kind: 'prs' }), false);
  assert.equal(due({ repo: 'o/other' }), false);
  assert.equal(due({ repo: '' }), false);
  assert.equal(due({ loading: true }), false);
  assert.equal(due({ now: 1_000 + GITHUB_OPEN_READER_TTL_MS + 1 }), false);
  assert.equal(openRequestDue(null, { kind: 'issues', repo: 'o/r', loading: false, opened: null, now: 0 }), false);

  // The reader says it opened it, and the panel lets go of it: a reader made again
  // later — the dialog reopened, the views shown again — does not open it again.
  const reader = read('../src/lib/components/MainPanel/GitHubReader.svelte');
  assert.match(reader, /openRequestDue\(openRequest,/);
  assert.match(reader, /dispatch\('opened', openRequest\)/);
  const dialog = read('../src/lib/components/Dialogs/GitHubDialog.svelte');
  assert.match(dialog, /<GitHubReader[^>]*\bon:opened\b/);
  const panel = read('../src/lib/components/MainPanel/MainPanel.svelte');
  const readers = panel.match(/<GitHubReader\b[^>]*>/g) ?? [];
  assert.equal(readers.length, 2);
  for (const tag of readers) assert.match(tag, /on:opened=\{githubOpened\}/);
  assert.match(panel, /<GitHubDialog\b[^>]*on:opened=\{githubOpened\}/s);
  assert.match(panel, /function githubOpened\([^)]*\)\s*\{[^}]*githubOpen = null/s);
});

test('the tab\'s bell sets the subscription of the repository it shows', () => {
  const panel = read('../src/lib/components/MainPanel/MainPanel.svelte');
  assert.match(panel, /<GitHubWatchButton[^>]*\brepo=\{githubRepo\}/);
  const settingsDialog = read('../src/lib/components/Dialogs/SettingsDialog.svelte');
  assert.match(settingsDialog, /<GitHubWatchControls\b/);
  assert.match(settingsDialog, /githubWatchUnavailable\(/);
  const store = read('../src/lib/stores/githubWatch.ts');
  assert.match(store, /App\.GitHubWatchStatus\(/);
});

test('a click sends only what it changes, then takes what is on disk', () => {
  // A whole watch built from this window's copy would undo another window's change.
  const controls = read('../src/lib/components/common/GitHubWatchControls.svelte');
  assert.match(controls, /setGitHubWatchField\(repo, row\.field, m\.value\)/);
  assert.match(controls, /setGitHubWatchField\(repo, 'reviews', ''\)/);
  assert.match(controls, /setGitHubWatchField\(repo, 'reviews', 'on'\)/);
  assert.doesNotMatch(controls, /setGitHubWatch\(/);
  const store = read('../src/lib/stores/githubWatch.ts');
  const field = store.slice(store.indexOf('export async function setGitHubWatchField'));
  assert.match(field, /App\.SetGitHubWatchField\(repo, field, value\)/);
  assert.match(field, /reloadGitHubWatches\(\)/);
  assert.match(store, /App\.GetGitHubWatches\(\)/);
});

test('"own items too" is kept beside something watched, and sent alone', () => {
  assert.deepEqual(normalWatch({ issues: 'all', own: true }), { issues: 'all', own: true });
  assert.deepEqual(normalWatch({ reviews: true, own: true }), { reviews: true, own: true });
  assert.deepEqual(normalWatch({ own: true }), {});
  assert.deepEqual(normalWatch({ issues: 'mine', own: 'yes' }), { issues: 'mine' });
  assert.equal(isWatched({ own: true }), false);
  const controls = read('../src/lib/components/common/GitHubWatchControls.svelte');
  assert.match(controls, /setGitHubWatchField\(repo, 'own', [^)]*\? 'on' : ''\)/);
  assert.match(controls, /\$t\('githubWatch\.own'\)/);
  assert.match(controls, /\$t\('githubWatch\.ownDesc'\)/);
  const store = read('../src/lib/stores/githubWatch.ts');
  assert.match(store, /field: 'issues' \| 'prs' \| 'reviews' \| 'own'/);
  for (const lang of ['ar', 'cs', 'de', 'en', 'es', 'fr', 'hu', 'it', 'ja', 'ko', 'nl', 'pl', 'pt-br', 'ru', 'sv', 'th', 'tr', 'uk', 'vi', 'zh-cn']) {
    const messages = JSON.parse(read(`../src/lib/i18n/locales/${lang}.json`));
    assert.ok(messages['githubWatch.own'], `${lang}: githubWatch.own`);
    assert.ok(messages['githubWatch.ownDesc'], `${lang}: githubWatch.ownDesc`);
  }
  const hu = JSON.parse(read('../src/lib/i18n/locales/hu.json'));
  assert.equal(hu['githubWatch.own'], 'Saját elemekről is');
});

const LANGS = ['ar', 'cs', 'de', 'en', 'es', 'fr', 'hu', 'it', 'ja', 'ko', 'nl', 'pl', 'pt-br', 'ru', 'sv', 'th', 'tr', 'uk', 'vi', 'zh-cn'];

test('the unread count is of the notices not yet read', () => {
  assert.equal(unreadCount([]), 0);
  assert.equal(unreadCount(undefined), 0);
  assert.equal(unreadCount([{ read: false }, { read: true }, { read: false }]), 2);
});

test('at most three toasts on screen, the rest as "+N more"', () => {
  assert.equal(MOST_TOASTS, 3);
  assert.deepEqual(visibleToasts([]), { shown: [], hidden: 0 });
  assert.deepEqual(visibleToasts([1, 2, 3]), { shown: [1, 2, 3], hidden: 0 });
  // The newest stay in sight; the older wait behind "+N more".
  assert.deepEqual(visibleToasts([1, 2, 3, 4]), { shown: [2, 3, 4], hidden: 1 });
  assert.deepEqual(visibleToasts([1, 2, 3, 4, 5, 6]), { shown: [4, 5, 6], hidden: 3 });
});

test('a listed notice says what its toast said, "and N more" too', () => {
  const notice = { id: 'a', repo: 'o/r', kind: 'issue', number: 9, title: 'Nine', url: '', more: 3, moreAtLeast: false, at: '', read: false };
  assert.equal(noticeText(notice, tr), 'githubWatch.toastIssue{"number":9,"repo":"o/r","title":"Nine"} githubWatch.toastMore{"count":3}');
  assert.equal(noticeText({ ...notice, more: 295, moreAtLeast: true }, tr),
    'githubWatch.toastIssue{"number":9,"repo":"o/r","title":"Nine"} githubWatch.toastMoreAtLeast{"count":295}');
});

test('the bell shows while something is watched or unread', () => {
  assert.equal(bellShown({}, []), false);
  assert.equal(bellShown(undefined, [{ read: true }]), false);
  assert.equal(bellShown({ 'o/r': { issues: 'all' } }, []), true);
  // A subscription that watches nothing is none.
  assert.equal(bellShown({ 'o/r': { own: true } }, []), false);
  assert.equal(bellShown({}, [{ read: true }, { read: false }]), true);
});

test('toasts stay until opened or closed, three at a time, all closed at once', () => {
  const source = read('../src/lib/components/common/GitHubWatchToasts.svelte');
  assert.doesNotMatch(source, /SHOWN_MS|duration=\{(?!0\})/);
  assert.match(source, /duration=\{0\}/);
  assert.match(source, /visibleToasts\(/);
  assert.match(source, /\$t\('githubWatch\.toastsMore', \{ count: /);
  assert.match(source, /\$t\('githubWatch\.closeAll'\)/);
  // Open is the shared path, and marks the notice read.
  assert.match(source, /openGitHubItem\(/);
  assert.match(source, /markGitHubNoticeRead\(/);
});

test('the header bell lists the notices and keeps up with them', () => {
  const app = read('../src/App.svelte');
  assert.match(app, /<GitHubNotificationsBell\b/);
  const bell = read('../src/lib/components/common/GitHubNotificationsBell.svelte');
  assert.match(bell, /(\w+)\s*=\s*EventsOn\('github:notices-changed'/);
  const name = bell.match(/(\w+)\s*=\s*EventsOn\('github:notices-changed'/)[1];
  const destroy = bell.slice(bell.indexOf('onDestroy('));
  assert.match(destroy, new RegExp(`\\b${name}\\?\\.\\(\\)|\\b${name}\\(\\)`));
  assert.doesNotMatch(bell, /EventsOff\(/);
  assert.match(bell, /reloadGitHubNotices\(/);
  assert.match(bell, /bellShown\(/);
  assert.match(bell, /unreadCount\(/);
  assert.match(bell, /noticeText\(/);
  assert.match(bell, /relativeTime\(/);
  assert.match(bell, /openGitHubItem\(/);
  assert.match(bell, /markGitHubNoticeRead\(/);
  assert.match(bell, /markAllGitHubNoticesRead\(/);
  const store = read('../src/lib/stores/githubWatch.ts');
  assert.match(store, /App\.ListGitHubNotifications\(\)/);
  assert.match(store, /App\.MarkGitHubNotificationRead\(/);
  assert.match(store, /App\.MarkAllGitHubNotificationsRead\(\)/);
  // The toast's Open and the list's click are one path.
  const open = store.slice(store.indexOf('export function openGitHubItem'));
  assert.match(open, /githubOpenRequest\.set\(/);
  assert.match(open, /BrowserOpenURL\(/);
});

test('every language has the list\'s and the toasts\' words', () => {
  for (const lang of LANGS) {
    const messages = JSON.parse(read(`../src/lib/i18n/locales/${lang}.json`));
    assert.match(messages['githubWatch.toastsMore'] ?? '', /\{count\}/, `${lang}: githubWatch.toastsMore`);
    assert.match(messages['githubNotices.unread'] ?? '', /\{count\}/, `${lang}: githubNotices.unread`);
    for (const key of ['githubWatch.closeAll', 'githubNotices.title', 'githubNotices.markAllRead', 'githubNotices.empty']) {
      assert.ok(messages[key], `${lang}: ${key}`);
    }
  }
});

// The generic "info" circle said nothing about what came; each kind has its own icon,
// the same in the toast and in the header's list.
test('a GitHub notification shows the icon of its kind', () => {
  const dir = new URL('../src/lib/components/common/', import.meta.url);
  const icon = readFileSync(new URL('GitHubKindIcon.svelte', dir), 'utf8');
  for (const kind of ['issue', 'pr', 'review']) assert.match(icon, new RegExp(`kind === '${kind}'`));
  const toast = readFileSync(new URL('Toast.svelte', dir), 'utf8');
  assert.match(toast, /<slot name="icon"/);
  for (const name of ['GitHubWatchToasts.svelte', 'GitHubNotificationsBell.svelte']) {
    assert.match(readFileSync(new URL(name, dir), 'utf8'), /<GitHubKindIcon /, `${name} does not show the kind's icon`);
  }
});
