import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { build } from 'esbuild';

// The IDE can open another project in the app. The backend switches by itself and
// tells the window, which has to follow: the same reload as its own switch, without
// asking the backend to switch again.

const root = new URL('../', import.meta.url);

const stub = (name, contents) => ({ name, contents });
const stubs = [
  stub('app', `
    export const SelectProject = async (id) => { globalThis.__calls.push('SelectProject ' + id); };
    export const GetActiveProjectID = async () => globalThis.__backendProject;
    export const GetLockStatus = async () => ({ locked: true, otherInstancePid: 0 });
  `),
  stub('settings', `
    import { writable } from 'svelte/store';
    export const settings = writable({ language: 'en' });
    export const flushSettingsSaves = async () => {};
    export const invalidateSettingsContext = () => globalThis.__calls.push('invalidateSettings');
    export const loadSettings = async () => { globalThis.__calls.push('loadSettings'); };
  `),
  stub('sessions', `
    import { writable } from 'svelte/store';
    export const sessions = writable([{ id: 'old' }]);
    export const groups = writable([{ id: 'g' }]);
    export const selectedSessionId = writable(null);
    export const selectedWindowIdx = writable(0);
    export const invalidateSessionProject = () => globalThis.__calls.push('invalidateSessions');
    export const loadSessions = async () => { globalThis.__calls.push('loadSessions'); };
  `),
  stub('i18n', `
    import { writable } from 'svelte/store';
    export const t = writable((key) => key);
    export const loadTranslations = async () => {};
  `),
  stub('unsaved', `export const afterUnsavedChanges = (go) => go();`),
  stub('undo', `export const dismissUndo = () => {};`),
];
const resolve = { App$: 'app', '/settings$': 'settings', '/sessions$': 'sessions', 'i18n$': 'i18n',
  '/unsavedChanges$': 'unsaved', '/undo$': 'undo' };

const result = await build({
  entryPoints: [new URL('src/lib/stores/projects.ts', root).pathname],
  bundle: true,
  write: false,
  format: 'esm',
  platform: 'node',
  plugins: [{
    name: 'project-switch-stubs',
    setup(api) {
      for (const [pattern, path] of Object.entries(resolve)) {
        api.onResolve({ filter: new RegExp(pattern) }, () => ({ path, namespace: 'stub' }));
      }
      for (const { name, contents } of stubs) {
        api.onLoad({ filter: new RegExp(`^${name}$`), namespace: 'stub' }, () => ({
          contents, loader: 'js', resolveDir: new URL('.', root).pathname,
        }));
      }
    },
  }],
});

globalThis.window = { dispatchEvent: (event) => globalThis.__calls.push(event.type) };
globalThis.CustomEvent = class { constructor(type) { this.type = type; } };
const store = await import(`data:text/javascript;base64,${Buffer.from(result.outputFiles[0].text).toString('base64')}`);
const { get } = await import('svelte/store');

test('a switch the backend made is followed without switching again', async () => {
  globalThis.__calls = [];
  globalThis.__backendProject = 'work';
  store.activeProjectId.set('');
  await store.followProjectSwitch('work');
  assert.equal(get(store.activeProjectId), 'work');
  assert.ok(!globalThis.__calls.some((c) => c.startsWith('SelectProject')), 'the backend was asked to switch again');
  for (const step of ['invalidateSessions', 'terminal:destroy-all', 'loadSessions', 'loadSettings']) {
    assert.ok(globalThis.__calls.includes(step), `${step} missing: ${globalThis.__calls}`);
  }
});

test('the project already shown is not loaded again', async () => {
  globalThis.__calls = [];
  store.activeProjectId.set('work');
  await store.followProjectSwitch('work');
  assert.deepEqual(globalThis.__calls, []);
});

test("the window's own switch still asks the backend", async () => {
  globalThis.__calls = [];
  store.activeProjectId.set('work');
  assert.equal(await store.selectProject('home'), true);
  assert.ok(globalThis.__calls.includes('SelectProject home'));
  assert.equal(get(store.activeProjectId), 'home');
});

test('the window listens for both of what the IDE does', () => {
  const app = readFileSync(new URL('src/App.svelte', root), 'utf8');
  assert.match(app, /EventsOn\('project:switched',[\s\S]*?followProjectSwitch\(switched\.projectId\)/);
  assert.match(app, /EventsOn\('sessions:changed',[\s\S]*?loadSessions\(\)/);
  assert.match(app, /EventsOff\('project:switched'\)/);
  assert.match(app, /EventsOff\('sessions:changed'\)/);
});
