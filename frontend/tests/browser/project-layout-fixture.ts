import { get } from 'svelte/store';
import { mount, tick } from 'svelte';
import ProjectLayoutFixture from './project-layout-fixture.svelte';
import { activeProjectId } from '../../src/lib/stores/projects';
import { settings } from '../../src/lib/stores/settings';
import { dictationTarget } from '../../src/lib/stores/dictationTarget';
import { sessions, selectedSessionId, selectedWindowIdx } from '../../src/lib/stores/sessions';

const fixtureSession = {
  id: 'same-session', name: 'Layout fixture', path: '/fixture', status: 'stopped',
  agent: 'claude', color: '', bgColor: '', fullRowColor: false, groupId: '',
  autoYes: false, hideStatusLine: false, notes: '', favorite: false,
  resumeSessionId: '', extraArgs: '', tabTextColor: '', tabBackgroundColor: '',
  terminalTheme: '', terminalFontSize: 0, hideViewBar: 0, hideStatusBar: 0,
  mainWindowIndex: 0, lastWindowIndex: 0, isGitRepo: true, tabOrder: [0],
  mainWindowStopped: true, followedWindows: [], viewOrder: [] as string[],
};
const viewOrderCalls: unknown[][] = [];

const fixtureParams = new URLSearchParams(location.search);
// ?buffer=0: live preview instead of the buffer.
const bufferOn = fixtureParams.get('buffer') !== '0';
let bufferText = '';
const promptsSent: unknown[][] = [];
const fieldInserts: string[] = [];
window.addEventListener('dictation:insertIntoField', (e) => fieldInserts.push((e as CustomEvent<string>).detail));

const backend = new Proxy({
  GetWindowList: async () => [{ Index: 0, Name: 'Layout fixture', Agent: 'claude', Dead: true }],
  GetDictationSettings: async () => ({
    enabled: true, bufferMode: bufferOn, mode: 'streaming', bufferCloseOnSend: true,
  }),
  GetTaskMasterStatus: async () => ({ initialized: false }),
  GetTasks: async () => [],
  GetBufferText: async () => bufferText,
  ClearBuffer: async () => { bufferText = ''; },
  SetBufferText: async (text: string) => { bufferText = text; },
  SendPromptToWindow: async (...args: unknown[]) => { promptsSent.push(args); },
  GetVoiceLevel: async () => 0,
  GetTabWorkingDirectory: async () => '/fixture',
  // ?model=…&switched: the model the tab's log names, for the status bar.
  GetTabModel: async () => {
    const q = new URLSearchParams(location.search);
    // &effort=high: the reasoning effort the log names beside it.
    return { model: q.get('model') ?? '', switched: q.has('switched'), at: '2026-11-30T09:25:32Z', conversation: 'c1', effort: q.get('effort') ?? '' };
  },
  GetDiffFolder: async () => ({ path: '/fixture', tabDir: '/fixture', custom: false, scope: 'session', serverId: '' }),
  // The diff controls ask about the TAB's directory, not the session's — a tab
  // can be opened in one of its own. Without this the proxy below answers
  // undefined and the fixture's repository looks like a plain folder, so the
  // diff buttons this file exercises never render.
  TabIsGitRepo: async () => true,
  GetGitBranch: async () => ({ isRepo: true, branch: 'main' }),
  SaveSettings: async (...args: unknown[]) => { settingsSaves.push(structuredClone(args)); },
  LogFrontend: async () => undefined,
  SetTabViewOrder: async (sessionId: string, windowIdx: number, order: string[]) => {
    viewOrderCalls.push([sessionId, windowIdx, order]);
    fixtureSession.viewOrder = order;
  },
  GetSessions: async () => [structuredClone(fixtureSession)],
  // ?github: the tab's repository is on GitHub, with 3 open pull requests and no
  // open issue; ?githubCountsFail: gh cannot count them.
  GitHubRepoOfTab: async () => (fixtureParams.has('github') ? { repo: 'izll/demo', error: '' } : { repo: '', error: 'error.githubNoRepo' }),
  // ?githubNear: no repository of the tab's own, one right under its folder.
  GitHubHasReposNear: async () => fixtureParams.has('githubNear'),
  GitHubOpenCounts: async (repo: string, fresh: boolean) => {
    githubCalls.push(['GitHubOpenCounts', repo, fresh]);
    if (fixtureParams.has('githubCountsFail')) throw 'error.ghNotLoggedIn';
    return {
      pullRequests: openPullRequests, pullRequestsMine: 1,
      issues: Number(fixtureParams.get('githubIssues') ?? 0), issuesMine: 0,
      reviewRequests: Number(fixtureParams.get('githubReviews') ?? 0),
    };
  },
  ListPullRequests: async (...args: unknown[]) => {
    githubCalls.push(['ListPullRequests', ...args]);
    return [{ number: 12, title: 'Fix the update', author: 'muzsij', labels: [], state: 'OPEN', isDraft: false, comments: 0,
      createdAt: '2026-11-28T10:00:00Z', updatedAt: '2026-11-30T10:00:00Z', url: 'u', reviewDecision: '', headRef: 'x', baseRef: 'master' }];
  },
  ListIssues: async (...args: unknown[]) => { githubCalls.push(['ListIssues', ...args]); return []; },
  GetGroups: async () => [],
}, {
  get(target, key) {
    if (key in target) return target[key as keyof typeof target];
    return async () => undefined;
  },
});
const settingsSaves: unknown[][] = [];
const githubCalls: unknown[][] = [];
// Open pull requests on the stand-in GitHub; a test opens one more.
let openPullRequests = 3;

