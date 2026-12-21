<script lang="ts">
  import { claimKeyForDialog } from '../../utils/dialogKeys';
  /**
   * Browsing a repository's history.
   *
   * Three panes, left to right: which branch, which commit, and what it
   * changed. That last pane is the same shape as the diff view — a file tree
   * beside the selected file's diff — because it is the same question asked of
   * a commit rather than of the working tree, and answering it differently
   * would mean learning the layout twice.
   *
   * Loaded a page at a time. A repository of any age holds tens of thousands
   * of commits, and reading them all to show the twenty on screen would make
   * opening this a visible pause.
   */
  import { createEventDispatcher, onDestroy, tick } from 'svelte';
  import * as App from '../../../../wailsjs/go/main/App';
  import type { main, session } from '../../../../wailsjs/go/models';
  import { t, locale } from '../../i18n';
  import { autoFocusDialog } from '../../utils/dialogActions';
  import { buildFileTree, flattenTree, type TreeRow } from '../../utils/fileTree';
  import { highlightLine } from '../../utils/highlightLine';
  import { cachedLanguage, loadLanguage } from '../../utils/codemirror';
  import SideBySideDiff from '../MainPanel/SideBySideDiff.svelte';
  import DiffFindBar from '../MainPanel/DiffFindBar.svelte';
  import {
    diffLineText,
    findMarkClass,
    findMatches,
    keepMatch,
    markDiffLine,
    stepMatch,
  } from '../../utils/diffFind';
  import { hasOneSide } from '../../utils/sideBySide';
  import { settings, saveSettings } from '../../stores/settings';
  import DialogCloseButton from '../common/DialogCloseButton.svelte';
  import BranchMarks from './BranchMarks.svelte';
  import { branchWithoutRemote, groupByRemote } from '../../utils/remoteBranches';
  import { relativeTime } from '../../utils/githubView';
  import { describeBackendError } from '../../utils/backendError';
  import { revalidateGitBranch } from '../../stores/gitBranch';
  import { describeGitOpError } from '../../utils/gitOpError';
  import { errorKey, errorDetail } from '../../utils/gitOps';

  export let show = false;
  export let projectId = '';
  export let sessionId = '';
  export let windowIdx = 0;
  /** The working directory whose history this is. */
  export let path = '';

  type RepositoryTarget = {
    key: string;
    projectId: string;
    sessionId: string;
    windowIdx: number;
    root: string;
  };

  $: repositoryKey = `${projectId}\x1f${sessionId}\x1f${windowIdx}\x1f${path}`;
  let activeRepositoryTarget: RepositoryTarget | null = null;

  function targetIsCurrent(target: RepositoryTarget, repository: number): boolean {
    return show && target.key === repositoryKey && repository === repositoryGeneration;
  }

  const dispatch = createEventDispatcher();

  let branches: main.GitBranchEntry[] = [];
  /** Empty means the current checkout, which is what opens first. */
  let branch = '';
  let currentBranch = '';

  /**
   * The remote's branches, under the local ones. Read when the repository
   * opens and after a fetch — never fetched by opening the dialog: that is
   * network, and only the user knows whether now is a good time for it.
   */
  let remoteBranches: main.GitRemoteBranch[] = [];
  let remoteRepository = false;
  let remoteFetchedAt = '';
  let remoteTruncated = false;
  let fetching = false;
  let fetchErrors: { remote: string; error: string }[] = [];
  let fetchGeneration = 0;

  /**
   * Merging the selected branch into the current one, and checking a remote
   * branch out. One at a time; what happened, or why not, shows above the
   * panes.
   */
  let opBusy = false;
  let opNotice = '';
  let opError = '';
  /** The files a merge stopped on. The merge is left in progress until it is
   *  aborted here or finished elsewhere. */
  let mergeConflicts: string[] = [];
  /** A remote branch could not be checked out because a local branch of its
   *  name exists; that one is offered instead. */
  let existingLocal = '';

  let commits: main.GitCommit[] = [];
  let hasMore = false;
  // Commits of the whole branch on no remote branch yet — not only the loaded
  // pages', so the title can say it before the list is scrolled that far.
  let unpushedTotal = 0;
  let nextSkip = 0;
  let loading = false;
  let loadingMore = false;
  let error = '';

  let selectedHash = '';
  let files: session.DiffFileSummary[] = [];
  let selectedPath = '';
  let diff: session.DiffFile | null = null;
  let filesLoading = false;
  let diffLoading = false;
  let repositoryGeneration = 0;
  let historyGeneration = 0;
  let commitGeneration = 0;
  let diffGeneration = 0;

  let listEl: HTMLDivElement | null = null;
  let collapsed = new Set<string>();

  /**
   * The panes fold away leftwards and the dialog can fill the window, because
   * this is read at two different distances: skimming what happened lately
   * needs the commit list, and reading one change needs the diff and nothing
   * else. Folding a pane rather than shrinking it keeps the space it used.
   */
  let branchesCollapsed = false;
  let commitsCollapsed = false;
  let messageCollapsed = false;
  let maximised = false;

  /** Whole file rather than a few lines either side of the change: seeing
   *  three lines of context says what changed, not what it changed within. */
  let wholeFile = false;

  /**
   * Two aligned columns rather than one with markers. Shares the setting with
   * the diff view: it is one preference about how a diff is read, not two.
   */
  $: sideBySideChosen = $settings.diffSideBySide === true;
  /**
   * What is on screen: a file the commit added or deleted has only one side,
   * and two columns would show it beside an empty one. The toggle keeps
   * showing the choice, which the next modified file gets.
   *
   * The loaded diff is asked only once it is this file's — the previous one
   * stays in place while the next loads — and the list's summary before that.
   */
  $: selectedSummary = files.find((file) => file.path === selectedPath) ?? null;
  $: sideBySide = sideBySideChosen &&
    !hasOneSide(diff && diff.path === selectedPath ? diff : selectedSummary);

  // Pane widths, dragged by the splitters between them.
  let branchWidth = 190;
  let commitWidth = 340;
  let treeWidth = 280;

  const MIN_PANE = 120;

  /**
   * The dialog's own size, once it has been resized by its corner.
   *
   * Null until then, which leaves the CSS default in force rather than pinning
   * the dialog to whatever px that default happened to compute to. Maximising
   * ignores both and fills the window.
   *
   * Not remembered between openings: it is an adjustment made while reading one
   * commit, like the pane widths beside it.
   */
  let dialogWidth: number | null = null;
  let dialogHeight: number | null = null;

  /** Small enough to be a mistake rather than an intent — below this the three
   *  panes have nothing left to show. */
  const MIN_DIALOG_WIDTH = 640;
  const MIN_DIALOG_HEIGHT = 360;

  let dialogEl: HTMLDivElement | null = null;
  let resizingDialog = false;
  let activeDocumentDragCleanup: (() => void) | null = null;

  function beginDocumentDrag(move: (event: MouseEvent) => void, finished: () => void = () => {}) {
    activeDocumentDragCleanup?.();
    const end = () => {
      document.removeEventListener('mousemove', move);
      document.removeEventListener('mouseup', end);
      if (activeDocumentDragCleanup === end) activeDocumentDragCleanup = null;
      finished();
    };
    activeDocumentDragCleanup = end;
    document.addEventListener('mousemove', move);
    document.addEventListener('mouseup', end);
  }

  /**
   * Drag the bottom-right corner to size the dialog.
   *
   * Maximising was the only way to make it bigger, and that is all or nothing:
   * a window-filling dialog is too much when the point is to read one commit
   * beside the app, and the default was too little for a wide diff.
   */
  function startDialogResize(e: MouseEvent) {
    if (!dialogEl) return;
    e.preventDefault();
    e.stopPropagation();
    resizingDialog = true;

    // Measured rather than read from the state: until the first drag the size
    // comes from the CSS, and there is no number here to start from.
    const box = dialogEl.getBoundingClientRect();
    const startX = e.clientX;
    const startY = e.clientY;
    const startW = box.width;
    const startH = box.height;

    // Dragged past the viewport the dialog would grow beyond the screen, with
    // its own corner off it — and nothing left to grab to bring it back.
    //
    // The full viewport, not the 96vw/88vh the default is capped at: those caps
    // are what makes the default a dialog rather than a window, and a drag is
    // the user saying they want more than the default. Held back by 8px so the
    // dialog still reads as sitting on the app rather than replacing it —
    // maximising is what fills the screen outright.
    const maxW = window.innerWidth - 8;
    const maxH = window.innerHeight - 8;

    const move = (ev: MouseEvent) => {
      // Centred by the overlay's flexbox, so the far edge moves at twice the
      // pointer: the width has to grow by two pixels for the corner to keep up
      // with one pixel of travel.
      dialogWidth = Math.min(maxW, Math.max(MIN_DIALOG_WIDTH, startW + (ev.clientX - startX) * 2));
      dialogHeight = Math.min(maxH, Math.max(MIN_DIALOG_HEIGHT, startH + (ev.clientY - startY) * 2));
    };
    beginDocumentDrag(move, () => { resizingDialog = false; });
  }

  /** Double-click the corner to get the default size back. */
  function resetDialogSize() {
    dialogWidth = null;
    dialogHeight = null;
  }

  // A resized dialog keeps its size; maximising overrides it, and restoring
  // brings it back rather than dropping to the default.
  $: dialogSizeStyle =
    !maximised && dialogWidth !== null && dialogHeight !== null
      ? `width: ${dialogWidth}px; max-width: ${dialogWidth}px; height: ${dialogHeight}px`
      : '';

  $: selectedCommit = commits.find((c) => c.hash === selectedHash) ?? null;

  /**
   * The header carries what the folded panes would have shown.
   *
   * Fold the branches away and it names the branch; fold the commit list too
   * and it adds the commit. They are what you lose first, so they come back
   * here rather than leaving the dialog unable to say what is on screen.
   */
  $: headerTitle = [
    $t('history.title'),
    branchesCollapsed ? (branch || currentBranch) : '',
    commitsCollapsed ? (selectedCommit?.subject ?? '') : '',
  ].filter(Boolean).join(' - ');

  function startPaneDrag(e: MouseEvent, which: 'branch' | 'commit' | 'tree') {
    e.preventDefault();
    const startX = e.clientX;
    const startW = which === 'branch' ? branchWidth : which === 'commit' ? commitWidth : treeWidth;

    const move = (ev: MouseEvent) => {
      const next = Math.max(MIN_PANE, startW + ev.clientX - startX);
      if (which === 'branch') branchWidth = next;
      else if (which === 'commit') commitWidth = next;
      else treeWidth = next;
    };
    beginDocumentDrag(move);
  }

  /**
   * How tall the commit message pane is.
   *
   * A fixed 86px was enough for a subject line and little else, so a message
   * with a real body — the ones worth reading — had to be scrolled a few lines
   * at a time while most of the window sat empty below it.
   *
   * Remembered for the session rather than saved: it is a working adjustment
   * made while reading one commit, not a preference.
   */
  let messageHeight = 86;
  const MIN_MESSAGE_HEIGHT = 48;

  function startMessageDrag(e: MouseEvent) {
    e.preventDefault();
    const startY = e.clientY;
    const startH = messageHeight;

    const move = (ev: MouseEvent) => {
      // Capped against the window as well as the minimum: dragged past the
      // bottom, the pane would push the file list and the diff off the dialog
      // entirely, with no way back except closing it.
      const most = Math.max(MIN_MESSAGE_HEIGHT, window.innerHeight - 320);
      messageHeight = Math.min(most, Math.max(MIN_MESSAGE_HEIGHT, startH + ev.clientY - startY));
    };
    beginDocumentDrag(move);
  }

  /** Double-click resets it, which is quicker than dragging back by eye. */
  function resetMessageHeight() {
    messageHeight = 86;
  }

  // Reopen whenever the dialog is shown OR the path changes underneath it.
  //
  // The path follows the selected session, so switching to a tab in another
  // repository has to reload the history rather than leave the previous one on
  // screen. Tracked against the path last opened, because this block also runs
  // for unrelated state and would otherwise reload on every keystroke.
  let openedRepositoryKey = '';
  $: if (show && sessionId && path && repositoryKey !== openedRepositoryKey) {
    openedRepositoryKey = repositoryKey;
    void open({ key: repositoryKey, projectId, sessionId, windowIdx, root: path });
  }
  // Forget it on close, so reopening on the same session loads afresh rather
  // than showing whatever was left from last time.
  $: if (!show && openedRepositoryKey) {
    openedRepositoryKey = '';
    activeRepositoryTarget = null;
    invalidateRequests();
  }

  function invalidateRequests() {
    repositoryGeneration++;
    historyGeneration++;
    commitGeneration++;
    diffGeneration++;
    fetchGeneration++;
    fetching = false;
    loading = false;
    loadingMore = false;
    filesLoading = false;
    diffLoading = false;
  }

  async function open(target: RepositoryTarget) {
    activeRepositoryTarget = target;
    const repository = ++repositoryGeneration;
    historyGeneration++;
    commitGeneration++;
    diffGeneration++;
    error = '';
    // Everything below belongs to the repository being left. The branch matters
    // most: it is passed to GetGitHistory, and carrying a branch name from the
    // previous repository asks the new one for history it does not have.
    branch = '';
    branches = [];
    currentBranch = '';
    remoteBranches = [];
    remoteRepository = false;
    remoteFetchedAt = '';
    remoteTruncated = false;
    fetchGeneration++;
    fetching = false;
    fetchErrors = [];
    opNotice = '';
    opError = '';
    mergeConflicts = [];
    existingLocal = '';
    commits = [];
    unpushedTotal = 0;
    selectedHash = '';
    files = [];
    selectedPath = '';
    diff = null;
    await Promise.all([
      loadBranches(target, repository),
      loadRemoteBranches(target, repository),
      loadHistory(true, target, repository),
    ]);
  }

  async function loadRemoteBranches(target: RepositoryTarget, repository: number) {
    try {
      const list = await App.ListGitRemoteBranches(target.sessionId, target.windowIdx, target.root);
      if (!targetIsCurrent(target, repository)) return;
      remoteRepository = !!list?.repository;
      remoteBranches = list?.branches ?? [];
      remoteFetchedAt = list?.fetchedAt ?? '';
      remoteTruncated = !!list?.truncated;
    } catch (e) {
      if (!targetIsCurrent(target, repository)) return;
      console.error('Reading the remote branches failed:', e);
      remoteBranches = [];
    }
  }

  /**
   * "Refresh from remote": fetch every remote, then read both lists again —
   * the local rows' ↓ counts move with the fetch — and let the badge re-read
   * its own (the backend has dropped its cached answer).
   *
   * A remote branch on screen that the fetch pruned would leave the history
   * asking for a branch that is gone, so the view goes back to the checkout.
   */
  async function fetchRemotes() {
    const target = activeRepositoryTarget;
    if (!target || fetching) return;
    const repository = repositoryGeneration;
    const generation = ++fetchGeneration;
    const viewedBranch = branch;
    const viewingRemote = remoteBranches.some((b) => b.name === viewedBranch);
    fetching = true;
    fetchErrors = [];
    try {
      const results = (await App.FetchGitRemotes(target.sessionId, target.windowIdx, target.root)) ?? [];
      if (!targetIsCurrent(target, repository) || generation !== fetchGeneration) return;
      fetchErrors = results.filter((r) => r.error);
      await Promise.all([
        loadBranches(target, repository),
        loadRemoteBranches(target, repository),
      ]);
      if (!targetIsCurrent(target, repository) || generation !== fetchGeneration) return;
      void revalidateGitBranch();
      // Only if the user is still on it: another branch picked meanwhile stays.
      if (viewingRemote && branch === viewedBranch) {
        const stillThere = remoteBranches.some((b) => b.name === viewedBranch);
        await changeBranch(stillThere ? viewedBranch : '');
      }
    } catch (e) {
      if (!targetIsCurrent(target, repository) || generation !== fetchGeneration) return;
      fetchErrors = [{ remote: '', error: describeBackendError(e) }];
    } finally {
      if (generation === fetchGeneration) fetching = false;
    }
  }

  /** How long ago, in the interface's language. The locale is an argument so
   *  the markup re-runs this when the language changes. */
  function ago(iso: string, language: string): string {
    return iso ? relativeTime(iso, new Date(), language || 'en') : '';
  }

  async function loadBranches(target: RepositoryTarget, repository: number) {
    try {
      const list = await App.ListGitBranches(target.sessionId, target.windowIdx, target.root);
      if (!targetIsCurrent(target, repository)) return;
      const nextBranches = list?.branches ?? [];
      branches = nextBranches;
      currentBranch = nextBranches.find((b) => b.current)?.name ?? '';
    } catch (e) {
      if (!targetIsCurrent(target, repository)) return;
      console.error('Reading the branch list failed:', e);
      branches = [];
    }
  }

  async function loadHistory(
    reset: boolean,
    target = activeRepositoryTarget,
    repository = repositoryGeneration,
  ) {
    if (!target) return;
    const generation = ++historyGeneration;
    const targetBranch = branch;
    const skip = reset ? 0 : nextSkip;
    if (reset) {
      commitGeneration++;
      diffGeneration++;
      loading = true;
      commits = [];
      unpushedTotal = 0;
      nextSkip = 0;
      selectedHash = '';
      files = [];
      diff = null;
      selectedPath = '';
    } else {
      loadingMore = true;
    }

    try {
      const page = await App.GetGitHistory(
        target.sessionId, targetBranch, skip, target.windowIdx, target.root,
      );
      if (!targetIsCurrent(target, repository) ||
          generation !== historyGeneration || branch !== targetBranch) return;
      if (!page?.repository) {
        error = $t('history.notARepository');
        commits = [];
        return;
      }
      error = '';
      commits = reset ? (page.commits ?? []) : [...commits, ...(page.commits ?? [])];
      if (reset) unpushedTotal = page.unpushed ?? 0;
      hasMore = page.hasMore;
      nextSkip = page.skip;
      if (reset && commits.length > 0) void selectCommit(commits[0].hash, target, repository);
    } catch (e: any) {
      if (!targetIsCurrent(target, repository) ||
          generation !== historyGeneration || branch !== targetBranch) return;
      error = String(e?.message ?? e);
    } finally {
      if (generation === historyGeneration) {
        loading = false;
        loadingMore = false;
      }
    }
  }

  /** Loads the next page as the list nears its end, rather than on a button:
   *  scrolling is how you move through history, so it should not stop. */
  function onListScroll() {
    if (!listEl || !hasMore || loadingMore || loading) return;
    const remaining = listEl.scrollHeight - listEl.scrollTop - listEl.clientHeight;
    if (remaining < 400) void loadHistory(false);
  }

  async function changeBranch(name: string) {
    branch = name;
    await loadHistory(true, activeRepositoryTarget, repositoryGeneration);
  }

  /**
   * Runs one operation on the repository shown. On success the branch lists
   * are read again and the view goes to the current branch, where a merge or
   * a check-out lands; the badge re-reads its own.
   */
  async function runOp(action: (target: RepositoryTarget) => Promise<string>) {
    const target = activeRepositoryTarget;
    if (!target || opBusy) return;
    const repository = repositoryGeneration;
    opBusy = true;
    opNotice = '';
    opError = '';
    existingLocal = '';
    let succeeded = false;
    try {
      const notice = await action(target);
      if (!targetIsCurrent(target, repository)) return;
      opNotice = notice;
      succeeded = true;
    } catch (e) {
      if (!targetIsCurrent(target, repository)) return;
      opError = describeGitOpError(e);
    } finally {
      opBusy = false;
    }
    void revalidateGitBranch();
    if (!succeeded) return;
    await Promise.all([
      loadBranches(target, repository),
      loadRemoteBranches(target, repository),
    ]);
    if (targetIsCurrent(target, repository)) await changeBranch('');
  }

  function mergeBranch(name: string) {
    // The branch the button named; the backend refuses if another one is
    // checked out by the time it runs.
    const into = currentBranch;
    void runOp(async (target) => {
      const result = await App.GitMerge(target.sessionId, target.windowIdx, target.root, target.projectId, name, into);
      if (!result?.merged) {
        mergeConflicts = result?.conflicts ?? [];
        return '';
      }
      mergeConflicts = [];
      return result.fastForward
        ? $t('gitOps.fastForwarded', { branch: name })
        : $t('gitOps.merged', { branch: name, current: into });
    });
  }

  function checkOut(remoteName: string) {
    void runOp(async (target) => {
      try {
        const result = await App.GitCheckoutRemoteBranch(
          target.sessionId, target.windowIdx, target.root, target.projectId, remoteName);
        return $t('gitOps.checkedOut', { branch: result?.branch || remoteName });
      } catch (e) {
        if (errorKey(e) === 'error.gitBranchExists') existingLocal = errorDetail(e);
        throw e;
      }
    });
  }

  function switchToExisting() {
    const name = existingLocal;
    if (!name) return;
    void runOp(async (target) => {
      const result = await App.GitSwitchBranch(
        target.sessionId, target.windowIdx, target.root, target.projectId, name, false);
      return $t('gitOps.switched', { branch: result?.branch || name });
    });
  }

  function abortMerge() {
    void runOp(async (target) => {
      await App.GitMergeAbort(target.sessionId, target.windowIdx, target.root, target.projectId);
      mergeConflicts = [];
      return $t('gitOps.mergeAborted');
    });
  }

  /** The merge stays in progress, for the agent or the user to resolve. */
  function leaveMerge() {
    mergeConflicts = [];
    opNotice = $t('gitOps.mergeLeft');
  }

  async function selectCommit(
    hash: string,
    target = activeRepositoryTarget,
    repository = repositoryGeneration,
  ): Promise<boolean> {
    if (!target) return false;
    const generation = ++commitGeneration;
    diffGeneration++;
    selectedHash = hash;
    files = [];
    diff = null;
    selectedPath = '';
    filesLoading = true;
    try {
      const nextFiles = (await App.GetGitCommitFiles(
        target.sessionId, hash, target.windowIdx, target.root,
      )) ?? [];
      if (!targetIsCurrent(target, repository) ||
          generation !== commitGeneration || selectedHash !== hash) return false;
      files = nextFiles;
      if (nextFiles.length > 0) void selectFile(nextFiles[0].path, target, repository, hash);
      return true;
    } catch (e) {
      if (!targetIsCurrent(target, repository) ||
          generation !== commitGeneration || selectedHash !== hash) return false;
      console.error('Reading the commit failed:', e);
      return false;
    } finally {
      if (generation === commitGeneration) filesLoading = false;
    }
  }

  async function selectFile(
    file: string,
    target = activeRepositoryTarget,
    repository = repositoryGeneration,
    hash = selectedHash,
  ): Promise<boolean> {
    if (!target) return false;
    const generation = ++diffGeneration;
    const targetWholeFile = wholeFile;
    selectedPath = file;
    diffLoading = true;
    try {
      const nextDiff = await App.GetGitCommitDiff(
        target.sessionId, hash, file, targetWholeFile, target.windowIdx, target.root,
      );
      if (!targetIsCurrent(target, repository) ||
          generation !== diffGeneration || selectedHash !== hash || selectedPath !== file ||
          wholeFile !== targetWholeFile) return false;
      diff = nextDiff;
      return true;
    } catch (e) {
      if (!targetIsCurrent(target, repository) ||
          generation !== diffGeneration || selectedHash !== hash || selectedPath !== file ||
          wholeFile !== targetWholeFile) return false;
      console.error('Reading the diff failed:', e);
      diff = null;
      return false;
    } finally {
      if (generation === diffGeneration) diffLoading = false;
    }
  }

  // The grammar is loaded per file, and highlightLine takes "no grammar" as
  // plain text — so a file whose language has not arrived yet renders
  // uncoloured rather than not at all.
  let languageForPath = '';
  $: if (selectedPath && selectedPath !== languageForPath) {
    languageForPath = selectedPath;
    void loadLanguage(selectedPath).then(() => {
      // Reassigned to re-run the highlighting now the grammar is there.
      diff = diff;
    });
  }

  // Re-read when the view changes, since it is a different request rather than
  // a different rendering of the same data.
  let wholeFileFor = false;
  $: if (show && selectedPath && wholeFile !== wholeFileFor) {
    wholeFileFor = wholeFile;
    void selectFile(selectedPath);
  }

  $: tree = buildFileTree(files);
  $: rows = flattenTree(tree, collapsed) as TreeRow<session.DiffFileSummary>[];

  function toggleDir(dirPath: string) {
    const next = new Set(collapsed);
    if (next.has(dirPath)) next.delete(dirPath);
    else next.add(dirPath);
    collapsed = next;
  }

  /**
   * The diff's lines, coloured the way the diff view colours them.
   *
   * A hunk carries its lines as one `body` string, not as a list — the first
   * version of this read a `lines` array that does not exist, so every hunk
   * rendered as its "@@" header and nothing else.
   */
  $: diffLines = (diff?.hunks ?? []).flatMap((hunk: any) => [
    { type: 'header', text: String(hunk.header ?? ''), html: escapeHtml(hunk.header ?? '') },
    ...String(hunk.body ?? '')
      .split('\n')
      // git's body ends with a newline, which would otherwise render as a
      // blank line between every hunk.
      .filter((line, index, all) => !(line === '' && index === all.length - 1))
      .map((line) => ({
        type: lineType(line),
        // Kept beside the markup for the find: it matches on the text.
        text: line,
        html: highlightLine(line, cachedLanguage(selectedPath)),
      })),
  ]);

  /** Line indices where a change begins, for stepping between them. */
  $: changeStarts = diffLines.reduce((starts: number[], line, index) => {
    const isChange = line.type === 'add' || line.type === 'remove';
    const previous = diffLines[index - 1];
    const startsRun = isChange && !(previous && (previous.type === 'add' || previous.type === 'remove'));
    if (startsRun) starts.push(index);
    return starts;
  }, []);

  let currentChange = -1;
  /**
   * The block the marker points at, which is not always where the cursor is.
   *
   * Entering a file puts the cursor one step BEFORE the block it scrolled to,
   * so that leaving costs the same number of presses in either direction. The
   * marker cannot follow that: it would leave the block on screen unmarked and
   * then appear only on the press that seemed to do nothing.
   */
  let markedChange = -1;

  /**
   * Whether the walk is paused at the end of a file, offered the next one.
   *
   * Running out of changes used to move on immediately, so the name of the
   * file being entered flashed by with the file itself — there was no moment
   * in which to read it. The first press past the last change stops here and
   * names what is next; the press after that goes.
   */
  let atFileEdge: 1 | -1 | null = null;

  /**
   * The lines making up the change currently stepped to.
   *
   * A marker on the first line alone says where a block starts but not how far
   * it runs, and in whole-file view a block is an island in a long file — the
   * question is which lines to read, not where to look first.
   */
  $: currentBlock = (() => {
    if (markedChange < 0 || markedChange >= changeStarts.length) return { from: -1, to: -1 };
    const from = changeStarts[markedChange];
    let to = from;
    while (to + 1 < diffLines.length &&
           (diffLines[to + 1].type === 'add' || diffLines[to + 1].type === 'remove')) {
      to++;
    }
    return { from, to };
  })();

  /**
   * Reset when the file changes, not when its lines do.
   *
   * Keyed on the path rather than on diffLines: stepping writes currentChange,
   * which re-runs anything depending on it, and a reactive statement that both
   * reads the diff and writes the cursor re-entered itself — the first render
   * never finished, so the window stayed blank.
   */
  let changeCursorFor = '';
  $: if (selectedPath !== changeCursorFor) {
    changeCursorFor = selectedPath;
    currentChange = -1;
    markedChange = -1;
    atFileEdge = null;
  }

  /**
   * Move to the next or previous change.
   *
   * In whole-file view the changes are islands in a long file, and scrolling
   * to find them is most of the work — which is the same reason the diff view
   * has this.
   */
