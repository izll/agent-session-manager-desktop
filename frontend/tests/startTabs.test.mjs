import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8').replace(/\r\n/g, '\n');
const helpers = () => import('../src/lib/utils/startTabs.ts');

// Starting several stopped tabs at once (spec 2026-12-21-start-several-tabs).
// When more than one tab is stopped, Start asks whether only this tab or a
// chosen set — and the chosen ones start one after another through the same
// paths a single tab takes, so resume behaves as it does today.

const stoppedSession = {
  id: 's1', name: 'Main', agent: 'claude', status: 'stopped', mainWindowStopped: false,
  followedWindows: [
    { index: 2, name: 'Tests', agent: 'codex' },
    { index: 1, name: '', agent: '' },
    { index: 1, name: 'stray duplicate', agent: 'gemini' },
    { index: 0, name: 'stray main', agent: 'aider' },
  ],
  tabOrder: [2, 0, 1],
};

test('a stopped session lists every tab, once, in the order of the tab bar', async () => {
  const { stoppedTabs } = await helpers();
  assert.deepEqual(stoppedTabs(stoppedSession, [], 1), [
    { index: 2, name: 'Tests', agent: 'codex', current: false },
    { index: 0, name: 'Main', agent: 'claude', current: false },
    { index: 1, name: 'Tab 1', agent: 'claude', current: true },
  ]);
});

test('a running session lists only its stopped tabs, the main window among them', async () => {
  const { stoppedTabs } = await helpers();
  const session = {
    id: 's1', name: 'Main', agent: 'claude', status: 'running', mainWindowStopped: true,
    followedWindows: [
      { index: 1, name: 'Shell', agent: 'terminal', stopped: false },
      { index: 2, name: 'Tests', agent: 'codex', stopped: true },
      { index: 3, name: 'Docs', agent: 'gemini', stopped: false },
    ],
  };
  const live = [
    { Index: 0, Name: 'Main', Agent: 'claude', Dead: false },
    { Index: 3, Name: 'Docs', Agent: 'gemini', Dead: true },
    { Index: 1, Name: 'Shell', Agent: 'terminal', Dead: false },
    { Index: 2, Name: 'Tests', Agent: 'codex', Dead: false },
  ];
  // Review focus 5: the main window stopped while followed tabs run is listed
  // like any other stopped tab. A pane exited by itself (Dead) counts too.
  assert.deepEqual(stoppedTabs(session, live, 3), [
    { index: 0, name: 'Main', agent: 'claude', current: false },
    { index: 3, name: 'Docs', agent: 'gemini', current: true },
    { index: 2, name: 'Tests', agent: 'codex', current: false },
  ]);
});

test('one stopped tab in a running session asks nothing, as today', async () => {
  const { needsQuestion } = await helpers();
  const running = { status: 'running' };
  // Review focus 4.
  assert.equal(needsQuestion(running, [{ index: 2, name: 'T', agent: 'codex', current: true }]), 'none');
  assert.equal(needsQuestion(running, [
    { index: 2, name: 'T', agent: 'codex', current: true },
    { index: 3, name: 'D', agent: 'gemini', current: false },
  ]), 'running');
  // The question is about the tab on screen: if it is running, Start is Stop.
  assert.equal(needsQuestion(running, [
    { index: 2, name: 'T', agent: 'codex', current: false },
    { index: 3, name: 'D', agent: 'gemini', current: false },
  ]), 'none');
});

test('a stopped session asks when it has more than one tab', async () => {
  const { needsQuestion } = await helpers();
  const stopped = { status: 'stopped' };
  assert.equal(needsQuestion(stopped, [{ index: 0, name: 'M', agent: 'claude', current: true }]), 'none');
  assert.equal(needsQuestion(stopped, [
    { index: 0, name: 'M', agent: 'claude', current: true },
    { index: 1, name: 'T', agent: 'codex', current: false },
  ]), 'stopped');
});

test('the current tab starts first when chosen, the rest in ascending order', async () => {
  const { startOrder } = await helpers();
  assert.deepEqual(startOrder([3, 1, 0, 2], 2), [2, 0, 1, 3]);
  // Review focus 1: the current tab not ticked — the first ticked one starts
  // the session, not the current one.
  assert.deepEqual(startOrder([3, 1], 0), [1, 3]);
  assert.deepEqual(startOrder([1, 1, 4], 4), [4, 1]);
  assert.deepEqual(startOrder([], 0), []);
});

// --- wiring ---------------------------------------------------------------

