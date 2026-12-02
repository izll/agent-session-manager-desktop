import { writable } from 'svelte/store';
import type { DiffComment } from '../utils/diffComments';

/**
 * Comments written on a diff and not sent yet, per tab and folder. Kept in this
 * computer's storage, so a review half-written survives a tab switch and a restart;
 * sending them clears them.
 */
const STORAGE_KEY = 'asmgr.diffComments';

function load(): Record<string, DiffComment[]> {
  try {
    const kept = JSON.parse(localStorage.getItem(STORAGE_KEY) || '{}');
    return kept && typeof kept === 'object' ? kept : {};
  } catch {
    return {};
  }
}

export const diffComments = writable<Record<string, DiffComment[]>>(load());

diffComments.subscribe((all) => {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(all));
  } catch {
    /* Not kept: still there until the app closes. */
  }
});

/** Whose comments: a tab of a session, in a project, on the folder its diff shows. */
export function diffCommentsKey(projectId: string, sessionId: string, windowIdx: number, root: string): string {
  return [projectId, sessionId, windowIdx, root].join('\u001f');
}

export function setDiffComments(key: string, comments: DiffComment[]): void {
  diffComments.update((all) => {
    const next = { ...all };
    if (comments.length) next[key] = comments;
    else delete next[key];
    return next;
  });
}
