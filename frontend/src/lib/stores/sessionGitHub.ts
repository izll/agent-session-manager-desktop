import { get, writable } from 'svelte/store';
import * as App from '../../../wailsjs/go/main/App';
import { sessions, type Session } from './sessions';
import { settings } from './settings';
import { refreshGitHubOpenCounts } from './githubCounts';
import { effectiveGitHubCounts } from '../utils/githubView';

/**
 * The GitHub repository of each tab of the sessions that show their open pull
 * requests and issues in the session list (Session.githubCounts), by session and
 * window index. The counts themselves are githubOpenCounts', one per repository.
 *
 * Asked again only when what decides it changes — the setting, the tabs, their
 * folders — and every five minutes; a session with it off costs nothing.
 */
export const sessionGitHubRepos = writable<Record<string, Record<number, string>>>({});

const shapes = new Map<string, string>();
const generations = new Map<string, number>();
// When a session's tabs were read and no repository found — its server perhaps not
// answering yet. Looked for again after a minute, not only on the five-minute round.
const foundNothingAt = new Map<string, number>();
const RETRY_NOTHING_MS = 60_000;

function shapeOf(session: Session, mode: string): string {
  return JSON.stringify([
    // The folder chosen for the diff too: the repository is the one the diff shows.
    mode, session.path, session.mainWindowIndex, session.serverId ?? '', session.diffDir ?? '',
    (session.followedWindows || []).map((fw: any) => [fw.index, fw.work_dir ?? '', fw.server_id ?? '', fw.diff_dir ?? '']),
  ]);
}

function bump(id: string): number {
  const next = (generations.get(id) ?? 0) + 1;
  generations.set(id, next);
  return next;
}

async function load(id: string): Promise<void> {
  const mine = bump(id);
  let repos: Record<number, string> = {};
  try {
    repos = (await App.GitHubReposOfSession(id)) || {};
  } catch {
    repos = {};
  }
  // A later load, or the setting turned off meanwhile, wins.
  if (generations.get(id) !== mine) return;
  if (Object.keys(repos).length) foundNothingAt.delete(id);
  else foundNothingAt.set(id, Date.now());
  sessionGitHubRepos.update((all) => ({ ...all, [id]: repos }));
  for (const repo of new Set(Object.values(repos))) void refreshGitHubOpenCounts(repo);
}

/** Loads the sessions that want it and whose tabs changed; force loads them all. */
export function syncSessionGitHub(list: Session[], force = false): void {
  const wanted = new Set<string>();
  // Hidden in Settings: nothing is shown, so nothing is asked for.
  if (get(settings).githubHideCounts) list = [];
  const global = get(settings).githubSessionCounts;
  for (const session of list) {
    const mode = effectiveGitHubCounts(session.githubCounts, global);
    if (!mode) continue;
    wanted.add(session.id);
    const shape = shapeOf(session, mode);
    const nothingAt = foundNothingAt.get(session.id);
    const retry = nothingAt !== undefined && Date.now() - nothingAt >= RETRY_NOTHING_MS;
    if (force || retry || shapes.get(session.id) !== shape) {
      foundNothingAt.delete(session.id);
      shapes.set(session.id, shape);
      void load(session.id);
    }
  }
  for (const id of [...shapes.keys()]) {
    if (wanted.has(id)) continue;
    shapes.delete(id);
    foundNothingAt.delete(id);
    bump(id);
    sessionGitHubRepos.update((all) => {
      const next = { ...all };
      delete next[id];
      return next;
    });
  }
}

/** Keeps the store up to date while the session list is on screen. */
export function startSessionGitHub(): () => void {
  const stopSessions = sessions.subscribe((list) => syncSessionGitHub(list));
  // Counts turned back on: the numbers are asked for again. The setting for every
  // session changed: the sessions that follow it are taken in, or let go.
  let hidden = get(settings).githubHideCounts;
  let global = get(settings).githubSessionCounts;
  const stopSettings = settings.subscribe((value) => {
    if (hidden && !value.githubHideCounts) syncSessionGitHub(get(sessions), true);
    else if (value.githubSessionCounts !== global) syncSessionGitHub(get(sessions));
    hidden = value.githubHideCounts;
    global = value.githubSessionCounts;
  });
  const timer = setInterval(() => syncSessionGitHub(get(sessions), true), 5 * 60 * 1000);
  return () => {
    stopSessions();
    stopSettings();
    clearInterval(timer);
  };
}
