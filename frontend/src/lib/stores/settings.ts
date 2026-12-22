import { get, writable } from 'svelte/store';
import * as App from '../../../wailsjs/go/main/App';
import { defaultTerminalRenderer } from '../utils/terminal';
import { reportError } from './appErrors';
import { activeProjectId } from './projects';
import { t } from '../i18n';

export type TerminalRenderer = 'canvas' | 'webgl' | 'dom';

/** Where the session's git branch is shown, if anywhere. */
export type GitBranchDisplay = 'header' | 'statusbar' | 'off';
/** Which note the notes view opens on; 'last' is the one used last. */
export type NotesDefaultScope = 'last' | 'tab' | 'session';
/** Which task list the task view opens on; 'last' is the one used last. */
export type TasksDefaultFilter = 'last' | 'all' | 'tab';

/**
 * What has to happen for a terminal selection to reach the clipboard.
 * 'shift' copies only a Shift-held drag; 'select' copies any drag.
 */
export type TerminalCopyMode = 'shift' | 'select';

/** After a restart: ask about the interrupted work, reopen it, or leave it. */
export type RestartReopen = 'ask' | 'auto' | 'off';

export interface Settings {
  /** Rebound keyboard shortcuts, keyed by shortcut id. Only what the user has
   *  changed — see stores/shortcuts.ts. */
  shortcutOverrides?: Record<string, unknown>;
  /** Height in px of the diff shown above a view. Pixels, not a fraction: the
   *  pane below is a terminal measured in whole rows. */
  diffAboveHeight?: number;
  /** Show a change inside the whole file rather than only its hunks. Absent
   *  means on: the default is the fuller view. */
  /** Inverted: whole-file is the default, so only the opt-out is stored. */
  diffHunksOnly?: boolean;
  /** Show a diff as two aligned columns rather than one with markers. */
  diffSideBySide?: boolean;
  /** The file the diff had open, per session, so a tab switch resumes. */
  diffLastFile?: Record<string, string>;
  compactList: boolean;
  hideStatusLines: boolean;
  showAgentIcons: boolean;
  // Usage rings in the sidebar. Off by default, and off means nothing is
  // fetched: the Claude figure is a live request against the user's own limit.
  showClaudeFiveHourRing: boolean;
  showClaudeSevenDayRing: boolean;
  showCodexUsageRing: boolean;
  showGeminiUsageRing: boolean;
  /** Leave dictated text in the composer instead of submitting it. */
  sortByActivity: boolean;
  /** Sidebar filter: hide the sessions that are not running. */
  sidebarHideInactive: boolean;
  /** Sidebar filter: only sessions active in this many days; 0 is off. */
  sidebarActiveWithinDays: number;
  /** The sidebar's favourites section folded down to its header. */
  favoritesCollapsed: boolean;
  dictationSendWithoutEnter: boolean;
  /**
   * Let Codex run on its shared background server. Off by default: asmgr then
   * starts it with --no-daemon, because in daemon mode Codex ignores the
   * bypass (YOLO) flag and the server sometimes fails to start.
   */
  codexUseDaemon: boolean;
  /** YOLO shows unless hidden; the resume marker is opt-in. */
  hideYoloBadge: boolean;
  showResumeBadge: boolean;
  /** Hides the marker on tabs that run on a server. Shown by default. */
  hideRemoteBadge: boolean;
  /** Hides the marker on tabs whose agent has an update waiting. Shown by default. */
  showUpdateBadge: boolean;
  hideTabUpdateBadge: boolean;
  splitView: boolean;
  markedSessionId: string;
  /** Session selected when the app last closed, so it reopens there. */
  lastSessionId: string;
  /**
   * Start in the session that was open at shutdown instead of on the
   * dashboard. Off by default — the dashboard is the neutral starting point.
   */
  restoreLastSession: boolean;
  /**
   * What happens on launch to the sessions a reboot (or a lost tmux server)
   * interrupted. Asks by default.
   */
  restartReopen: RestartReopen;
  /** On quitting, with sessions running here: '' asks, 'stop' or 'keep'. */
  quitStopsSessions: '' | 'stop' | 'keep';
  /** How the status bar shows the tab's model: '' highlighted, 'plain' or 'off'. */
  statusModelDisplay: '' | 'plain' | 'off';
  /** Hides the reasoning effort beside the model. */
  statusHideEffort: boolean;
  /** Where the pull requests and issues open from: '' the view bar, 'icons' two buttons on its right. */
  githubPlacement: '' | 'icons';
  /** Hides the open counts beside them. */
  githubHideCounts: boolean;
  /** Where the session list shows them for a session that does not choose: '' not, 'tabs', 'session'. */
  githubSessionCounts: '' | 'tabs' | 'session';
  /** Leaves a count of open issues uncoloured; by default one above zero stands out. */
  githubPlainIssues: boolean;
  /** What the counts count: '' every open one, 'mine' issues assigned to you, pull requests you opened. */
  githubIssueCount: '' | 'mine';
  githubPrCount: '' | 'mine';
  /** Hides the count of pull requests waiting for your review. */
  githubHideReviews: boolean;
  /** Per repository ("owner/repo"): 'all' or 'mine', over the two settings above. */
  githubRepoCounts: Record<string, { issues?: 'all' | 'mine'; prs?: 'all' | 'mine' }>;
  /** Per repository (lower case): what is told of it as it comes. Changed only through
   *  SetGitHubWatchField and read back (stores/githubWatch.ts); a save leaves it as it is. */
  githubWatch: Record<string, { issues?: 'all' | 'mine'; prs?: 'all' | 'mine'; reviews?: boolean }>;
  markedWindowIdx: number;
  language: string;
  /** Interface accent colour id (see uiThemes.ts). */
  uiTheme: string;
  /** Custom accent hex, used when uiTheme is 'custom'. */
  uiAccent: string;
  /** Interface background id (see uiThemes.ts). */
  uiBackground: string;
  /** Custom background hex, used when uiBackground is 'custom'. */
  uiBackgroundColor: string;
  /** Notes editor background id (see notesColors.ts); '' = the default look. */
  notesBackground: string;
  /** Custom notes background hex, used when notesBackground is 'custom'. */
  notesBackgroundColor: string;
  /** Notes text colour id; '' = Auto, worked out from the background. */
  notesText: string;
  /** Custom notes text hex, used when notesText is 'custom'. */
  notesTextColor: string;
  terminalRenderer: TerminalRenderer;
  /**
   * Terminal font stack. Empty means the built-in default.
   *
   * Worth choosing rather than fixing: the default names JetBrains Mono first,
   * which is installed on none of the machines this was tested on, so everyone
   * silently gets a fallback — and which fallback decides whether accents and
   * box-drawing characters render at all.
   */
  terminalFontFamily: string;
  /** What a plain terminal tab runs. Empty means the system default. */
  terminalShell: string;
  /** Where the dictation buffer window was left, in pixels. Absent until it
   *  has been moved or resized once. */
  dictationBuffer?: { x: number; y: number; w: number; h: number } | null;
  /** What this platform offers for terminalShell; supplied by the backend. */
  shellChoices?: Array<{ command: string; label: string }>;
  /**
   * Whether a plain drag copies to the clipboard, or only a Shift-held one.
   * Defaults to 'shift': copying is bound to mouseup either way, never to
   * selection changes, because output-driven clipboard writes freeze WebKit.
   */
  terminalCopyMode: TerminalCopyMode;
  /** Copy terminal text as on screen; off, Claude Code's wrap and margin go. */
  terminalCopyKeepLayout: boolean;
  /** The agents whose tabs the cleaning applies to. */
  terminalCopyCleanAgents: string[];
  /** Where to show the session's git branch; 'header' by default. */
  gitBranchDisplay: GitBranchDisplay;
  notesDefaultScope: NotesDefaultScope;
  tasksDefaultFilter: TasksDefaultFilter;
  /** Show the diff's file list as a directory tree instead of a flat list. */
  diffFlatFileList: boolean;
  /**
   * Days a deleted session or tab stays in the trash. 0 means the backend
   * default, and "keep everything" is a negative — 0 was already taken by
   * "unset", which every config predating this setting reports.
   */
  trashRetentionDays: number;
  /**
   * Delete a repository's git checkpoints this many days old whenever a new
   * one is taken. 0 is off, the default; the newest few are always kept.
   */
  checkpointAutoPruneDays: number;
  /**
   * Show the experimental Task Master panel. Off unless asked for: opening it
   * runs `npx task-master-ai`, which installs the package on a machine that
   * doesn't have it.
   */
  taskMasterEnabled: boolean;
  /** Default terminal font size in px; 0 means the built-in default. */
  terminalFontSize: number;
  /** Same again for agent tabs; the two never fall back to each other. */
  agentFontSize: number;
  /** Hide the Terminal/Notes/Tasks bar under the tabs. */
  hideViewBar: boolean;
  agentHideViewBar: boolean;
  /** The view bar's order for tabs without one of their own; null is the default. */
  viewOrder: string[] | null;
  /** What dragging a view in the bar changes; '' asks each time. */
  viewOrderDrag: '' | 'global' | 'tab';
  /** Same again for the bottom bar (path + agent badge). */
  hideStatusBar: boolean;
  agentHideStatusBar: boolean;
  notifyOnWaiting: boolean;
  notifyDesktop: boolean;
  notifyNtfy: boolean;
  ntfyUrl: string;
  /** Command for "open in editor"; empty means detect VS Code or a fork. */
  externalEditor: string;
  /** Where the New Session dialog last made a new folder; '' until it has. */
  newFolderBase: string;
  terminalTheme: string;
  agentTerminalThemes?: Record<string, string>;
  customTerminalThemes?: Array<{ id: string; name: string; colors: Record<string, string> }>;
}