const app = read('../src/App.svelte');
const tabBar = read('../src/lib/components/MainPanel/TabBar.svelte');
const mainPanel = read('../src/lib/components/MainPanel/MainPanel.svelte');
const dialog = read('../src/lib/components/Dialogs/StartDialog.svelte');

function body(source, signature) {
  const start = source.indexOf(signature);
  assert.notEqual(start, -1, `${signature} not found`);
  return source.slice(start, start + 2400);
}

test('the tab bar asks when two or more tabs are stopped, instead of restarting one', () => {
  const handler = body(tabBar, 'async function handleStartStop()');
  assert.match(handler, /stoppedTabs\(\$selectedSession, windows, \$selectedWindowIdx\)/);
  assert.match(handler, /needsQuestion\([^)]*\) === 'running'/);
  assert.match(handler, /dispatch\('requestStart', \{ tabs \}\)/);
  // Still restarts directly when it is the only one.
  assert.match(handler, /await restartTab\(\$selectedSession\.id, \$selectedWindowIdx\)/);
});

test('the main panel passes the tabs on with the start request', () => {
  assert.match(mainPanel, /on:requestStart=\{\(e\) => dispatch\('requestStart', e\.detail\)\}/);
});

test('the chosen tabs start one after another, failures collected into one message', () => {
  const handler = body(app, 'async function handleStartChosenTabs(');
  assert.match(handler, /startOrder\(/);
  assert.match(handler, /for \(const windowIdx of order\)/);
  assert.match(handler, /try \{[\s\S]*?\} catch \(e\) \{[\s\S]*?failed\.push\(/,
    'one failing tab must not stop the rest');
  assert.match(handler, /await startTabOnly\(target\.sessionId, windowIdx\)/,
    'a stopped session starts with its first chosen tab');
  assert.match(handler, /await restartTab\(target\.sessionId, windowIdx\)/);
  const after = handler.slice(handler.indexOf('for (const windowIdx of order)'));
  assert.match(after, /if \(failed\.length > 0\)[\s\S]*?start\.tabsFailed/,
    'one message at the end names the tabs that did not start');
});

test('the start dialog closes when the selection changes, whatever was offered', () => {
  // The existing guard covers the new target: the chosen-tabs handler reads
  // the same pendingStartTarget and returns when it was cleared.
  assert.match(app, /\$: if \(pendingStartTarget &&\n\s+\(\$selectedSessionId !== pendingStartTarget\.sessionId \|\| \$selectedWindowIdx !== pendingStartTarget\.windowIdx\)\) \{\n\s+showStartDialog = false;\n\s+cancelStart\(\);/);
  const handler = body(app, 'async function handleStartChosenTabs(');
  assert.match(handler, /const target = pendingStartTarget;\n\s+pendingStartTarget = null;\n\s+if \(!target\) return;/);
  assert.match(app, /on:startTabs=\{handleStartChosenTabs\}/);
  assert.match(app, /tabs=\{startableTabs\}/);
  assert.match(app, /mode=\{startMode\}/);
});

test('the dialog offers Choose… and a checklist with Start (N) disabled at none', () => {
  assert.match(dialog, /export let tabs: StartableTab\[\] = \[\]/);
  assert.match(dialog, /export let mode: 'stopped' \| 'running' = 'stopped'/);
  assert.match(dialog, /\$t\('start\.choose'\)/);
  assert.match(dialog, /type="checkbox"/);
  assert.match(dialog, /\$t\('start\.thisTab'\)/);
  assert.match(dialog, /disabled=\{chosen\.length === 0\}/);
  assert.match(dialog, /\$t\('start\.startCount', \{ count: chosen\.length \}\)/);
  assert.match(dialog, /dispatch\('startTabs', /);
});

test('every locale has the new start strings', () => {
  const keys = ['start.tabsTitle', 'start.runningMessage', 'start.choose', 'start.chooseMessage',
    'start.thisTab', 'start.startCount', 'start.back', 'start.tabsFailed'];
  const dir = new URL('../src/lib/i18n/locales/', import.meta.url);
  const files = readdirSync(dir).filter((f) => f.endsWith('.json'));
  assert.equal(files.length, 20);
  for (const file of files) {
    const strings = JSON.parse(readFileSync(new URL(file, dir), 'utf8'));
    for (const key of keys) assert.ok(strings[key], `${file} misses ${key}`);
    assert.match(strings['start.startCount'], /\{count\}/, `${file}: start.startCount needs {count}`);
    assert.match(strings['start.tabsFailed'], /\{tabs\}/, `${file}: start.tabsFailed needs {tabs}`);
  }
});
