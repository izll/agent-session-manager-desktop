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

export type OpenCountsOf = { pullRequests: number; issues: number };

/**
 * A session's open pull requests and issues, summed over its tabs' repositories —
 * each repository once, however many tabs work in it. Null when none is counted.
 */
export function sessionTotals(
  repos: Record<number, string> | undefined,
  counts: Record<string, OpenCountsOf>,
): OpenCountsOf | null {
  let any = false;
  const total: OpenCountsOf = { pullRequests: 0, issues: 0 };
  for (const repo of new Set(Object.values(repos ?? {}))) {
    const found = counts[repo];
    if (!found) continue;
    any = true;
    total.pullRequests += found.pullRequests;
    total.issues += found.issues;
  }
  return any ? total : null;
}

/** One tab's open pull requests and issues: its repository's; null when not counted. */
export function tabCounts(
  repos: Record<number, string> | undefined,
  counts: Record<string, OpenCountsOf>,
  windowIdx: number,
): OpenCountsOf | null {
  const repo = repos?.[windowIdx];
  return (repo && counts[repo]) || null;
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