function defaultSettings(): Settings {
  return {
    compactList: false,
    hideStatusLines: false,
    showAgentIcons: true,
    showClaudeFiveHourRing: false,
    showClaudeSevenDayRing: false,
    showCodexUsageRing: false,
    showGeminiUsageRing: false,
    sortByActivity: false,
    sidebarHideInactive: false,
    sidebarActiveWithinDays: 0,
    favoritesCollapsed: false,
    dictationSendWithoutEnter: false,
    codexUseDaemon: false,
    hideYoloBadge: false,
    showResumeBadge: false,
    hideRemoteBadge: false,
    showUpdateBadge: false,
    hideTabUpdateBadge: false,
    splitView: false,
    markedSessionId: '',
    lastSessionId: '',
    restoreLastSession: false,
    restartReopen: 'ask',
    quitStopsSessions: '',
    statusModelDisplay: '',
    statusHideEffort: false,
    githubPlacement: '',
    githubHideCounts: false,
    githubSessionCounts: '',
    githubPlainIssues: false,
    githubIssueCount: '',
    githubPrCount: '',
    githubHideReviews: false,
    githubRepoCounts: {},
    githubWatch: {},
    markedWindowIdx: 0,
    language: 'en',
    uiTheme: 'violet',
    uiAccent: '#8b5cf6',
    uiBackground: 'midnight',
    uiBackgroundColor: '#0d0d1a',
    notesBackground: '',
    notesBackgroundColor: '#f4ecd8',
    notesText: '',
    notesTextColor: '#1f2937',
    // Platform-dependent; see defaultTerminalRenderer(). A saved setting
    // overrides this, so it only decides what a fresh install starts with.
    terminalRenderer: defaultTerminalRenderer(),
    terminalFontFamily: '',
    terminalShell: '',
    terminalCopyMode: 'shift',
    terminalCopyKeepLayout: false,
    terminalCopyCleanAgents: ['claude', 'codex'],
    gitBranchDisplay: 'header',
    notesDefaultScope: 'last',
    tasksDefaultFilter: 'last',
    diffFlatFileList: false,
    trashRetentionDays: 0,
    checkpointAutoPruneDays: 0,
    taskMasterEnabled: false,
    terminalFontSize: 0,
    agentFontSize: 0,
    hideViewBar: false,
    agentHideViewBar: false,
    viewOrder: null,
    viewOrderDrag: '',
    hideStatusBar: false,
    agentHideStatusBar: false,
    notifyOnWaiting: false,
    notifyDesktop: true,
    notifyNtfy: false,
    ntfyUrl: '',
    externalEditor: '',
    newFolderBase: '',
    terminalTheme: 'asmgr',
    agentTerminalThemes: {},
    customTerminalThemes: [],
  };
}

