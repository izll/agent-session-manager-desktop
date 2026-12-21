/** Choosing a password to type. Pure, so what is offered can be tested alone. */

export type PasswordEntry = {
  source: string;
  id: string;
  name: string;
  username: string;
  group: string;
};

/** A search matches name, user or group, in any case. */
export function filterPasswords(entries: PasswordEntry[], query: string): PasswordEntry[] {
  const needle = query.trim().toLowerCase();
  if (!needle) return entries;
  return entries.filter((entry) =>
    `${entry.name} ${entry.username} ${entry.group}`.toLowerCase().includes(needle));
}

/** An entry the user put in front, by source and id: a rename keeps its place. */
export type PinnedPassword = { source: string; id: string; name: string };

/** One string per entry. Both parts can hold any character, so neither is glued. */
export function pinKey(source: string, id: string): string {
  return JSON.stringify([source, id]);
}

/**
 * The pinned entries listed now first, in the user's order, then the rest as they
 * came. A pin with nothing listed for it is passed over: its source is locked, or
 * the entry is gone, and the manager is where that is shown.
 */
export function orderWithPins(entries: PasswordEntry[], pinned: PinnedPassword[] | null | undefined): PasswordEntry[] {
  if (!pinned?.length) return entries;
  const byKey = new Map(entries.map((entry) => [pinKey(entry.source, entry.id), entry]));
  const first = new Set<PasswordEntry>();
  for (const pin of pinned) {
    const entry = byKey.get(pinKey(pin.source, pin.id));
    if (entry) first.add(entry);
  }
  if (!first.size) return entries;
  return [...first, ...entries.filter((entry) => !first.has(entry))];
}

/** How the entries that are not pinned are ordered. */
export type SortMode = 'alpha' | 'recent' | 'frequent' | 'source';

export const SORT_MODES: readonly SortMode[] = ['alpha', 'recent', 'frequent', 'source'];

/** How one entry has been used: when last (RFC 3339) and how often. */
export type PasswordUse = { source: string; id: string; last: string; count: number };

const byName = (a: PasswordEntry, b: PasswordEntry) => {
  const left = a.name.toLowerCase();
  const right = b.name.toLowerCase();
  return left < right ? -1 : left > right ? 1 : 0;
};

/**
 * Sources in the order the user set, each once; one not in it (a Bitwarden account
 * added since) after those that are, by what it is called, so it is shown, not lost.
 */
export function orderSources(
  sources: string[],
  order: string[] | null | undefined,
  sourceLabel: (source: string) => string = (source) => source,
): string[] {
  const present = new Set(sources);
  const placed = [...new Set((order || []).filter((source) => present.has(source)))];
  const rest = [...present].filter((source) => !placed.includes(source)).sort((a, b) => {
    const left = sourceLabel(a).toLowerCase();
    const right = sourceLabel(b).toLowerCase();
    if (left !== right) return left < right ? -1 : 1;
    // Two called the same stay apart, the same way each time.
    return a < b ? -1 : a > b ? 1 : 0;
  });
  return [...placed, ...rest];
}

/**
 * The pinned entries listed now first, in the user's order, then the rest in the
 * mode chosen: alphabetical; recently used; most used, ties by recency; or by source
 * in the order set, a source not in it last, by what it is called. Inside each, and
 * for the entries never used, alphabetical.
 *
 * Alphabetical is the order the entries came in: the backend lists them by name,
 * ignoring case, and stays the one that decides it.
 */