/**
   * Scroll an element to a third of the way down its scroller.
   *
   * scrollIntoView only offers start/center/end. Centring wastes half the screen
   * on context already read — a change is read downwards, so the room below it is
   * worth more than the room above.
   */
  /** How many lines the change at this position spans. */
  function blockLength(position: number): number {
    const from = changeStarts[position];
    if (from === undefined) return 1;
    let to = from;
    while (to + 1 < diffLines.length &&
           (diffLines[to + 1].type === 'add' || diffLines[to + 1].type === 'remove')) {
      to++;
    }
    return to - from + 1;
  }

  /**
   * Bring a change into view in whichever renderer is showing.
   *
   * The columns pair lines up, so their rows do not line up with the unified
   * positions changeStarts holds — the nth change is the nth run of changed
   * rows there.
   */
  function revealChange(position: number) {
    if (sideBySide) {
      const runs = sideBySideView?.changeRows() ?? [];
      const run = runs[position];
      if (run) sideBySideView?.scrollToRow(run.from, run.to - run.from + 1);
      return;
    }
    scrollToThird(diffEl,
      diffEl?.querySelector(`[data-line="${changeStarts[position]}"]`) ?? null,
      blockLength(position));
  }

  function scrollToThird(scroller: HTMLElement | null, target: Element | null, lines = 1) {
    if (!scroller || !target) return;
    const element = target as HTMLElement;
    const view = scroller.clientHeight;
    // How tall the change is, not how tall its first line is: passed the row
    // alone this always measured one line, so a long block never triggered the
    // rule below and ran off the bottom of the screen.
    const blockHeight = element.offsetHeight * Math.max(1, lines);
    // A block taller than the room below a third would run off the bottom, so
    // a long one starts near the top and uses the whole viewport instead.
    const margin = blockHeight > view - view / 3
      ? Math.min(view / 8, 60)
      : view / 3;
    scroller.scrollTo({ top: Math.max(0, element.offsetTop - margin), behavior: 'smooth' });
  }

  async function stepChange(delta: number) {
    stepDirection = delta > 0 ? 1 : -1;
    // Already offered the next file, and asked again in the same direction:
    // this is the press that accepts it.
    if (atFileEdge === delta) {
      atFileEdge = null;
      await stepFile(delta);
      return;
    }
    atFileEdge = null;

    if (!changeStarts.length) {
      await stepFile(delta);
      return;
    }
    // A file opened by clicking it sits at -1, "before the first change",
    // which is only "before" when moving forward. Read literally, stepping up
    // from there is -2 — outside the file — so the up arrow would leave it
    // immediately instead of going to its last change.
    const from = currentChange === -1 && delta < 0 ? changeStarts.length : currentChange;
    const next = from + delta;

    // Out of changes here. Stop and name the file this would go to, rather
    // than arriving there before the name has been read.
    if (next < 0 || next >= changeStarts.length) {
      atFileEdge = delta > 0 ? 1 : -1;
      return;
    }

    currentChange = next;
    markedChange = next;
    await tick();
    revealChange(next);
  }

  /**
   * Move to the next or previous file, landing on a change rather than at the
   * top of it.
   *
   * Opening the file was previously the whole step, so crossing a boundary
   * took two presses: one to arrive, another to reach the first change. And
   * entering a file backwards left the cursor before its first change, so the
   * next press up went straight out the other side.
   */
  async function stepFile(delta: number) {
    const order = fileOrder;
    if (!order.length) return;
    const at = order.findIndex((f) => f === selectedPath);
    // Wraps: a commit is read as a loop, and stopping dead at the last file
    // means going back to the tree to start again.
    const next = (at + delta + order.length) % order.length;

    // A commit touching one file wraps onto itself. Re-reading it would throw
    // away the position and land at the far end, so the arrow appeared to jump
    // to the other side of the file for no reason. There is nowhere to go, so
    // it stays put.
    if (next === at) return;

    // Claim the path for this step, so the reset below cannot fire against it
    // and undo the landing set at the end.
    changeCursorFor = order[next];
    if (!await selectFile(order[next])) return;
    // selectFile reset the cursor; wait for the new file's changes to be
    // worked out before landing on one.
    await tick();

    if (!changeStarts.length) return;
    // Scroll to the change at the end we came in from — first when moving
    // forward, last when moving back — but set the position one step BEFORE
    // it, in our own direction of travel. Two effects, both wanted:
    //
    //  - Leaving takes the same number of presses whichever way you are going.
    //    Landing on the change itself lets a single press leave a file with
    //    one change, so working through a review passes over such files
    //    without ever stopping in them.
    //  - The first press then lands on the change already on screen, which is
    //    what makes the file feel entered rather than skipped through.
    // Land on the change itself, in both senses. Setting the cursor one step
    // before it made the next press move onto the change already on screen —
    // which looks like a press that did nothing, and doubled every step
    // through a review.
    const landing = delta > 0 ? 0 : changeStarts.length - 1;
    currentChange = landing;
    markedChange = landing;
    await tick();
    revealChange(landing);
  }

  /** The files in the order the tree shows them, which is the order stepping
   *  should follow — walking the flat list would jump between directories. */
  $: fileOrder = rows.filter((r) => r.kind === 'file').map((r: any) => r.file.path);

  $: selectedFileSummary = files.find((f) => f.path === selectedPath) ?? null;

  /**
   * The file a step would eventually reach, named on the button.
   *
   * Always named, not only at the file's last change: the question a user has
   * is "where does this arrow go", and answering it only on the final press
   * means the answer arrives when they no longer need it. What changes at the
   * boundary is whether the step lands there next — the tooltip says which.
   *
   * Written as expressions rather than through a helper. Svelte works out what
   * a reactive statement depends on by reading the statement and cannot see
   * through a call, so a statement calling a helper was ordered before the
   * values that helper reads and ran against undefined — which left the
   * window blank rather than merely wrong.
   */
  $: currentFileIndex = fileOrder.findIndex((f) => f === selectedPath);

  /**
   * Which file a step would move to, or empty while it stays in this one.
   *
   * Mirrors stepChange exactly, including its reading of -1 as "before the
   * first change going forward, after the last going back". Anything less and
   * the hint either promises a file change the arrow does not make, or stays
   * silent about one it does — which is what made it appear at random.
   */
  function fileAfterStep(delta: number, order: string[], path: string): string {
    if (!order.length) return '';
    const index = order.findIndex((f) => f === path);
    const next = ((index + delta) % order.length + order.length) % order.length;
    // A lone file has nowhere to go.
    if (next === index) return '';
    return order[next]?.split('/').pop() ?? '';
  }

  // Everything it depends on is passed in, so Svelte can see the dependencies:
  // it tracks what a reactive statement reads directly, not what a function it
  // calls reads inside.
  $: nextFileName = fileAfterStep(1, fileOrder, selectedPath);
  $: prevFileName = fileAfterStep(-1, fileOrder, selectedPath);

  /**
   * The hints float over the diff, on the edge the step is heading towards.
   *
   * Which way you are going decides which one shows: both at once is two
   * answers to a question that has one, and they would sit over the code
   * either side of what you are reading.
   */
  let stepDirection: 1 | -1 = 1;
  // Shown while the offer stands, rather than predicted from the cursor: the
  // label and the jump would otherwise land on the same press, so the name was
  // never read before the file it named replaced the one on screen.
  $: hintBelow = atFileEdge === 1 ? nextFileName : '';
  $: hintAbove = atFileEdge === -1 ? prevFileName : '';

  let diffEl: HTMLDivElement | null = null;
  let sideBySideView: {
    scrollToRow(row: number, count?: number): void;
    changeRows(): Array<{ from: number; to: number }>;
    search(query: string, reveal?: boolean): number;
    stepSearch(direction: 1 | -1): number;
    searchPosition(): number;
  } | null = null;

  /**
   * Find in the commit's diff, as in the working-tree diff view: the same bar,
   * keys and matching (utils/diffFind). Two columns search their own rows; the
   * unified list is searched here, by line.
   *
   * Offered for a new or deleted file too, which is drawn in one column even
   * with two chosen.
   */
  let showFind = false;
  let findQuery = '';
  let findHitCount = 0;
  /** 0-based; -1 when on no match. */
  let findHitAt = -1;
  let findBar: { focus(): Promise<void> } | undefined;
  /** Which diff the matches were last computed for. */
  let searchedIn = '';
  let findLineHits: number[] = [];
  let findLineHitSet: ReadonlySet<number> = new Set();
  $: currentFindLine = findHitAt >= 0 && !sideBySide ? (findLineHits[findHitAt] ?? -1) : -1;

  function runFind(reveal = true) {
    // The cursor survives only a re-run over the same diff (see Diff.svelte).
    const place = `${selectedHash}\x1f${selectedPath}\x1f${wholeFile}\x1f${sideBySide}`;
    const samePlace = place === searchedIn;
    searchedIn = place;
    if (sideBySide) {
      if (!samePlace) sideBySideView?.search('', false);
      findLineHits = [];
      findLineHitSet = new Set();
      findHitCount = sideBySideView?.search(findQuery, reveal) ?? 0;
      findHitAt = (sideBySideView?.searchPosition() ?? 0) - 1;
      return;
    }
    sideBySideView?.search('', false);
    const previous = samePlace ? currentFindLine : -1;
    findLineHits = findMatches(diffLines.map((line) => diffLineText(line.text)), findQuery);
    findLineHitSet = new Set(findLineHits);
    findHitCount = findLineHits.length;
    findHitAt = reveal ? (findLineHits.length ? 0 : -1) : keepMatch(findLineHits, previous);
    if (reveal && findHitAt >= 0) void revealFindLine(findLineHits[findHitAt]);
  }

  function stepFind(direction: 1 | -1) {
    if (sideBySide) {
      findHitAt = (sideBySideView?.stepSearch(direction) ?? 0) - 1;
      return;
    }
    if (!findLineHits.length) return;
    findHitAt = stepMatch(findHitAt, direction, findLineHits.length);
    void revealFindLine(findLineHits[findHitAt]);
  }

  async function revealFindLine(index: number) {
    await tick();
    scrollToThird(diffEl, diffEl?.querySelector(`[data-line="${index}"]`) ?? null);
  }

  /** Another commit, file or renderer under an open search: recount and
   *  redraw without moving the view (see Diff.svelte's rerunDiffSearch). */
  async function rerunFind(open: boolean, ..._content: unknown[]) {
    if (!open || !findQuery) return;
    await tick();
    if (showFind && findQuery) runFind(false);
  }
  $: void rerunFind(showFind, sideBySide, diffLines, sideBySideHunks);

  function openFind() {
    showFind = true;
    void tick().then(() => findBar?.focus());
  }

  function closeFind() {
    showFind = false;
    findQuery = '';
    findHitCount = 0;
    findHitAt = -1;
    findLineHits = [];
    findLineHitSet = new Set();
    sideBySideView?.search('');
  }

  function escapeHtml(text: string): string {
    return text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
  }

  /** The hunks as two-column input: header, index, and highlighted lines with
   *  the +/- dropped — which column a line is in says what happened to it. */
  $: sideBySideHunks = (diff?.hunks ?? []).map((hunk: any, index: number) => ({
    header: hunk.header ?? '',
    index,
    lines: String(hunk.body ?? '')
      .split('\n')
      .filter((line, at, all) => !(line === '' && at === all.length - 1))
      .map((line) => ({
        type: lineType(line),
        html: highlightLine(line, cachedLanguage(selectedPath)),
      })),
  }));

  function lineType(line: string): string {
    if (line.startsWith('+') && !line.startsWith('+++')) return 'add';
    if (line.startsWith('-') && !line.startsWith('---')) return 'remove';
    if (line.startsWith('@@')) return 'header';
    if (line.startsWith('diff ') || line.startsWith('index ') ||
        line.startsWith('+++') || line.startsWith('---')) return 'meta';
    return 'context';
  }

  /** Dates are formatted here rather than in Go: the interface knows the
   *  user's locale and the backend does not. */
  function when(iso: string): string {
    if (!iso) return '';
    const date = new Date(iso);
    return Number.isNaN(date.getTime()) ? iso : date.toLocaleString();
  }

  function close() {
    activeDocumentDragCleanup?.();
    invalidateRequests();
    show = false;
    dispatch('close');
  }

  onDestroy(() => activeDocumentDragCleanup?.());

  /**
   * Handled on the window rather than on the overlay.
   *
   * The overlay only sees a key when focus is inside it, and nothing here
   * takes focus on open — so Escape did nothing at all, which for a dialog is
   * the one shortcut a user assumes works.
   */
  function onWindowKeydown(e: KeyboardEvent) {
    // Keys from inside the overlay have already passed through onKeydown while
    // bubbling. Do not step twice now that the dialog deliberately owns focus.
    if (!show || e.defaultPrevented) return;
    onKeydown(e);
  }

  function onKeydown(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && e.key === 'f') {
      e.preventDefault();
      // Not on to the diff view under the dialog, which has a find of its own.
      e.stopPropagation();
      openFind();
      return;
    }
    if (e.key === 'Escape') {
      e.preventDefault();
      claimKeyForDialog();
      e.stopPropagation();
      close();
      return;
    }
    if (e.key === 'F7') {
      e.preventDefault();
      void stepChange(e.shiftKey ? -1 : 1);
      return;
    }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;

    e.preventDefault();
    const at = commits.findIndex((c) => c.hash === selectedHash);
    const next = e.key === 'ArrowDown' ? at + 1 : at - 1;
    if (next < 0 || next >= commits.length) return;
    void selectCommit(commits[next].hash);
    void scrollSelectedIntoView(next);
  }

  async function scrollSelectedIntoView(index: number) {
    await tick();
    listEl?.querySelector(`[data-commit="${index}"]`)?.scrollIntoView({ block: 'nearest' });
  }

  // Kept at the end of the script: a new reactive line placed earlier can
  // reorder the existing blocks, which lean on the order they are written in.
  $: remoteGroups = groupByRemote(remoteBranches);

