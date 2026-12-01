import { get, writable } from 'svelte/store';
import * as App from '../../../wailsjs/go/main/App';
import { settings } from './settings';

/**
 * The open pull requests and issues of each GitHub repository, for the numbers
 * beside their views or buttons. Shared, so the reader can bring them up to date
 * when it loads a list and the numbers beside it then agree with what it shows.
 */
import type { OpenCountsOf } from '../utils/githubView';

export type OpenCounts = OpenCountsOf;

export const githubOpenCounts = writable<Record<string, OpenCounts>>({});

// The last request started for each repository: an older answer arriving later
// does not overwrite a newer one.
const latest = new Map<string, number>();
let sequence = 0;

/**
 * Counts a repository's open pull requests and issues. Fresh asks GitHub whatever
 * the backend keeps (it keeps an answer two minutes). Nothing is asked while the
 * counts are turned off; when gh cannot count, the repository has no number.
 */
export function refreshGitHubOpenCounts(repo: string, fresh = false): Promise<void> {
  if (!repo || get(settings).githubHideCounts) return Promise.resolve();
  // Many sessions and tabs share a repository, and ask for it at once: one asking is
  // enough, since the backend has nothing kept yet to answer the others from.
  const running = asking.get(repo);
  if (running && !fresh) return running;
  const done = ask(repo, fresh).finally(() => {
    if (asking.get(repo) === done) asking.delete(repo);
  });
  asking.set(repo, done);
  return done;
}

const asking = new Map<string, Promise<void>>();

async function ask(repo: string, fresh: boolean): Promise<void> {
  const mine = ++sequence;
  latest.set(repo, mine);
  let counts: OpenCounts | null = null;
  try {
    counts = await App.GitHubOpenCounts(repo, fresh);
  } catch {
    counts = null;
  }
  if (latest.get(repo) !== mine) return;
  githubOpenCounts.update((all) => {
    const next = { ...all };
    if (counts) next[repo] = counts;
    else delete next[repo];
    return next;
  });
}
