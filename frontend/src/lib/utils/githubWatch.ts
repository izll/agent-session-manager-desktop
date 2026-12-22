// What the user is told about, per GitHub repository: new issues, new pull requests,
// review requests (github_watch.go). Pure helpers, so they can be tested alone.

export type WatchMode = 'all' | 'mine';

export interface GitHubWatch {
  issues?: WatchMode;
  prs?: WatchMode;
  reviews?: boolean;
  /** The user's own issues and pull requests are told too. */
  own?: boolean;
}

/** One github:new-item event: one new issue, pull request or review request. */
export interface GitHubNewItem {
  /** Its notice's in the list of what was told; '' when it could not be listed. */
  id?: string;
  repo: string;
  kind: 'issue' | 'pr' | 'review';
  number: number;
  title: string;
  url: string;
  /** On the last of a burst: how many more came that are not told one by one. */
  more: number;
  /** The count is a floor: after a long pause the look did not reach back far enough. */
  moreAtLeast?: boolean;
}

type Translate = (key: string, vars?: Record<string, string | number>) => string;

const mode = (value: unknown): WatchMode | undefined => (value === 'all' || value === 'mine' ? value : undefined);

/** Keeps what there is — 'all' or 'mine', review requests on, own items too beside
 *  something watched — and leaves out the rest. */
export function normalWatch(watch: { issues?: unknown; prs?: unknown; reviews?: unknown; own?: unknown } | null | undefined): GitHubWatch {
  const out: GitHubWatch = {};
  const issues = mode(watch?.issues);
  const prs = mode(watch?.prs);
  if (issues) out.issues = issues;
  if (prs) out.prs = prs;
  if (watch?.reviews === true) out.reviews = true;
  if (watch?.own === true && Object.keys(out).length > 0) out.own = true;
  return out;
}

export function isWatched(watch: GitHubWatch | null | undefined): boolean {
  return Object.keys(normalWatch(watch)).length > 0;
}

/** What a repository is watched for, in a line: "Issues: all · Pull requests: mine · Review requests". */
export function watchLabel(watch: GitHubWatch | null | undefined, tr: Translate): string {
  const own = normalWatch(watch);
  const word = (m: WatchMode) => tr(m === 'mine' ? 'githubWatch.mine' : 'githubWatch.all');
  const parts: string[] = [];
  if (own.issues) parts.push(tr('githubWatch.labelIssues', { mode: word(own.issues) }));
  if (own.prs) parts.push(tr('githubWatch.labelPrs', { mode: word(own.prs) }));
  if (own.reviews) parts.push(tr('githubWatch.labelReviews'));
  return parts.length ? parts.join(' · ') : tr('githubWatch.off');
}

const toastKeys: Record<GitHubNewItem['kind'], string> = {
  issue: 'githubWatch.toastIssue',
  pr: 'githubWatch.toastPr',
  review: 'githubWatch.toastReview',
};

/** "New issue #123 in owner/name: the title", and "and 3 more" on the last of a burst. */
export function toastText(item: GitHubNewItem, tr: Translate): string {
  const text = tr(toastKeys[item.kind] ?? toastKeys.issue, { number: item.number, repo: item.repo, title: item.title });
  if (!(item.more > 0)) return text;
  const more = item.moreAtLeast ? 'githubWatch.toastMoreAtLeast' : 'githubWatch.toastMore';
  return `${text} ${tr(more, { count: item.more })}`;
}

/** One notice of the header's list (github_notifications.go): an item told, when, and
 *  whether it was seen. */
export interface GitHubNotice extends GitHubNewItem {
  id: string;
  /** When it was told, RFC 3339. */
  at: string;
  read: boolean;
}

/** How many notices are not read yet. */
export function unreadCount(notices: readonly { read?: boolean }[] | null | undefined): number {
  return (notices ?? []).filter((notice) => !notice.read).length;
}

/** A listed notice, in the words of its toast — "and N more" included. */
export function noticeText(notice: GitHubNotice, tr: Translate): string {
  return toastText(notice, tr);
}

/** The header's bell is there while a repository is watched or something is unread. */
export function bellShown(
  watches: Record<string, GitHubWatch> | null | undefined,
  notices: readonly { read?: boolean }[] | null | undefined,
): boolean {
  return Object.values(watches ?? {}).some(isWatched) || unreadCount(notices) > 0;
}

/** At most this many toasts on screen; the rest are one line, "+N more". */
export const MOST_TOASTS = 3;

/** The toasts shown — the newest, oldest of them first — and how many wait behind them. */
export function visibleToasts<T>(entries: readonly T[]): { shown: T[]; hidden: number } {
  const hidden = Math.max(0, entries.length - MOST_TOASTS);
  return { shown: entries.slice(hidden), hidden };
}

/** A toast's Open: the item to open in the GitHub reader of a tab of its repository. */
export interface GitHubOpenRequest {
  repo: string;
  kind: 'prs' | 'issues';
  number: number;
  /** When it was asked for (Date.now()). */
  at: number;
}

/** How long a toast's Open waits for a tab of its repository to be shown. */
export const GITHUB_OPEN_REQUEST_TTL_MS = 15_000;
/** How long a reader may take to load its list before it would still open the item:
 *  longer, as gh may be slow; older, it is not opened at all. */
export const GITHUB_OPEN_READER_TTL_MS = 60_000;

/**
 * Whether a reader opens the request now: it is of this reader's kind and
 * repository, the list is in, this reader has not opened it yet, and it is not old —
 * one that waited too long is not opened later, on a tab chosen for another reason.
 */
export function openRequestDue(
  request: GitHubOpenRequest | null | undefined,
  reader: { kind: 'prs' | 'issues'; repo: string; loading: boolean; opened: GitHubOpenRequest | null; now: number },
): boolean {
  return !!request && request !== reader.opened && request.kind === reader.kind && !reader.loading &&
    sameRepo(reader.repo, request.repo) && reader.now - request.at <= GITHUB_OPEN_READER_TTL_MS;
}

/** The reader an item opens in: a review request is a pull request. */
export function readerKind(kind: GitHubNewItem['kind']): 'prs' | 'issues' {
  return kind === 'issue' ? 'issues' : 'prs';
}

/** GitHub's names are not case-sensitive. */
export function sameRepo(a: string, b: string): boolean {
  return !!a && !!b && a.toLowerCase() === b.toLowerCase();
}