</script>

<svelte:window on:keydown={onWindowKeydown} />

{#if show}
  <!-- svelte-ignore a11y-click-events-have-key-events -->
  <!-- svelte-ignore a11y-no-noninteractive-element-interactions -->
  <div class="dialog-overlay" use:autoFocusDialog on:keydown={onKeydown} role="dialog" aria-modal="true" tabindex="-1">
    <div
      class="dialog-content history-dialog"
      class:maximised
      class:resizing-dialog={resizingDialog}
      bind:this={dialogEl}
      style={dialogSizeStyle}
    >
      <div class="dialog-header">
        <h2 title={headerTitle}>{headerTitle}</h2>
        <div class="dialog-header-actions">
          <button
            class="dialog-header-btn"
            title={maximised ? $t('history.restore') : $t('history.maximise')}
            aria-label={maximised ? $t('history.restore') : $t('history.maximise')}
            on:click={() => (maximised = !maximised)}
          >
            {#if maximised}
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <polyline points="4 14 10 14 10 20"/><polyline points="20 10 14 10 14 4"/>
              </svg>
            {:else}
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <polyline points="15 3 21 3 21 9"/><polyline points="9 21 3 21 3 15"/>
              </svg>
            {/if}
          </button>
          <DialogCloseButton on:click={close} />
        </div>
      </div>

      {#if opBusy || opError || opNotice || mergeConflicts.length > 0}
        <div class="op-banner" data-git-op>
          {#if opBusy}
            <p class="op-line">{$t('gitOps.working')}</p>
          {:else if mergeConflicts.length > 0}
            <div class="op-conflicts" role="alert">
              <p class="op-line">{$t('gitOps.mergeConflicts')}</p>
              <ul class="op-files">
                {#each mergeConflicts as file}<li title={file}>{file}</li>{/each}
              </ul>
              <div class="op-actions">
                <button class="op-btn danger" on:click={abortMerge}>{$t('gitOps.abortMerge')}</button>
                <button class="op-btn" on:click={leaveMerge}>{$t('gitOps.leaveIt')}</button>
              </div>
            </div>
          {:else if opError}
            <p class="op-line error" role="alert">{opError}</p>
            {#if existingLocal}
              <div class="op-actions">
                <button class="op-btn" on:click={switchToExisting}>{$t('gitOps.switchHint', { branch: existingLocal })}</button>
              </div>
            {/if}
          {:else}
            <p class="op-line notice" role="status">{opNotice}</p>
          {/if}
        </div>
      {/if}

      <div class="history-body">
        <!-- Branches -->
        {#if branchesCollapsed}
          <button
            class="fold-strip"
            title={$t('history.showBranches')}
            on:click={() => (branchesCollapsed = false)}
          >›</button>
        {:else}
        <div class="branch-pane" style="width: {branchWidth}px">
          <div class="pane-title">
            {$t('history.branches')}
            <button
              class="fold-btn"
              title={$t('history.hideBranches')}
              on:click={() => (branchesCollapsed = true)}
            >‹</button>
          </div>
          <button
            class="branch-row"
            class:selected={branch === ''}
            data-branch={currentBranch}
            on:click={() => changeBranch('')}
          >
            <span class="branch-name">{currentBranch || $t('history.currentBranch')}</span>
            <BranchMarks entry={branches.find((b) => b.current)} />
            <span class="branch-tag">{$t('history.current')}</span>
          </button>
          {#each branches.filter((b) => !b.current) as entry (entry.name)}
            <button
              class="branch-row"
              class:selected={branch === entry.name}
              data-branch={entry.name}
              on:click={() => changeBranch(entry.name)}
              title={entry.name}
            >
              <span class="branch-name">{entry.name}</span>
              <BranchMarks {entry} />
            </button>
            {#if branch === entry.name && currentBranch}
              <div class="branch-ops">
                <button class="op-btn" disabled={opBusy} on:click={() => mergeBranch(entry.name)}
                  title={$t('gitOps.mergeInto', { branch: currentBranch })}
                >{$t('gitOps.mergeInto', { branch: currentBranch })}</button>
              </div>
            {/if}
          {/each}
          {#if remoteRepository}
            <div class="pane-title remote-title" data-remote-section>
              <span class="remote-heading">{$t('history.remote')}</span>
              <button
                class="fold-btn fetch-btn"
                class:spinning={fetching}
                data-fetch-remotes
                disabled={fetching}
                title={fetching ? $t('history.fetching') : $t('history.fetchRemote')}
                aria-label={fetching ? $t('history.fetching') : $t('history.fetchRemote')}
                on:click={fetchRemotes}
              >⟳</button>
            </div>
            <div class="fetched-at" title={remoteFetchedAt ? when(remoteFetchedAt) : undefined}>
              {fetching
                ? $t('history.fetching')
                : remoteFetchedAt
                  ? $t('history.lastFetched', { when: ago(remoteFetchedAt, $locale) })
                  : $t('history.neverFetched')}
            </div>
            {#each fetchErrors as failure}
              <div class="fetch-error" data-fetch-error>
                {failure.remote
                  ? $t('history.fetchFailed', { remote: failure.remote, error: failure.error })
                  : failure.error}
              </div>
            {/each}
            {#if remoteGroups.length === 0}
              <p class="remote-note">{$t('history.noRemoteBranches')}</p>
            {/if}
            {#each remoteGroups as group (group.remote)}
              <div class="remote-name" title={group.remote}>{group.remote}</div>
              {#each group.branches as entry (entry.name)}
                <button
                  class="branch-row"
                  class:selected={branch === entry.name}
                  data-branch={entry.name}
                  on:click={() => changeBranch(entry.name)}
                  title={`${entry.name} · ${when(entry.committed)}`}
                >
                  <span class="branch-name">{branchWithoutRemote(entry)}</span>
                  <span class="branch-date">{ago(entry.committed, $locale)}</span>
                </button>
                {#if branch === entry.name}
                  <div class="branch-ops">
                    {#if currentBranch}
                      <button class="op-btn" disabled={opBusy} on:click={() => mergeBranch(entry.name)}
                        title={$t('gitOps.mergeInto', { branch: currentBranch })}
                      >{$t('gitOps.mergeInto', { branch: currentBranch })}</button>
                    {/if}
                    <button class="op-btn" disabled={opBusy} on:click={() => checkOut(entry.name)}
                    >{$t('gitOps.checkOut')}</button>
                  </div>
                {/if}
              {/each}
            {/each}
            {#if remoteTruncated}
              <p class="remote-note">{$t('history.remoteTruncated', { count: remoteBranches.length })}</p>
            {/if}
          {/if}
        </div>
        <!-- svelte-ignore a11y-no-static-element-interactions -->
        <div class="pane-splitter" on:mousedown={(e) => startPaneDrag(e, 'branch')}></div>
        {/if}

        <!-- Commits -->
        {#if commitsCollapsed}
          <button
            class="fold-strip"
            title={$t('history.showCommits')}
            on:click={() => (commitsCollapsed = false)}
          >›</button>
        {:else}
        <div class="commit-pane" style="width: {commitWidth}px" bind:this={listEl} on:scroll={onListScroll}>
          <div class="pane-title">
            {$t('history.commits')}
            <button
              class="fold-btn"
              title={$t('history.hideCommits')}
              on:click={() => (commitsCollapsed = true)}
            >‹</button>
          </div>
          <!-- Below the title rather than in it: the title is drawn at half
               opacity, which nothing inside it can undo. -->
          {#if unpushedTotal > 0}
            <div class="unpushed-summary">{$t('gitBranch.unpushed', { count: unpushedTotal })}</div>
          {/if}
          {#if loading}
            <p class="pane-note">{$t('common.loading')}</p>
          {:else if error}
            <p class="pane-note error">{error}</p>
          {:else if commits.length === 0}
            <p class="pane-note">{$t('history.noCommits')}</p>
          {:else}
            {#each commits as commit, index (commit.hash)}
              <!-- svelte-ignore a11y-click-events-have-key-events -->
              <div
                class="commit-row"
                class:selected={commit.hash === selectedHash}
                class:unpushed={commit.unpushed}
                title={commit.unpushed ? $t('history.unpushedTitle') : undefined}
                data-commit={index}
                role="option"
                aria-selected={commit.hash === selectedHash}
                tabindex="-1"
                on:click={() => selectCommit(commit.hash)}
              >
                <div class="commit-subject">
                  {#if (commit.parents?.length ?? 0) > 1}
                    <span class="merge-badge" title={$t('history.merge')}>⑂</span>
                  {/if}
                  {commit.subject}
                </div>
                <div class="commit-meta">
                  <!-- The mark is the hash's colour, not a tag of its own: a tag
                       at the start of this line pushed the hash, author and date
                       of unpushed commits out of line with every other row. -->
                  <span class="hash" class:unpushed-hash={commit.unpushed}>{commit.shortHash}</span>
                  <span class="author">{commit.author}</span>
                  <span class="date">{when(commit.committed)}</span>
                </div>
                {#if commit.refs?.length}
                  <div class="commit-refs">
                    {#each commit.refs as ref}<span class="ref">{ref}</span>{/each}
                  </div>
                {/if}
              </div>
            {/each}
            {#if loadingMore}
              <p class="pane-note">{$t('common.loading')}</p>
            {/if}
          {/if}
        </div>
        <!-- svelte-ignore a11y-no-static-element-interactions -->
        <div class="pane-splitter" on:mousedown={(e) => startPaneDrag(e, 'commit')}></div>
        {/if}

        <!-- What the commit changed -->
        <div class="change-pane">
          {#if selectedCommit}
            <div
              class="commit-detail"
              class:collapsed={messageCollapsed}
              style={messageCollapsed ? '' : `height: ${messageHeight}px`}
            >
              <!-- svelte-ignore a11y-click-events-have-key-events -->
              <div
                class="detail-subject"
                role="button"
                tabindex="-1"
                title={messageCollapsed ? $t('history.showMessage') : $t('history.hideMessage')}
                on:click={() => (messageCollapsed = !messageCollapsed)}
              >
                <span class="fold-caret">{messageCollapsed ? '▾' : '▴'}</span>
                {selectedCommit.subject}
              </div>
              {#if selectedCommit.body && !messageCollapsed}
                <pre class="detail-body">{selectedCommit.body}</pre>
              {/if}
              {#if !messageCollapsed}
              <div class="detail-meta">
                {selectedCommit.author} &lt;{selectedCommit.email}&gt; · {when(selectedCommit.committed)}
                · <span class="hash">{selectedCommit.shortHash}</span>
              </div>
              {/if}
            </div>
            <!-- Dragged to give a long commit message more room. Hidden while
                 the message is folded away, where there is nothing to resize.
                 svelte-ignore a11y-no-noninteractive-element-interactions -->
            {#if !messageCollapsed}
              <div
                class="message-resizer"
                role="separator"
                aria-orientation="horizontal"
                title={$t('history.resizeMessage')}
                on:mousedown={startMessageDrag}
                on:dblclick={resetMessageHeight}
              ></div>
            {/if}
          {/if}

          <div class="change-split">
            <div class="file-tree" style="width: {treeWidth}px">
              {#if filesLoading}
                <p class="pane-note">{$t('common.loading')}</p>
              {:else if files.length === 0}
                <p class="pane-note">{$t('history.noFiles')}</p>
              {:else}
                {#each rows as row (row.kind + ':' + (row.kind === 'dir' ? row.path : row.file.path))}
                  {#if row.kind === 'dir'}
                    <!-- svelte-ignore a11y-click-events-have-key-events -->
                    <div
                      class="tree-row dir"
                      style="padding-left: {8 + row.depth * 12}px"
                      role="button"
                      tabindex="-1"
                      on:click={() => toggleDir(row.path)}
                    >
                      <span class="chevron">{collapsed.has(row.path) ? '▸' : '▾'}</span>
                      <span class="label">{row.label}</span>
                      <span class="counts">
                        <span class="added">+{row.added}</span><span class="removed">−{row.removed}</span>
                      </span>
                    </div>
                  {:else}
                    <!-- svelte-ignore a11y-click-events-have-key-events -->
                    <div
                      class="tree-row file"
                      class:selected={row.file.path === selectedPath}
                      style="padding-left: {20 + row.depth * 12}px"
                      role="button"
                      tabindex="-1"
                      on:click={() => selectFile(row.file.path)}
                      title={row.file.path}
                    >
                      <span class="label">{row.file.path.split('/').pop()}</span>
                      <span class="counts">
                        <span class="added">+{row.file.added}</span><span class="removed">−{row.file.removed}</span>
                      </span>
                    </div>
                  {/if}
                {/each}
              {/if}
            </div>

            <!-- svelte-ignore a11y-no-static-element-interactions -->
            <div class="pane-splitter" on:mousedown={(e) => startPaneDrag(e, 'tree')}></div>

            <div class="diff-side">
              {#if selectedPath}
                <!-- The tree shows only the basename, so the full path belongs
                     here — two same-named files in different directories are
                     otherwise indistinguishable once selected. -->
                <div class="selected-path" title={selectedPath}>
                  <span class="selected-text">
                    <span class="selected-dir">{selectedPath.split('/').slice(0, -1).join('/')}{selectedPath.includes('/') ? '/' : ''}</span><span class="selected-name">{selectedPath.split('/').pop()}</span>
                  </span>
                  {#if selectedFileSummary}
                    <span class="selected-stats">
                      <span class="added">+{selectedFileSummary.added}</span>
                      <span class="removed">−{selectedFileSummary.removed}</span>
                    </span>
                  {/if}
                  <span class="selected-nav">
                    <button
                      class="nav-btn"
                      title={prevFileName
                        ? $t('diff.prevGoesTo', { file: prevFileName })
                        : $t('history.prevChange')}
                      on:click={() => stepChange(-1)}
                    >↑</button>
                    <button
                      class="nav-btn"
                      title={nextFileName
                        ? $t('diff.nextGoesTo', { file: nextFileName })
                        : $t('history.nextChange')}
                      on:click={() => stepChange(1)}
                    >↓</button>
                    <button
                      class="nav-btn wide"
                      class:active={wholeFile}
                      title={wholeFile ? $t('diff.showHunksOnly') : $t('diff.showWholeFile')}
                      on:click={() => (wholeFile = !wholeFile)}
                    >{wholeFile ? $t('diff.wholeFile') : $t('diff.hunksOnly')}</button>
                    <button
                      class="nav-btn"
                      class:active={sideBySideChosen}
                      title={sideBySideChosen ? $t('diff.showUnified') : $t('diff.showSideBySide')}
                      on:click={() => saveSettings({ diffSideBySide: !sideBySideChosen })}
                    >⫲</button>
                    <button
                      class="nav-btn"
                      class:active={showFind}
                      title="{$t('diff.findPlaceholder')} (Ctrl+F)"
                      on:click={() => (showFind ? closeFind() : openFind())}
                    >⌕</button>
                  </span>
                </div>
              {/if}

            <!-- Wrapper so the hints can float over the diff: the pane below
                 is the scroller, and anything positioned inside it would
                 scroll away with the code. -->
            <div class="diff-viewport">
              {#if hintAbove}
                <button
                  class="file-hint top"
                  title={$t('diff.prevGoesTo', { file: hintAbove })}
                  on:click={() => stepChange(-1)}
                >↑ {hintAbove}</button>
              {/if}
              {#if hintBelow}
                <button
                  class="file-hint bottom"
                  title={$t('diff.nextGoesTo', { file: hintBelow })}
                  on:click={() => stepChange(1)}
                >↓ {hintBelow}</button>
              {/if}

            {#if showFind}
              <DiffFindBar
                bind:this={findBar}
                bind:query={findQuery}
                hitCount={findHitCount}
                hitAt={findHitAt}
                isolateKeys={true}
                on:search={() => runFind()}
                on:step={(e) => stepFind(e.detail)}
                on:close={closeFind}
              />
            {/if}
            {#if sideBySide}
              <SideBySideDiff
                bind:this={sideBySideView}
                hunks={sideBySideHunks}
                currentChange={markedChange}
              />
            {:else}
            <div class="diff-pane" bind:this={diffEl}>
              {#if diffLoading}
                <p class="pane-note">{$t('common.loading')}</p>
              {:else if diffLines.length === 0}
                <p class="pane-note">{$t('history.selectFile')}</p>
              {:else}
                {#each diffLines as line, i (i)}
                  <div
                    class="diff-line {line.type}"
                    class:in-block={i >= currentBlock.from && i <= currentBlock.to}
                    class:hit={findLineHitSet.has(i)}
                    class:hit-current={i === currentFindLine}
                    data-line={i}
                  >
                    <!-- Already escaped; see utils/highlightLine.ts. -->
                    <code>{@html findLineHitSet.has(i)
                      ? markDiffLine(line.html, line.text, findQuery, findMarkClass(i === currentFindLine))
                      : line.html}</code>
                  </div>
                {/each}
              {/if}
            </div>
            {/if}
            </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Drag the corner to size the dialog; double-click restores the
           default. Hidden while maximised, where there is nothing to drag to.
           Inside the dialog, not the overlay: it is positioned against the
           dialog's own corner. -->
      {#if !maximised}
        <!-- svelte-ignore a11y-no-static-element-interactions -->
        <div
          class="dialog-resizer"
          title={$t('diff.resizeHint')}
          on:mousedown={startDialogResize}
          on:dblclick={resetDialogSize}
        ></div>
      {/if}
    </div>
  </div>
{/if}

<style>
  .history-dialog {
    /* The shared .dialog-content caps at 400px, which cannot hold three panes. */
    width: min(1500px, 96vw);
    max-width: min(1500px, 96vw);
    height: min(88vh, 1000px);
    display: flex;
    flex-direction: column;
    /* Anchors the corner resizer. */
    position: relative;
  }

  /* The corner handle. Sits inside the dialog rather than overhanging it, so
     it cannot be pushed off-screen by a drag to the edge.
     The grab area is larger than the mark it draws: the corner is where the
     pointer arrives from outside the dialog, and it should catch before the
     mark is reached. */
  .dialog-resizer {
    position: absolute;
    right: 0;
    bottom: 0;
    width: 26px;
    height: 26px;
    cursor: nwse-resize;
    z-index: 10;
  }
  /* A filled corner wedge, in neutral grey.
     The browser's own `resize: both` grip is two short strokes, but they leave
     the rounded corner half empty and read as a scratch on it; a solid wedge
     fills the curve, which is how macOS and most component libraries draw a
     resizable corner. Either is conventional — this one suits a 16px radius.
     `resize: both` itself is not an option here: it requires overflow other
     than visible, and the dialog is a flex column whose panes do their own
     scrolling.
     An earlier pass drew three strokes in the accent colour over a tinted
     wedge, which found the corner by shouting at it. A handle is furniture. */
  .dialog-resizer::after {
    content: '';
    position: absolute;
    right: 0;
    bottom: 0;
    width: 15px;
    height: 15px;
    /* Clipped to the dialog's own corner radius, so the wedge follows the
       curve instead of overhanging it. */
    border-bottom-right-radius: 14px;
    background: linear-gradient(135deg, transparent 50%, rgba(255, 255, 255, 0.3) 50%);
    transition: background 0.12s ease;
  }
  /* Brighter on hover — the only cue it needs, since the cursor already says
     what the corner does. */
  .dialog-resizer:hover::after {
    background: linear-gradient(135deg, transparent 50%, rgba(255, 255, 255, 0.5) 50%);
  }
  /* Held through the drag: the pointer leaves the corner as the dialog grows
     under it, and a grip that dims mid-drag reads as having been let go. */
  .history-dialog.resizing-dialog {
    user-select: none;
  }
  .history-dialog.resizing-dialog .dialog-resizer::after {
    background: linear-gradient(135deg, transparent 50%, rgba(255, 255, 255, 0.5) 50%);
  }

  .history-dialog.maximised {
    width: 100vw;
    max-width: 100vw;
    height: 100vh;
    max-height: 100vh;
    border-radius: 0;
  }

  /* Flex rather than a grid of fixed columns: a folded pane has to give its
     space to the diff, and a dragged one has to keep the width it was given. */
  .history-body {
    display: flex;
    flex: 1 1 auto;
    min-height: 0;
  }

  /* A wide grab area pulled back over its neighbours by negative margins, so
     the strip is comfortable to hit without taking that width from the panes.
     At the old 5px-minus-2px there were three pixels to aim at, and catching
     them was a matter of luck. z-index keeps it above the pane contents: the
     file rows next to it take the mouse too, and without this the row won on
     the overlap — which is the half that made the splitter feel dead. */
  .pane-splitter {
    flex: 0 0 auto;
    width: 11px;
    margin: 0 -5px;
    cursor: col-resize;
    background: transparent;
    z-index: 5;
  }
  .pane-splitter:hover {
    background: rgba(97, 175, 239, 0.35);
  }

  /* A folded pane leaves a strip to bring it back — a pane with no way to
     reopen it is a pane the user has lost. */
  .fold-strip {
    flex: 0 0 auto;
    width: 16px;
    border: none;
    border-right: 1px solid rgba(255, 255, 255, 0.08);
    background: rgba(255, 255, 255, 0.02);
    color: inherit;
    opacity: 0.5;
    cursor: pointer;
  }
  .fold-strip:hover {
    opacity: 1;
    background: rgba(255, 255, 255, 0.06);
  }

  .fold-btn {
    margin-left: auto;
    padding: 0 4px;
    border: none;
    background: transparent;
    color: inherit;
    opacity: 0.6;
    cursor: pointer;
    font-size: 1.1em;
    line-height: 1;
  }
  .fold-btn:hover {
    opacity: 1;
  }

  .branch-pane,
  .commit-pane {
    flex: 0 0 auto;
    overflow-y: auto;
    border-right: 1px solid rgba(255, 255, 255, 0.05);
    background: var(--bg-surface);
  }
  /* Takes whatever the panes to its left are not using, so folding one widens
     the diff instead of leaving a gap — which is the point of folding it. */
  .change-pane {
    flex: 1 1 auto;
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .pane-title {
    display: flex;
    align-items: center;
    padding: 8px 12px 4px;
    font-size: 0.72em;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    opacity: 0.5;
  }
  .pane-note {
    padding: 18px 14px;
    opacity: 0.6;
    font-size: 0.88em;
  }
  .pane-note.error {
    color: #e06c75;
  }

  .branch-name { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .branch-row {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    padding: 6px 12px;
    border: none;
    background: transparent;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .branch-row:hover {
    background: rgba(255, 255, 255, 0.05);
  }
  .branch-row.selected {
    background: rgba(255, 255, 255, 0.09);
    box-shadow: inset 2px 0 0 var(--accent, #61afef);
  }
  /* Under the selected branch: what can be done with it. */
  .branch-ops {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    padding: 2px 12px 8px;
    background: rgba(255, 255, 255, 0.09);
  }
  .op-btn {
    max-width: 100%;
    padding: 3px 8px;
    border-radius: 5px;
    border: 1px solid rgba(var(--accent-rgb), 0.35);
    background: rgba(var(--accent-rgb), 0.1);
    color: inherit;
    font: inherit;
    font-size: 0.78em;
    cursor: pointer;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .op-btn:hover:not(:disabled) {
    background: rgba(var(--accent-rgb), 0.22);
  }
  .op-btn:disabled {
    opacity: 0.4;
    cursor: default;
  }
  .op-btn.danger {
    border-color: rgba(239, 68, 68, 0.35);
    background: rgba(239, 68, 68, 0.08);
  }
  .op-btn.danger:hover:not(:disabled) {
    background: rgba(239, 68, 68, 0.18);
  }

  /* What a merge or a check-out did, or why it did not, across the top. */
  .op-banner {
    flex-shrink: 0;
    padding: 8px 14px;
    border-bottom: 1px solid rgba(255, 255, 255, 0.06);
    font-size: 0.85em;
    max-height: 30%;
    overflow-y: auto;
  }
  .op-line {
    margin: 0;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  .op-line.error {
    color: #e06c75;
  }
  .op-line.notice {
    color: #98c379;
  }
  .op-files {
    margin: 4px 0;
    padding-left: 18px;
    font-family: 'JetBrains Mono', 'Fira Code', monospace;
    font-size: 0.92em;
  }
  .op-actions {
    display: flex;
    gap: 6px;
    margin-top: 6px;
  }

  .branch-tag {
    font-size: 0.68em;
    opacity: 0.5;
    text-transform: uppercase;
  }

  /* The remote's branches, below the local ones. */
  .remote-title {
    margin-top: 10px;
    border-top: 1px solid rgba(255, 255, 255, 0.05);
    padding-top: 10px;
  }
  .remote-heading { flex: 1 1 auto; }
  .fetch-btn:disabled { cursor: default; }
  .fetch-btn.spinning { animation: fetch-spin 1s linear infinite; }
  @keyframes fetch-spin {
    to { transform: rotate(360deg); }
  }
  .fetched-at,
  .fetch-error,
  .remote-note {
    padding: 0 12px 4px;
    font-size: 0.75em;
    opacity: 0.55;
    margin: 0;
  }
  .fetch-error {
    opacity: 1;
    color: #e06c75;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .remote-name {
    padding: 6px 12px 2px;
    font-size: 0.75em;
    opacity: 0.6;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .branch-date {
    margin-left: auto;
    flex-shrink: 0;
    font-size: 0.72em;
    opacity: 0.45;
  }

  .commit-row {
    padding: 8px 12px;
    border-bottom: 1px solid rgba(255, 255, 255, 0.05);
    /* Every row reserves the stripe, so marking one does not shift its text. */
    border-left: 3px solid transparent;
    cursor: pointer;
  }
  /* Only on this machine so far. The warm colour the header badge uses, so
     the two read as the same thing. */
  .commit-row.unpushed {
    border-left-color: rgba(251, 191, 36, 0.7);
  }
  .commit-row.selected.unpushed {
    border-left-color: rgba(251, 191, 36, 0.7);
  }
  .unpushed-hash {
    color: #fcd34d;
  }
  /* As wide as its words: stretched across the column, a sentence this short
     sat at the left of a long empty bar. */
  .unpushed-summary {
    width: fit-content;
    max-width: calc(100% - 24px);
    box-sizing: border-box;
    margin: 2px 12px 6px;
    padding: 3px 8px;
    border-radius: 6px;
    background: rgba(251, 191, 36, 0.12);
    border: 1px solid rgba(251, 191, 36, 0.35);
    color: #fcd34d;
    font-size: 0.78em;
    font-weight: 600;
  }
  .commit-row:hover {
    background: rgba(255, 255, 255, 0.04);
  }
  /* The selection uses the same stripe as the unpushed mark, rather than a
     shadow of its own beside it: two stripes side by side read as a glitch.
     On an unpushed commit the stripe stays amber, and the background is what
     says it is selected. */
  .commit-row.selected {
    background: rgba(255, 255, 255, 0.09);
    border-left-color: var(--accent, #61afef);
  }
  .commit-subject {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .merge-badge {
    opacity: 0.6;
    margin-right: 3px;
  }
  .commit-meta {
    display: flex;
    /* The hash is monospace and the rest is not; aligned by their tops, the
       hash sat visibly higher than the author and the date beside it. */
    align-items: baseline;
    gap: 8px;
    margin-top: 3px;
    font-size: 0.75em;
    opacity: 0.55;
  }
  .commit-meta .author {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .commit-meta .date {
    margin-left: auto;
    flex: 0 0 auto;
  }
  .hash {
    font-family: monospace;
  }
  .commit-refs {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    margin-top: 4px;
  }
  .ref {
    padding: 1px 6px;
    border-radius: 9px;
    background: rgba(97, 175, 239, 0.16);
    color: #61afef;
    font-size: 0.7em;
  }

  /* A fixed height rather than a share of the dialog: a percentage made every
     commit give the panes below it a different amount of room, so moving
     through the list resized the file tree and the diff on every selection.
     A long message scrolls within this instead. */
  .message-resizer {
    flex: 0 0 auto;
    height: 6px;
    cursor: row-resize;
    background: transparent;
    border-bottom: 1px solid rgba(255, 255, 255, 0.08);
  }

  .message-resizer:hover {
    background: rgba(var(--accent-rgb), 0.25);
  }

  .commit-detail {
    flex: 0 0 auto;
    /* The inline style sets this when the message is open; the value here is
       the fallback for the folded state, where the subject line is all there
       is to show. */
    height: 86px;
    padding: 10px 14px;
    border-bottom: 1px solid rgba(255, 255, 255, 0.08);
    overflow-y: auto;
  }
  .detail-subject {
    display: flex;
    align-items: baseline;
    gap: 7px;
    font-weight: 600;
    cursor: pointer;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .detail-subject:hover {
    color: var(--accent, #61afef);
  }
  .fold-caret {
    opacity: 0.5;
    font-size: 0.8em;
  }
  /* Folded, it is a single bar rather than a panel with one line in it. */
  .commit-detail.collapsed {
    height: auto;
    padding: 7px 14px;
    background: var(--bg-raised);
  }
  .detail-body {
    margin: 6px 0 0;
    font-size: 0.84em;
    opacity: 0.8;
    white-space: pre-wrap;
    font-family: inherit;
  }
  .detail-meta {
    margin-top: 6px;
    font-size: 0.75em;
    opacity: 0.55;
  }

  .change-split {
    display: flex;
    flex: 1 1 auto;
    min-height: 0;
  }
  /* Set back from the diff beside it, so the list and the code do not read as
     one surface.
     Opaque rather than a translucent black: the dialog's own backdrop is a
     vertical gradient, and a see-through panel over it picks up that shading —
     the tree came out lighter at the top than the diff beside it, which is the
     "gradient background" this kept looking like. */
  .file-tree {
    flex: 0 0 auto;
    overflow-y: auto;
    border-right: 1px solid rgba(255, 255, 255, 0.05);
    background: var(--bg-surface);
    padding: 4px 0;
  }
  .tree-row {
    display: flex;
    align-items: center;
    gap: 6px;
    padding-top: 3px;
    padding-bottom: 3px;
    padding-right: 10px;
    cursor: pointer;
    font-size: 0.86em;
  }
  .tree-row:hover {
    background: rgba(255, 255, 255, 0.05);
  }
  .tree-row.selected {
    background: rgba(var(--accent-rgb), 0.12);
    box-shadow: inset 2px 0 0 var(--accent, #61afef);
  }
  .tree-row .label {
    flex: 1 1 auto;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .chevron {
    flex: 0 0 auto;
    opacity: 0.5;
    font-size: 0.8em;
  }
  .counts {
    flex: 0 0 auto;
    display: flex;
    gap: 5px;
    font-size: 0.8em;
    font-variant-numeric: tabular-nums;
  }
  .added {
    color: #98c379;
  }
  .removed {
    color: #e06c75;
  }

  /* Column, so the path bar sits above the scrolling diff rather than
     scrolling away with it — the same arrangement as the diff view. */
  .diff-side {
    flex: 1 1 auto;
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  /* Taken from the diff view so the two read as the same thing. */
  .selected-path {
    display: flex;
    align-items: center;
    height: 31px;
    box-sizing: border-box;
    gap: 8px;
    padding: 7px 12px;
    border-bottom: 1px solid rgba(255, 255, 255, 0.05);
    background: var(--bg-raised);
    font-family: 'JetBrains Mono', 'Fira Code', monospace;
    font-size: 12px;
    color: #d4d4d8;
    flex-shrink: 0;
  }
  /* The directory may shrink away, the file name never does — that is the part
     worth keeping when the path is too long for the pane. */
  .selected-text {
    display: flex;
    min-width: 0;
    overflow: hidden;
  }
  .selected-dir {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    opacity: 0.55;
  }
  .selected-name {
    flex: 0 0 auto;
  }
  .selected-stats {
    display: flex;
    flex-shrink: 0;
    gap: 6px;
    font-size: 0.9em;
    white-space: nowrap;
  }
  /* The buttons keep their size and the path gives way, which it can: it is
     already cut from the directory end. Squeezed, "Changes only" wrapped onto
     two lines and the row stretched the arrows beside it to match. */
  .selected-nav {
    margin-left: auto;
    display: flex;
    flex-shrink: 0;
    align-items: center;
    gap: 4px;
  }
  .nav-btn {
    padding: 2px 7px;
    font-size: 11px;
    line-height: 1.4;
    white-space: nowrap;
    cursor: pointer;
    border-radius: 4px;
    border: 1px solid rgba(255, 255, 255, 0.18);
    background: rgba(255, 255, 255, 0.06);
    color: inherit;
  }
  .nav-btn.wide {
    padding: 2px 10px;
  }

  .diff-viewport {
    position: relative;
    flex: 1 1 auto;
    min-height: 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
    /* Opaque, and the same black the unified pane below uses.
       Without it the side-by-side view has no background of its own, so the
       dialog's backdrop — a vertical gradient — shows through and tints the
       code a faint purple that shifts down the page. The unified pane sets
       this on itself and so never showed the problem. */
    background: var(--bg-surface);
  }

  /* Taken from the diff view, so the two behave the same way. */
  .file-hint {
    position: absolute;
    right: 18px;
    z-index: 5;
    display: flex;
    align-items: center;
    gap: 5px;
    max-width: 60%;
    padding: 3px 10px;
    font-size: 11px;
    font-family: inherit;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    cursor: pointer;
    border-radius: 12px;
    border: 1px solid rgba(97, 175, 239, 0.35);
    /* Opaque, not tinted: it sits over code, and a translucent label with text
       behind it is unreadable. */
    background: #1f2430;
    color: #c9d1d9;
    opacity: 0.9;
  }
  .file-hint:hover {
    opacity: 1;
    border-color: rgba(97, 175, 239, 0.6);
  }
  .file-hint.top {
    top: 8px;
  }
  .file-hint.bottom {
    bottom: 8px;
  }
  .nav-btn:hover {
    background: rgba(255, 255, 255, 0.14);
  }
  .nav-btn.active {
    border-color: var(--accent, #61afef);
    color: var(--accent, #61afef);
  }

  .diff-pane {
    flex: 1 1 auto;
    min-width: 0;
    overflow: auto;
    background: var(--bg-surface);
    padding: 4px 0;
    font-family: var(--terminal-font, monospace);
    font-size: 13px;
  }
  /* Kept identical to the diff view's: the two must not disagree about what an
     added line looks like. The tint alone carries added/removed, so the text
     keeps its syntax colours. */
  .diff-line {
    white-space: pre;
    padding: 0 14px;
    line-height: 19px;
    /* As wide as the widest line, not as wide as its own text. The pane
       scrolls sideways, and a row sized to its own content ends where the text
       does — so the add/remove tint stopped mid-row and the rest of the line
       showed the pane behind it, which reads as a gradient. */
    min-width: max-content;
  }
  .diff-line code {
    font-family: inherit;
    font-size: inherit;
  }
  .diff-line.add {
    background: rgba(34, 197, 94, 0.08);
  }
  .diff-line.remove {
    background: rgba(239, 68, 68, 0.08);
  }
  .diff-line.header {
    color: #7f848e;
    background: rgba(255, 255, 255, 0.03);
  }
  /* The block the arrows are on. A bar down its left edge rather than a tint:
     the add/remove tints already carry meaning here, and a second one over
     them would say two things at once about the same line. */
  .diff-line.in-block.add,
  .diff-line.in-block.remove {
    box-shadow: inset 3px 0 0 var(--accent, #61afef);
  }
  /* "diff --git", "index abc..def" and the +++/--- pair: notation about the
     file rather than its content. */
  /* Find matches, as in the diff view: a tint over the row's own colour. */
  .diff-line.hit {
    background-image: linear-gradient(rgba(250, 204, 21, 0.07), rgba(250, 204, 21, 0.07));
  }
  .diff-line.hit-current {
    background-image: linear-gradient(rgba(250, 204, 21, 0.2), rgba(250, 204, 21, 0.2));
  }
  .diff-line.meta {
    color: #6b7280;
  }
</style>
