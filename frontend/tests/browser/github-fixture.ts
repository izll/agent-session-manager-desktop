import { mount, tick } from 'svelte';
import GitHubFixtureHost from './GitHubFixtureHost.svelte';
import { selectedSessionId, selectedWindowIdx } from '../../src/lib/stores/sessions';
import { activeProjectId } from '../../src/lib/stores/projects';
import { settings } from '../../src/lib/stores/settings';
import { get } from 'svelte/store';
import { diffFolderVersion } from '../../src/lib/stores/diffFolder';

// The pull request and issue reader over a stand-in gh. ?norepo: the tab has no
// GitHub repository; ?ghmissing: gh is not installed; ?slowrepo: tab 0's repository
// takes a while to find; ?slowdetail, ?slowfiles: those answers come late.

const params = new URLSearchParams(location.search);
const calls: { method: string; args: unknown[] }[] = [];
const opened: string[] = [];

const pr12 = {
  number: 12, title: 'Fix the update', author: 'muzsij', labels: [{ name: 'bug', color: 'd73a4a' }], state: 'OPEN',
  isDraft: false, comments: 2, createdAt: '2026-11-28T10:00:00Z', updatedAt: '2026-11-30T10:00:00Z',
  url: 'https://github.com/izll/demo/pull/12', reviewDecision: 'APPROVED', headRef: 'fix-update', baseRef: 'master',
};
const pr9 = { ...pr12, number: 9, title: 'Draft idea', author: 'izll', isDraft: true, reviewDecision: '', labels: [], comments: 0,
  url: 'https://github.com/izll/demo/pull/9' };
const issue5 = { number: 5, title: 'It crashes on start', author: 'someone', labels: [], state: 'OPEN', isDraft: false,
  comments: 1, createdAt: '2026-11-20T10:00:00Z', updatedAt: '2026-11-21T10:00:00Z', url: 'https://github.com/izll/demo/issues/5',
  reviewDecision: '', headRef: '', baseRef: '' };

const later = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