export const settings = writable<Settings>(defaultSettings());

let saveQueue: Promise<void> = Promise.resolve();
let settingsRevision = 0;
let settingsContextGeneration = 0;
let settingsLoadGeneration = 0;
// The initial defaults are a valid fresh-install snapshot. Project
// invalidation and a failed authoritative read flip this false.
let settingsContextReady = true;
let settingsReadyLoad: Promise<boolean> | null = null;

/** Invalidate reads/writes captured under the backend's previous project. */
export function invalidateSettingsContext() {
  settingsContextGeneration++;
  settingsLoadGeneration++;
  settingsContextReady = false;
  settingsReadyLoad = null;
  // SaveSettings writes a whole snapshot. If the replacement project's read
  // fails, retaining the old project's object would let the next single
  // toggle overwrite every replacement-project preference with old values.
  settings.set(defaultSettings());
}

export async function loadSettings(expectedRevision?: number): Promise<boolean> {
  const context = settingsContextGeneration;
  const generation = ++settingsLoadGeneration;
  try {
    const data = await App.GetSettings();
    if (context !== settingsContextGeneration || generation !== settingsLoadGeneration) return false;
    if (expectedRevision !== undefined && expectedRevision !== settingsRevision) return false;
    if (data) {
      const loaded = data as Settings;
      // An unset renderer must fall back to the per-platform default rather
      // than to an empty string: the backend leaves it empty when the user has
      // never chosen one, and an empty value here would override
      // defaultTerminalRenderer() with nothing.
      if (!loaded.terminalRenderer) {
        loaded.terminalRenderer = defaultTerminalRenderer();
      }
      settings.set(loaded);
      void App.LogFrontend(`[settings] renderer=${loaded.terminalRenderer}`);
    }
    settingsContextReady = true;
    return true;
  } catch (e) {
    console.error('Failed to load settings:', e);
    if (context === settingsContextGeneration && generation === settingsLoadGeneration) {
      settingsContextReady = false;
      reportError(get(t)('error.settingsLoadFailed', { error: String(e) }));
    }
    return false;
  }
}