(window as any).go = { main: { App: backend, DictationService: backend } };
(window as any).runtime = new Proxy({
  EventsOnMultiple: (name: string, callback: (...args: unknown[]) => void) => {
    // ?dictation=0: no dictation running, so its panel covers nothing.
    if (name === 'dictation:state' && fixtureParams.get('dictation') !== '0') queueMicrotask(() => callback(true));
    return () => undefined;
  },
}, {
  get(target, key) {
    if (key in target) return target[key as keyof typeof target];
    return (..._args: unknown[]) => () => undefined;
  },
});

// ?target=field: the dictation that starts is a dialog field's, with that
// field holding the caret.
if (fixtureParams.get('target') === 'field') {
  dictationTarget.set('field');
  const field = document.createElement('input');
  field.id = 'dialog-field';
  document.body.prepend(field);
  field.focus();
}

activeProjectId.set('project-a');
settings.set({
  ...get(settings),
  diffAboveHeight: 180,
  dictationBuffer: { x: 20, y: 30, w: 320, h: 180 },
  // ?modelDisplay=plain|off: how the status bar shows the tab's model.
  ...(fixtureParams.get('modelDisplay') ? { statusModelDisplay: fixtureParams.get('modelDisplay') } : {}),
  // ?hideEffort: no effort beside the model.
  ...(fixtureParams.has('hideEffort') ? { statusHideEffort: true } : {}),
  // ?githubPlacement=icons, ?githubHideCounts: where the pull requests and issues are.
  ...(fixtureParams.get('githubPlacement') ? { githubPlacement: fixtureParams.get('githubPlacement') } : {}),
  ...(fixtureParams.has('githubHideCounts') ? { githubHideCounts: true } : {}),
  // ?githubPrCount=mine, ?githubIssueCount=mine, ?githubHideReviews: what is counted.
  ...(fixtureParams.get('githubPrCount') ? { githubPrCount: fixtureParams.get('githubPrCount') } : {}),
  ...(fixtureParams.get('githubIssueCount') ? { githubIssueCount: fixtureParams.get('githubIssueCount') } : {}),
  ...(fixtureParams.has('githubHideReviews') ? { githubHideReviews: true } : {}),
  // ?githubRepoPrs=all|mine: this repository's own choice for its pull requests.
  ...(fixtureParams.get('githubRepoPrs') ? { githubRepoCounts: { 'izll/demo': { prs: fixtureParams.get('githubRepoPrs')! } } } : {}),
});
sessions.set([fixtureSession as any]);
selectedSessionId.set(fixtureSession.id);
selectedWindowIdx.set(0);

(window as any).projectLayoutFixture = {
  setGlobalViewOrder: async (order: string[] | null) => {
    settings.set({ ...get(settings), viewOrder: order });
    await tick();
  },
  setTabViewOrder: async (order: string[]) => {
    fixtureSession.viewOrder = order;
    sessions.set([structuredClone(fixtureSession) as any]);
    await tick();
  },
  viewOrderCalls: () => structuredClone(viewOrderCalls),
  githubCalls: () => structuredClone(githubCalls),
  setOpenPullRequests: (count: number) => { openPullRequests = count; },
  setSettings: async (patch: Record<string, unknown>) => {
    settings.set({ ...get(settings), ...patch });
    await tick();
  },
  setBufferText: (text: string) => { bufferText = text; },
  promptsSent: () => structuredClone(promptsSent),
  fieldInserts: () => [...fieldInserts],
  settingsSaves: () => structuredClone(settingsSaves),
  switchProject: async (projectId = 'project-b', height = 260, x = 110) => {
    // The real switch first publishes defaults, then the replacement project
    // identity and finally its authoritative settings snapshot.
    settings.set({ ...get(settings), diffAboveHeight: undefined, dictationBuffer: null });
    activeProjectId.set(projectId);
    await tick();
    settings.set({
      ...get(settings),
      diffAboveHeight: height,
      dictationBuffer: { x, y: 70, w: 360, h: 210 },
    });
    await tick();
  },
};

const target = document.getElementById('fixture');
if (!target) throw new Error('project layout fixture target is missing');
mount(ProjectLayoutFixture, {
  target,
  props: {
    onFixtureReady: () => { document.body.dataset.fixtureReady = 'true'; },
  },
});
