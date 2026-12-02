import { mount, tick } from 'svelte';
import { get } from 'svelte/store';
import SessionTree from '../../src/lib/components/Sidebar/SessionTree.svelte';
import { sessions, groups, type Session } from '../../src/lib/stores/sessions';
import { tabStatuses } from '../../src/lib/stores/statusLines';
import { settings } from '../../src/lib/stores/settings';
import { activeProjectId } from '../../src/lib/stores/projects';

// The open pull requests and issues in the session list. "tabs": a running session
// of two tabs in two repositories; "sum": three tabs, two in the same repository;
// "stopped": per tab, but not running; "off": no choice of its own, so as Settings
// say; "optout": its own no. ?hidden: the counts are turned off in Settings;
// ?global=tabs|session: where Settings put them for every session.
const params = new URLSearchParams(location.search);
const calls: unknown[][] = [];
const repos: Record<string, Record<number, string>> = {
  tabs: { 0: 'a/x', 1: 'a/y' },
  sum: { 0: 'a/x', 1: 'a/x', 2: 'a/y' },
  stopped: { 0: 'a/x', 1: 'a/y' },
  off: { 0: 'a/x' },
  optout: { 0: 'a/x' },
  hiddentab: { 0: 'a/x', 1: 'a/y' },
  hiddensingle: { 0: 'a/x' },
};
// ?late: the first asking for "tabs" finds nothing (its server not answering yet).
let lateAsked = 0;
const counts: Record<string, Record<string, number>> = {
  'a/x': { pullRequests: 2, pullRequestsMine: 1, issues: 5, issuesMine: 4, reviewRequests: 1 },
  'a/y': { pullRequests: 1, pullRequestsMine: 0, issues: 0, issuesMine: 0, reviewRequests: 0 },
};

const backend = new Proxy({
  GetSessions: async () => [],
  GetGroups: async () => [],
  GitHubReposOfSession: async (id: string) => {
    calls.push(['GitHubReposOfSession', id]);
    if (params.has('late') && id === 'tabs' && lateAsked++ === 0) return {};
    return repos[id] ?? {};
  },
  GitHubOpenCounts: async (repo: string, fresh: boolean) => { calls.push(['GitHubOpenCounts', repo, fresh]); return counts[repo]; },
  SetSessionGitHubCounts: async (...args: unknown[]) => { calls.push(['SetSessionGitHubCounts', ...args]); },
}, {
  get(target, key) {
    if (key in target) return target[key as keyof typeof target];
    return async () => undefined;
  },
});

(window as any).go = { main: { App: backend } };
(window as any).runtime = new Proxy({}, { get: () => (..._args: unknown[]) => () => {} });

const makeSession = (id: string, extra: Partial<Session> = {}): Session => ({
  id, name: id, path: `/fixture/${id}`, status: 'running', agent: 'claude', color: '', bgColor: '',
  fullRowColor: false, groupId: '', autoYes: false, hideStatusLine: false, notes: '',
  favorite: false, resumeSessionId: '', followedWindows: [], tabOrder: [], mainWindowStopped: false,
  extraArgs: '', tabTextColor: '', tabBackgroundColor: '', terminalTheme: '', terminalFontSize: 0,
  hideViewBar: 0, hideStatusBar: 0, mainWindowIndex: 0, lastWindowIndex: 0, isGitRepo: true,
  ...extra,
});
const tab = (windowIdx: number, statusLine: string) => ({
  windowIdx, agent: 'claude', name: `t${windowIdx}`, activity: 'idle' as const, statusLine, spinnerText: '',
  yolo: false, hideStatusLine: false,
});

activeProjectId.set('project-a');
groups.set([]);
if (params.has('hidden')) settings.set({ ...get(settings), githubHideCounts: true });
if (params.has('plain')) settings.set({ ...get(settings), githubPlainIssues: true });
if (params.has('mine')) settings.set({ ...get(settings), githubPrCount: 'mine', githubIssueCount: 'mine' });
// ?owned: a/x is counted in full, whatever the setting for every repository says.
if (params.has('owned')) settings.set({ ...get(settings), githubRepoCounts: { 'a/x': { issues: 'all', prs: 'all' } } });
if (params.get('global')) settings.set({ ...get(settings), githubSessionCounts: params.get('global') as 'tabs' | 'session' });
sessions.set([
  makeSession('tabs', { githubCounts: 'tabs', followedWindows: [{ index: 1 }] }),
  makeSession('sum', { githubCounts: 'session', favorite: true, followedWindows: [{ index: 1 }, { index: 2 }] }),
  makeSession('stopped', { githubCounts: 'tabs', status: 'stopped', followedWindows: [{ index: 1 }] }),
  makeSession('off', {}),
  makeSession('optout', { githubCounts: 'off' }),
  makeSession('hiddentab', { githubCounts: 'tabs', followedWindows: [{ index: 1 }] }),
  makeSession('hiddensingle', { githubCounts: 'tabs', hideStatusLine: true }),
]);
tabStatuses.set({
  tabs: [tab(0, 'Ready'), tab(1, '')],
  sum: [tab(0, 'Ready'), tab(1, 'Ready'), tab(2, 'Ready')],
  off: [tab(0, 'Ready'), tab(1, 'Ready')],
  optout: [tab(0, 'Ready'), tab(1, 'Ready')],
  hiddentab: [tab(0, 'Ready'), { ...tab(1, 'Ready'), hideStatusLine: true }],
  hiddensingle: [tab(0, 'Ready')],
});

(window as any).sessionGitHubFixture = {
  calls: () => structuredClone(calls),
  // A folder chosen for a session's diff: its repository is read again.
  setDiffDir: async (id: string, dir: string) => {
    sessions.set(get(sessions).map((s) => (s.id === id ? { ...s, diffDir: dir } : s)));
    await tick();
  },
  setTabDiffDir: async (id: string, index: number, dir: string) => {
    sessions.set(get(sessions).map((s) => (s.id !== id ? s : {
      ...s, followedWindows: s.followedWindows.map((fw: any) => (fw.index === index ? { ...fw, diff_dir: dir } : fw)),
    })));
    await tick();
  },
  // The session list refreshing, as the app's polling does.
  touch: async () => {
    sessions.set(get(sessions).map((s) => ({ ...s })));
    await tick();
  },
  setGlobal: async (mode: '' | 'tabs' | 'session') => {
    settings.set({ ...get(settings), githubSessionCounts: mode });
    await tick();
  },
};

const target = document.getElementById('fixture');
if (!target) throw new Error('fixture target is missing');
mount(SessionTree, { target, props: { onNewSession: () => {}, onNewGroup: () => {}, onCollapse: () => {} } });
await tick();
document.body.dataset.fixtureReady = 'true';
