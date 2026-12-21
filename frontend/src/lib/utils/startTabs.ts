/**
 * Starting several stopped tabs at once.
 *
 * When more than one tab of a session is stopped, Start asks whether only the
 * tab on screen should start or a chosen set of them. These helpers decide
 * which tabs are stopped, whether there is anything to ask, and in which order
 * the chosen ones start. The window index of the session's own agent is 0, as
 * everywhere else in the frontend.
 */

export type StartableTab = { index: number; name: string; agent: string; current: boolean };

type FollowedTab = { index: number; name?: string; agent?: string; stopped?: boolean };
type SessionLike = {
  name?: string;
  agent?: string;
  status?: string;
  mainWindowStopped?: boolean;
  followedWindows?: FollowedTab[] | null;
  tabOrder?: number[] | null;
};
type LiveWindow = { Index: number; Name?: string; Agent?: string; Dead?: boolean };

const MAIN_WINDOW = 0;

/**
 * The tabs Start could start, in the order the tab bar shows them.
 *
 * A running session: the tabs that are stopped — the main window by its stored
 * flag, a followed tab by its own, and any whose pane has died (a shell left
 * with Ctrl+D leaves the stored flag untouched). A stopped session: every tab,
 * since none of them runs. One entry per window index.
 */
export function stoppedTabs(session: SessionLike, liveWindows: LiveWindow[], currentIdx: number): StartableTab[] {
  const followed = new Map<number, FollowedTab>();
  for (const fw of session.followedWindows ?? []) {
    if (fw.index !== MAIN_WINDOW && !followed.has(fw.index)) followed.set(fw.index, fw);
  }
  const describe = (index: number, live?: LiveWindow): StartableTab => {
    if (index === MAIN_WINDOW) {
      return { index, name: session.name || live?.Name || '', agent: session.agent || live?.Agent || '', current: index === currentIdx };
    }
    const fw = followed.get(index);
    return {
      index,
      name: fw?.name || live?.Name || `Tab ${index}`,
      agent: fw?.agent || live?.Agent || session.agent || '',
      current: index === currentIdx,
    };
  };

  if (session.status !== 'running') {
    const indexes = inTabOrder([MAIN_WINDOW, ...followed.keys()], session.tabOrder);
    return indexes.map((index) => describe(index));
  }

  const out: StartableTab[] = [];
  const seen = new Set<number>();
  const consider = (index: number, live?: LiveWindow) => {
    if (seen.has(index)) return;
    seen.add(index);
    const stopped = live?.Dead
      || (index === MAIN_WINDOW ? !!session.mainWindowStopped : !!followed.get(index)?.stopped);
    if (stopped) out.push(describe(index, live));
  };
  for (const live of liveWindows) consider(live.Index, live);
  // A stopped tab the window list did not report is still a stopped tab.
  if (!seen.has(MAIN_WINDOW)) consider(MAIN_WINDOW);
  for (const index of followed.keys()) consider(index);
  return out;
}

/**
 * The order the chosen tabs start in: the current tab first if it was chosen —
 * in a stopped session the first one starts the session — then ascending.
 */
export function startOrder(chosen: number[], currentIdx: number): number[] {
  const rest = [...new Set(chosen)].filter((index) => index !== currentIdx).sort((a, b) => a - b);
  return chosen.includes(currentIdx) ? [currentIdx, ...rest] : rest;
}

/**
 * Whether Start has a question to ask.
 *
 * 'running': a running session whose tab on screen is stopped along with at
 * least one other. 'stopped': a stopped session with more than one tab. One
 * stopped tab asks nothing, as before.
 */
export function needsQuestion(session: SessionLike, stopped: StartableTab[]): 'none' | 'running' | 'stopped' {
  if (stopped.length < 2) return 'none';
  if (session.status === 'running') return stopped.some((tab) => tab.current) ? 'running' : 'none';
  return 'stopped';
}

// The tab bar's order (see tabOrder.ts; repeated here so the helper stays
// importable on its own): indexes the saved order names first, the rest after.
function inTabOrder(indexes: number[], tabOrder: number[] | null | undefined): number[] {
  if (!tabOrder || tabOrder.length === 0) return indexes;
  const position = new Map<number, number>();
  tabOrder.forEach((index, pos) => position.set(index, pos));
  const at = (index: number) => position.get(index) ?? Number.MAX_SAFE_INTEGER;
  return [...indexes].sort((a, b) => at(a) - at(b));
}