export function orderPasswords(
  entries: PasswordEntry[],
  pinned: PinnedPassword[] | null | undefined,
  mode: SortMode | string | null | undefined,
  usage: PasswordUse[] | null | undefined,
  sourceOrder: string[] | null | undefined,
  sourceLabel: (source: string) => string = (source) => source,
): PasswordEntry[] {
  const uses = new Map<string, { last: number; count: number }>();
  for (const use of usage || []) {
    const last = Date.parse(use.last);
    uses.set(pinKey(use.source, use.id), { last: Number.isNaN(last) ? 0 : last, count: use.count || 0 });
  }
  const useOf = (entry: PasswordEntry) => uses.get(pinKey(entry.source, entry.id));

  let compare: (a: PasswordEntry, b: PasswordEntry) => number;
  switch (mode) {
    case 'recent':
      compare = (a, b) => (useOf(b)?.last ?? -1) - (useOf(a)?.last ?? -1) || byName(a, b);
      break;
    case 'frequent':
      compare = (a, b) =>
        (useOf(b)?.count ?? 0) - (useOf(a)?.count ?? 0) ||
        (useOf(b)?.last ?? -1) - (useOf(a)?.last ?? -1) ||
        byName(a, b);
      break;
    case 'source': {
      const ranked = orderSources(entries.map((entry) => entry.source), sourceOrder, sourceLabel);
      const rank = new Map(ranked.map((source, index) => [source, index]));
      compare = (a, b) => (rank.get(a.source) ?? 0) - (rank.get(b.source) ?? 0) || byName(a, b);
      break;
    }
    default:
      return orderWithPins(entries, pinned);
  }
  return orderWithPins([...entries].sort(compare), pinned);
}

/**
 * What a pin stands for now. Locked wins over not found: an entry cannot be looked
 * for in a source that is not open.
 */
export function pinState(pin: PinnedPassword, entries: PasswordEntry[], lockedSources: string[]): 'ok' | 'locked' | 'not-found' {
  if (lockedSources.includes(pin.source)) return 'locked';
  const key = pinKey(pin.source, pin.id);
  return entries.some((entry) => pinKey(entry.source, entry.id) === key) ? 'ok' : 'not-found';
}

/**
 * Whether a tab runs an agent, which sends what it reads to a model provider.
 *
 * A terminal tab is a shell, and whatever else a custom one runs the user started
 * knowingly. Anything else gets asked about, including a tab not found, which is
 * the safer way to be wrong.
 */
export function tabRunsAgent(
  session: { agent?: string; followedWindows?: { index: number; agent?: string }[] } | null | undefined,
  windowIdx: number,
): boolean {
  if (!session) return true;
  const tab = (session.followedWindows || []).find((window) => window.index === windowIdx);
  const agent = (tab ? tab.agent : session.agent) || '';
  return agent !== 'terminal' && agent !== 'custom';
}

/** A source the user defined with two commands is named this way by the backend. */
export function isCustomSource(source: string): boolean {
  return source.startsWith('custom:');
}

/**
 * Starting points for a custom source, for tools with a list that prints one name a
 * line. Only that: nothing here is treated differently from what the user types.
 */
export const CUSTOM_SOURCE_PRESETS = [
  { name: 'gopass', list: 'gopass ls --flat', get: 'gopass show -o {name}' },
  { name: 'rbw', list: 'rbw ls', get: 'rbw get {name}' },
  { name: 'LastPass', list: 'lpass ls --format=%/as%/ag%an', get: 'lpass show --password {name}' },
] as const;

/** One Bitwarden account, with its server, is a source of its own. */
export function isBitwardenAccount(source: string): boolean {
  return source.startsWith('bitwarden:');
}

/** What a source is called: the user's name for it, or the name of its kind. */
export function sourceDisplayName(
  source: string,
  sources: { source: string; name?: string }[],
  translated: (key: string) => string,
): string {
  if (isCustomSource(source) || isBitwardenAccount(source)) {
    return sources.find((candidate) => candidate.source === source)?.name || '';
  }
  return translated(`passwords.source.${source}`);
}

const PRESS_ENTER_KEY = 'asmgr.passwords.pressEnter';

/** Whether Enter follows a password, as last set. Off until someone turns it on. */
export function loadPressEnter(): boolean {
  try {
    return localStorage.getItem(PRESS_ENTER_KEY) === 'true';
  } catch {
    return false;
  }
}

export function savePressEnter(value: boolean): void {
  try {
    localStorage.setItem(PRESS_ENTER_KEY, String(value));
  } catch {
    // Not remembered, which costs one click next time.
  }
}

