import { mount, tick } from 'svelte';
import { get } from 'svelte/store';
import { settings } from '../../src/lib/stores/settings';

// The GitHub watcher's toasts and the header's bell over a stand-in backend that
// keeps the list as github_notifications.go does: newest first, read flags. The
// test tells items as the watcher does — recorded, then github:new-item, then
// github:notices-changed. ?watching: a repository is watched.

type Notice = {
  id: string; repo: string; kind: string; number: number; title: string; url: string;
  more: number; moreAtLeast: boolean; at: string; read: boolean;
};

const params = new URLSearchParams(location.search);
let notices: Notice[] = [];
let nextId = 1;
const calls: unknown[][] = [];
const opened: string[] = [];
const listeners = new Map<string, Set<(data: unknown) => void>>();
const clone = <T,>(value: T): T => JSON.parse(JSON.stringify(value));

function emit(name: string, data?: unknown) {
  for (const listener of listeners.get(name) ?? []) listener(data);
}

(window as any).go = { main: { App: new Proxy({
  ListGitHubNotifications: async () => clone(notices),
  MarkGitHubNotificationRead: async (id: string) => {
    calls.push(['MarkGitHubNotificationRead', id]);
    for (const notice of notices) if (notice.id === id) notice.read = true;
  },
  MarkAllGitHubNotificationsRead: async () => {
    calls.push(['MarkAllGitHubNotificationsRead']);
    for (const notice of notices) notice.read = true;
  },
} as Record<string, unknown>, { get: (target, key) => (key in target ? target[key as string] : async () => undefined) }) } };

(window as any).runtime = new Proxy({
  BrowserOpenURL: (url: string) => { opened.push(url); },
  EventsOnMultiple: (name: string, callback: (data: unknown) => void) => {
    if (!listeners.has(name)) listeners.set(name, new Set());
    listeners.get(name)!.add(callback);
    return () => listeners.get(name)!.delete(callback);
  },
} as Record<string, unknown>, { get: (target, key) => (key in target ? target[key as string] : () => () => {}) });

(window as any).noticesFixture = {
  /** One item told, as the watcher tells it. */
  tell(number: number, extra: Partial<Notice> = {}) {
    const notice: Notice = {
      id: `n${nextId++}`, repo: 'o/r', kind: 'issue', number, title: `Issue ${number}`,
      url: `https://github.com/o/r/issues/${number}`, more: 0, moreAtLeast: false,
      at: new Date(Date.now() - 5 * 60_000).toISOString(), read: false, ...extra,
    };
    notices = [notice, ...notices].slice(0, 100);
    const { at: _at, read: _read, ...item } = notice;
    emit('github:new-item', item);
    emit('github:notices-changed');
  },
  calls: () => clone(calls),
  opened: () => [...opened],
};

if (params.has('watching')) settings.set({ ...get(settings), githubWatch: { 'o/r': { issues: 'all' } } });

const { default: Bell } = await import('../../src/lib/components/common/GitHubNotificationsBell.svelte');
const { default: Toasts } = await import('../../src/lib/components/common/GitHubWatchToasts.svelte');
mount(Bell, { target: document.getElementById('fixture')! });
mount(Toasts, { target: document.body });
await tick();
document.body.dataset.fixtureReady = 'true';
