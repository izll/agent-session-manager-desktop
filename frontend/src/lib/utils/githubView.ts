/**
 * Helpers for reading pull requests and issues (GitHubDialog). Pure, so a test can
 * reach them without the dialog.
 */

/**
 * At most max lines of one file's patch. A lockfile or generated code can run to
 * tens of thousands of lines, and drawing them all at once freezes the window.
 */
export function capLines<T>(lines: T[], max: number): { lines: T[]; cut: boolean } {
  return lines.length > max ? { lines: lines.slice(0, max), cut: true } : { lines, cut: false };
}

const units: [Intl.RelativeTimeFormatUnit, number][] = [
  ['year', 365 * 24 * 3600],
  ['month', 30 * 24 * 3600],
  ['week', 7 * 24 * 3600],
  ['day', 24 * 3600],
  ['hour', 3600],
  ['minute', 60],
];

/** How long ago something happened, in the interface's language; "" for a bad date. */
export function relativeTime(iso: string, now: Date, locale: string): string {
  const when = new Date(iso);
  if (Number.isNaN(when.getTime())) return '';
  const seconds = Math.round((now.getTime() - when.getTime()) / 1000);
  const format = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });
  for (const [unit, size] of units) {
    if (Math.abs(seconds) >= size) return format.format(-Math.floor(seconds / size), unit);
  }
  return format.format(0, 'second');
}

/** A link from a description that may be opened: web links only. */
export function safeLink(href: string): string | null {
  try {
    const url = new URL(href);
    return url.protocol === 'https:' || url.protocol === 'http:' ? url.toString() : null;
  } catch {
    return null;
  }
}

/**
 * A repository's open counts as the backend gives them: every open pull request and
 * issue, the user's own (opened by them, assigned to them), and the pull requests
 * waiting for their review. The last three are optional: older answers lack them.
 */
export type OpenCountsOf = {
  pullRequests: number;
  issues: number;
  pullRequestsMine?: number;
  issuesMine?: number;
  reviewRequests?: number;
};

/** The numbers shown: as Settings choose. */
export type ShownCounts = { pullRequests: number; issues: number; reviewRequests: number };

/** Which counts show: every open one or the user's own, and the review requests unless hidden. */
export function shownCounts(
  counts: OpenCountsOf | null | undefined,
  issueCount: string | undefined,
  prCount: string | undefined,
  reviews: boolean,
): ShownCounts | null {
  if (!counts) return null;
  return {
    pullRequests: prCount === 'mine' ? counts.pullRequestsMine ?? 0 : counts.pullRequests,
    issues: issueCount === 'mine' ? counts.issuesMine ?? 0 : counts.issues,
    reviewRequests: reviews ? counts.reviewRequests ?? 0 : 0,
  };
}

export type GitHubCountsMode = '' | 'tabs' | 'session';

/**
 * Where the session list shows a session's counts: its own choice ('off' is a no),
 * or without one ('') the one Settings make for every session.
 */
export function effectiveGitHubCounts(own: string | undefined, global: string | undefined): GitHubCountsMode {
  const mode = own === 'off' ? '' : own || global || '';
  return mode === 'tabs' || mode === 'session' ? mode : '';
}

export type PatchLine = { text: string; type: 'add' | 'remove' | 'header' | 'context' | 'meta' };

/**
 * The lines of one file's patch as GitHub gives it: hunks only, no file headers, so
 * a line starting "---" or "+++" is a change like any other.
 */
export function parsePatch(patch: string): PatchLine[] {
  return patch.split('\n').map((text) => {
    const first = text[0];
    const type = first === '+' ? 'add'
      : first === '-' ? 'remove'
        : text.startsWith('@@') ? 'header'
          : first === '\\' ? 'meta'
            : 'context';
    return { text, type };
  });
}

/** The repositories of some of a session's tabs, by window index. */
export function reposOfTabs(repos: Record<number, string> | undefined, windows: number[]): Record<number, string> {
  const out: Record<number, string> = {};
  for (const idx of windows) if (repos?.[idx]) out[idx] = repos[idx];
  return out;
}

/** The settings what is counted comes from: for every repository, and per repository. */
export type CountSettings = {
  githubIssueCount?: string;
  githubPrCount?: string;
  githubRepoCounts?: Record<string, { issues?: string; prs?: string }> | null;
};

/**
 * What one repository's counts count: its own choice ('all' or 'mine'), else the
 * setting for every repository. '' is every open one.
 */
export function repoCountModes(repo: string, settings: CountSettings): { issues: '' | 'mine'; prs: '' | 'mine' } {
  const own = settings.githubRepoCounts?.[repo.toLowerCase()];
  const pick = (mine: string | undefined, global: string | undefined): '' | 'mine' =>
    mine === 'all' ? '' : mine === 'mine' ? 'mine' : global === 'mine' ? 'mine' : '';
  return { issues: pick(own?.issues, settings.githubIssueCount), prs: pick(own?.prs, settings.githubPrCount) };
}

/** A session's numbers: each repository counted as it chooses, once, then summed. */
export function sessionShown(
  repos: Record<number, string> | undefined,
  counts: Record<string, OpenCountsOf>,
  settings: CountSettings,
  reviews: boolean,
): ShownCounts | null {
  let any = false;
  const total: ShownCounts = { pullRequests: 0, issues: 0, reviewRequests: 0 };
  for (const repo of new Set(Object.values(repos ?? {}))) {
    const modes = repoCountModes(repo, settings);
    const shown = shownCounts(counts[repo], modes.issues, modes.prs, reviews);
    if (!shown) continue;
    any = true;
    total.pullRequests += shown.pullRequests;
    total.issues += shown.issues;
    total.reviewRequests += shown.reviewRequests;
  }
  return any ? total : null;
}