async function ensureSettingsReady(): Promise<boolean> {
  if (settingsContextReady) return true;
  if (settingsReadyLoad) return settingsReadyLoad;
  const load = loadSettings();
  settingsReadyLoad = load;
  try {
    return await load;
  } finally {
    if (settingsReadyLoad === load) settingsReadyLoad = null;
  }
}

export async function saveSettings(newSettings: Partial<Settings>, expectedProjectId = get(activeProjectId)) {
  const requestedContext = settingsContextGeneration;
  // After a replacement-project read failure even the defaults are only a
  // placeholder, not an authoritative full snapshot. Retry the read once and
  // refuse the whole-object write if it is still unavailable or the project
  // changed while waiting.
  if (!await ensureSettingsReady() || requestedContext !== settingsContextGeneration ||
      expectedProjectId !== get(activeProjectId)) return;
  const revision = ++settingsRevision;
  const context = settingsContextGeneration;
  let updated!: Settings;
  settings.update(s => {
    updated = { ...s, ...newSettings };
    return updated;
  });
  const save = saveQueue
    .catch(() => {})
    // A queued snapshot from the project that was left must never be written
    // through the backend's new implicit project target.
    .then(() => context === settingsContextGeneration
      ? App.SaveSettings(updated as any, expectedProjectId)
      : undefined);
  saveQueue = save;
  try {
    await save;
  } catch (e) {
    console.error('Failed to save settings:', e);
    // Reload puts the UI back to what is actually stored, which without a word
    // looks like the app undoing the user's change by itself — worse than the
    // failure, because it reads as the app being broken rather than the save.
    reportError(get(t)('error.settingsSaveFailed', { error: String(e) }));
    // A newer optimistic edit either has a queued save or has already won.
    // Its UI must not be overwritten by a recovery read started for this
    // failed, older save; loadSettings checks again after its own await.
    await loadSettings(revision);
  }
}

export async function flushSettingsSaves() {
  // A save can be appended while the currently observed promise is settling.
  // Drain until the tail stays stable, which is what project switch and quit
  // need before changing/destroying the backend target.
  while (true) {
    const pending = saveQueue;
    await pending.catch(() => {});
    if (pending === saveQueue) return;
  }
}
