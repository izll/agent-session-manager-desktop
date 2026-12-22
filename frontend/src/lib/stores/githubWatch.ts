import { get, writable } from 'svelte/store';
import * as App from '../../../wailsjs/go/main/App';
import { BrowserOpenURL } from '../../../wailsjs/runtime/runtime';
import { settings } from './settings';
import { reportError } from './appErrors';
import { selectSession, selectWindow } from './sessions';
import { sessionGitHubRepos } from './sessionGitHub';
import { describeBackendError } from '../utils/backendError';
import { safeLink } from '../utils/githubView';
import {
  normalWatch, isWatched, readerKind, sameRepo, GITHUB_OPEN_REQUEST_TTL_MS,
  type GitHubWatch, type GitHubOpenRequest, type WatchMode, type GitHubNewItem, type GitHubNotice,
} from '../utils/githubWatch';

/**
 * Changes one thing told of a repository (github_watch.go): only the field clicked
 * goes to the backend, which changes it in what is on disk — another window may have
 * changed the rest since this one last read it. Then what is on disk is read back,
 * so every tab of the repository shows it.
 */
export async function setGitHubWatchField(repo: string, field: 'issues' | 'prs' | 'reviews' | 'own', value: '' | WatchMode | 'on'): Promise<void> {
  if (!repo) return;
  try {
    await App.SetGitHubWatchField(repo, field, value);
  } catch (e) {
    reportError(describeBackendError(e));
  }
  await reloadGitHubWatches();
}

/** Stops watching a repository. */
export async function removeGitHubWatch(repo: string): Promise<void> {
  if (!repo) return;
  try {
    await App.SetGitHubWatch(repo, {} as any);
  } catch (e) {
    reportError(describeBackendError(e));
  }
  await reloadGitHubWatches();
}

/**
 * Takes the subscriptions from disk into the settings store: a save of the other
 * settings does not carry them, and nothing else would.
 */
export async function reloadGitHubWatches(): Promise<void> {
  let all: Record<string, GitHubWatch>;
  try {
    all = (await App.GetGitHubWatches()) as Record<string, GitHubWatch>;
  } catch (e) {
    reportError(describeBackendError(e));
    return;
  }
  const watches: Record<string, GitHubWatch> = {};
  for (const [repo, watch] of Object.entries(all || {})) {
    const own = normalWatch(watch);
    if (isWatched(own)) watches[repo.toLowerCase()] = own;
  }
  settings.update((s) => ({ ...s, githubWatch: watches }));
}

/** The repository's subscription, as the settings hold it. */
export function watchOf(repo: string): GitHubWatch {
  return normalWatch(get(settings).githubWatch?.[repo.toLowerCase()]);
}

/** Why nothing can be told — gh missing, not logged in — or '' when it can. */
export async function githubWatchUnavailable(): Promise<string> {
  try {
    const status = await App.GitHubWatchStatus();
    return status?.available ? '' : describeBackendError(status?.reason || 'error.ghFailed');
  } catch (e) {
    return describeBackendError(e);
  }
}

/**
 * A toast's Open: the item, to be opened in the GitHub reader of a tab showing its
 * repository. The main panel takes it when its tab is of that repository; one not
 * taken soon is dropped, so it cannot open later on a tab chosen for another reason.
 */
export type { GitHubOpenRequest };
export { GITHUB_OPEN_REQUEST_TTL_MS };

export const githubOpenRequest = writable<GitHubOpenRequest | null>(null);

/** The repository the shown tab's GitHub buttons are of, '' for none. */
export const shownGitHubRepo = writable('');

/** A tab of the repository: one the session list knows of. */
function tabOf(repo: string): { sessionId: string; windowIdx: number } | null {
  for (const [sessionId, repos] of Object.entries(get(sessionGitHubRepos))) {
    for (const [windowIdx, tabRepo] of Object.entries(repos || {})) {
      if (sameRepo(tabRepo, repo)) return { sessionId, windowIdx: Number(windowIdx) };
    }
  }
  return null;
}

/**
 * Opens an item told — a toast's Open, a click in the header's list: in the GitHub
 * reader of the tab shown if it is of the item's repository, else of another tab of
 * it, else on github.com.
 */
export function openGitHubItem(item: Pick<GitHubNewItem, 'repo' | 'kind' | 'number' | 'url'>): void {
  const request = { repo: item.repo, kind: readerKind(item.kind), number: item.number, at: Date.now() };
  if (sameRepo(get(shownGitHubRepo), item.repo)) {
    githubOpenRequest.set(request);
    return;
  }
  const tab = tabOf(item.repo);
  if (tab) {
    selectSession(tab.sessionId);
    selectWindow(tab.windowIdx);
    githubOpenRequest.set(request);
    return;
  }
  const url = safeLink(item.url);
  if (url) BrowserOpenURL(url);
}

/** What the watcher told, newest first, as the backend lists it. */
export const githubNotices = writable<GitHubNotice[]>([]);

/** Reads the list again: after a change here, or the backend saying it changed. */
export async function reloadGitHubNotices(): Promise<void> {
  try {
    githubNotices.set(((await App.ListGitHubNotifications()) ?? []) as GitHubNotice[]);
  } catch (e) {
    reportError(describeBackendError(e));
  }
}

/** Marks one notice read: here at once, then on disk, then the list read back. */
export async function markGitHubNoticeRead(id: string | undefined): Promise<void> {
  if (!id) return;
  githubNotices.update((all) => all.map((notice) => (notice.id === id ? { ...notice, read: true } : notice)));
  try {
    await App.MarkGitHubNotificationRead(id);
  } catch (e) {
    reportError(describeBackendError(e));
  }
  await reloadGitHubNotices();
}

/** Marks every notice read. */
export async function markAllGitHubNoticesRead(): Promise<void> {
  githubNotices.update((all) => all.map((notice) => ({ ...notice, read: true })));
  try {
    await App.MarkAllGitHubNotificationsRead();
  } catch (e) {
    reportError(describeBackendError(e));
  }
  await reloadGitHubNotices();
}