// ?moving: another folder is chosen for the diff, and its repository is another.
let diffMoved = false;
const backend = new Proxy({
  GitHubRepoOfTab: async (_session: string, windowIdx: number) => {
    if (params.has('moving') && diffMoved) return { repo: 'izll/moved', error: '' };
    // ?gitlab: the diff's folder is a repository, but not on GitHub.
    if (params.has('gitlab')) return { repo: '', error: 'error.githubNotGitHub|https://gitlab.com/x/y.git' };
    if (params.has('slowrepo')) {
      if (windowIdx === 0) {
        await later(800);
        return { repo: 'izll/demo', error: '' };
      }
      return { repo: '', error: 'error.githubNoRepo' };
    }
    return params.has('norepo') ? { repo: '', error: 'error.githubNoRepo' } : { repo: 'izll/demo', error: '' };
  },
  // ?choices: a second repository right under the tab's folder.
  GitHubReposOfTab: async (_session: string, windowIdx: number) => {
    // ?slowchoices: looking under the tab's folder takes a while.
    if (params.has('slowchoices')) await later(3000);
    // ?slowrepo: tab 1 has no repository, near it or of its own.
    if (params.has('slowrepo') && windowIdx !== 0) return [];
    if (!params.has('choices')) return params.has('norepo') ? [] : [{ repo: 'izll/demo', dir: '/repo', current: true }];
    const second = { repo: 'izll/second', dir: '/repo/second', current: false };
    return params.has('norepo') ? [second] : [{ repo: 'izll/demo', dir: '/repo', current: true }, second];
  },
  ListPullRequests: async (repo: string, state: string, search: string) => {
    calls.push({ method: 'ListPullRequests', args: [repo, state, search] });
    if (params.has('ghmissing')) throw 'error.ghMissing';
    return [pr12, pr9];
  },
  ListIssues: async (repo: string, state: string, search: string) => {
    calls.push({ method: 'ListIssues', args: [repo, state, search] });
    return [issue5];
  },
  GetPullRequest: async (repo: string, number: number) => {
    calls.push({ method: 'GetPullRequest', args: [repo, number] });
    if (params.has('slowdetail')) await later(600);
    return {
      ...pr12,
      body: '## What\nIt fixes [the update](https://example.com/doc).\n\n<img src=x onerror="window.pwned=1">\n\n' +
        '<img data-imagemap src="data:image/gif;base64,R0lGODlhAQABAAAAACw=" width="200" height="40" usemap="#m">' +
        '<map name="m"><area shape="rect" coords="0,0,200,40" href="https://evil.example/"></map>',
      additions: 12, deletions: 3, mergedAt: '', checks: 'success', changedFiles: 3,
      discussion: [
        { kind: 'review', author: 'reviewer', body: 'Looks good', createdAt: '2026-11-29T10:00:00Z', state: 'APPROVED' },
        { kind: 'comment', author: 'muzsij', body: 'Thanks!', createdAt: '2026-11-29T11:00:00Z', state: '' },
      ],
    };
  },
  GetIssue: async (repo: string, number: number) => {
    calls.push({ method: 'GetIssue', args: [repo, number] });
    return { ...issue5, body: 'Steps:\n1. start', additions: 0, deletions: 0, mergedAt: '', checks: '', files: [],
      discussion: [{ kind: 'comment', author: 'izll', body: 'Can you send the log?', createdAt: '2026-11-21T10:00:00Z', state: '' }] };
  },
  GetPullRequestFiles: async (repo: string, number: number) => {
    calls.push({ method: 'GetPullRequestFiles', args: [repo, number] });
    if (params.has('slowfiles')) await later(600);
    const long = ['@@ -0,0 +1,5000 @@', ...Array.from({ length: 5000 }, (_, i) => `+line ${i}`)].join('\n');
    return [
      { path: 'a.go', previousPath: '', status: 'modified', additions: 1, deletions: 1, patch: '@@ -1,2 +1,2 @@\n keep\n-old line\n+new line' },
      { path: 'docs/b.md', previousPath: '', status: 'added', additions: 2, deletions: 0, patch: '@@ -0,0 +1,2 @@\n+# Doc\n+text' },
      { path: 'logo.png', previousPath: '', status: 'added', additions: 0, deletions: 0, patch: '' },
      { path: 'package-lock.json', previousPath: '', status: 'modified', additions: 5000, deletions: 0, patch: long },
    ];
  },
}, {
  get(target, key) {
    if (key in target) return target[key as keyof typeof target];
    return async () => undefined;
  },
});

(window as any).go = { main: { App: backend } };
(window as any).runtime = new Proxy({
  BrowserOpenURL: (url: string) => { opened.push(url); },
} as Record<string, unknown>, { get: (target, key) => (key in target ? target[key as string] : () => () => {}) });
(window as any).githubFixture = {
  moveDiff: () => { diffMoved = true; diffFolderVersion.update((n) => n + 1); }, calls: () => structuredClone(calls), opened: () => [...opened] };
activeProjectId.set('p1');
// ?prMine, ?issueMine: Settings count your own pull requests, the issues assigned to you.
settings.set({
  ...get(settings),
  ...(params.has('prMine') ? { githubPrCount: 'mine' as const } : {}),
  ...(params.has('issueMine') ? { githubIssueCount: 'mine' as const } : {}),
  // ?repoIssues=all|mine: this repository's own choice for its issues.
  ...(params.get('repoIssues') ? { githubRepoCounts: { 'izll/demo': { issues: params.get('repoIssues')! } } } : {}),
});
(window as any).githubSettings = () => structuredClone(get(settings));
selectedSessionId.set('s1');
selectedWindowIdx.set(0);

mount(GitHubFixtureHost, { target: document.getElementById('fixture')! });
await tick();
document.body.dataset.fixtureReady = 'true';
