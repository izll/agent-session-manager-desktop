<script lang="ts">
  import { tick } from 'svelte';
  import { t } from '../../i18n';
  import {
    gitBranch,
    formatBehind,
    unpushedCount,
    listGitBranches,
    currentGitTarget,
    revalidateGitBranch,
    type GitBranchEntry,
    type GitRepositoryTarget
  } from '../../stores/gitBranch';
  import { portal } from '../../utils/portal';
  import { claimMenu, releaseMenu } from '../../utils/openMenu';
  import { canOfferPush, canOfferPull, type GitSyncDirection } from '../../utils/gitSync';
  import { folderNameOf } from '../../utils/newRepository';
  import GitSyncPanel from './GitSyncPanel.svelte';
  import PublishRepositoryDialog from '../Dialogs/PublishRepositoryDialog.svelte';
  import StashDialog from '../Dialogs/StashDialog.svelte';
  import ConfirmDialog from '../Dialogs/ConfirmDialog.svelte';
  import * as App from '../../../../wailsjs/go/main/App';
  import { switchRefusal } from '../../utils/gitOps';
  import { describeGitOpError } from '../../utils/gitOpError';
  import { reportError, reportNotice } from '../../stores/appErrors';

  /** 'statusbar' matches the muted bottom-bar items; 'header' sits by the name. */
  export let variant: 'header' | 'statusbar' = 'header';

  let isOpen = false;
  let loading = false;
  let failed = false;
  let branches: GitBranchEntry[] = [];
  let total = 0;
  let truncated = false;

  let triggerRef: HTMLButtonElement;
  let menuRef: HTMLDivElement;
  /** Drops replies from a listing whose menu has already been closed/reopened. */
  let listGeneration = 0;
  /** The tab the open menu was opened for, and its list read for. What the
   *  menu does acts on it, not on whichever tab is current when a click lands. */
  let menuTarget: GitRepositoryTarget | null = null;

  /** Which count's panel is open, if any. */
  let syncOpen: GitSyncDirection | null = null;
  let syncBusy = false;
  let pushPillRef: HTMLButtonElement;
  let pullPillRef: HTMLButtonElement;

  // A local repository with nowhere to push yet is offered to GitHub. Not on
  // a server: the badge reads this computer's copy of the path there.
  $: publishable = !!$gitBranch && !$gitBranch.onServer && $gitBranch.hasRemote === false;
  let showPublish = false;
  let publishTarget: GitRepositoryTarget | null = null;
  let publishFolderName = '';

  function openPublish() {
    close();
    publishTarget = currentGitTarget();
    publishFolderName = folderNameOf($gitBranch?.path || publishTarget?.root || '');
    if (publishTarget) showPublish = true;
  }

  // Switching and creating branches from the list. One at a time; the backend
  // refuses while an agent works in the repository, and says which.
  let opBusy = false;
  let opError = '';
  /** The branch a switch was refused for because of local changes: that row
   *  offers "Stash and switch". Never forced — git's refusal stands. */
  let refusedBranch = '';
  let newBranchName = '';

  let showStashes = false;
  let stashTarget: GitRepositoryTarget | null = null;
  let showAbortConfirm = false;
  let abortTarget: GitRepositoryTarget | null = null;

  /** After every operation the badge re-reads its branch; the backend has
   *  dropped its cached answer. The diff view polls on its own. */
  function afterOp() {
    void revalidateGitBranch();
  }

  async function switchTo(name: string, stashFirst: boolean) {
    const target = menuTarget;
    if (opBusy || !target) return;
    opBusy = true;
    opError = '';
    // The offer stays while it is taken up: removing the button under the
    // click would make the window's click handler see a click outside the
    // menu, and close it.
    if (!stashFirst) refusedBranch = '';
    try {
      const result = await App.GitSwitchBranch(
        target.sessionId, target.windowIdx, target.root, target.projectId, name, stashFirst);
      close();
      if (result?.stashed) reportNotice($t('gitOps.stashedAndSwitched', { branch: result.branch || name }));
      afterOp();
    } catch (e) {
      opError = describeGitOpError(e);
      if (!stashFirst && switchRefusal(String(e)) !== null) refusedBranch = name;
    } finally {
      opBusy = false;
    }
  }

  async function createBranch() {
    const name = newBranchName.trim();
    const target = menuTarget;
    if (opBusy || !target || !name) return;
    opBusy = true;
    opError = '';
    refusedBranch = '';
    try {
      await App.GitCreateBranch(target.sessionId, target.windowIdx, target.root, target.projectId, name);
      newBranchName = '';
      close();
      afterOp();
    } catch (e) {
      opError = describeGitOpError(e);
    } finally {
      opBusy = false;
    }
  }

  function onNewBranchKeydown(e: KeyboardEvent) {
    if (e.key === 'Enter') {
      e.preventDefault();
      void createBranch();
    }
  }

  function openStashes() {
    stashTarget = menuTarget;
    close();
    if (stashTarget) showStashes = true;
  }

  function askAbortMerge() {
    abortTarget = menuTarget;
    close();
    if (abortTarget) showAbortConfirm = true;
  }

  async function abortMerge() {
    const target = abortTarget;
    abortTarget = null;
    if (!target) return;
    try {
      await App.GitMergeAbort(target.sessionId, target.windowIdx, target.root, target.projectId);
      reportNotice($t('gitOps.mergeAborted'));
    } catch (e) {
      reportError(describeGitOpError(e));
    }
    afterOp();
  }

  $: behind = formatBehind($gitBranch);
  $: unpushed = unpushedCount($gitBranch);
  $: pushable = canOfferPush($gitBranch);
  $: pullable = canOfferPull($gitBranch);
  $: tooltip = (() => {
    if (!$gitBranch) return '';
    const parts = [$t('gitBranch.tooltip', { branch: $gitBranch.branch })];
    if ($gitBranch.upstream) {
      parts.push($t('gitBranch.tooltipUpstream', { upstream: $gitBranch.upstream }));
      if ($gitBranch.behind > 0) parts.push($t('gitBranch.tooltipBehind', { count: $gitBranch.behind }));
    }
    if (unpushed > 0) parts.push($t('gitBranch.unpushed', { count: unpushed }));
    return parts.join(' · ');
  })();

  // A branch/path change under the badge invalidates whatever the menu read, so
  // the menu closes rather than showing a listing for the previous session.
  // The tracking variable is assigned INSIDE the block: Svelte 3 orders
  // reactive statements by dependency, not by source order, so a separate
  // assignment could run before this and make the comparison never fire.
  let lastBranchKey = '';
  $: {
    const key = $gitBranch ? `${$gitBranch.path}|${$gitBranch.branch}` : '';
    if (key !== lastBranchKey) {
      lastBranchKey = key;
      close();
      // A panel with a push or pull still running stays: it acts on the tab it
      // was opened for, and closing it would hide how that ended.
      if (!syncBusy) syncOpen = null;
    }
  }

  function positionMenu() {
    if (!triggerRef || !menuRef) return;
    const rect = triggerRef.getBoundingClientRect();
    const menuHeight = menuRef.offsetHeight;
    const gap = 6;

    // The header badge has room below it, the status-bar badge does not; both
    // are handled by measuring rather than by branching on the variant.
    const openUpwards = rect.bottom + gap + menuHeight > window.innerHeight;
    menuRef.style.top = openUpwards
      ? `${Math.max(gap, rect.top - gap - menuHeight)}px`
      : `${rect.bottom + gap}px`;

    const left = Math.min(rect.left, window.innerWidth - menuRef.offsetWidth - gap);
    menuRef.style.left = `${Math.max(gap, left)}px`;
  }

  async function loadBranches() {
    const generation = ++listGeneration;
    loading = true;
    failed = false;
    try {
      const target = menuTarget;
      const list = await listGitBranches(target);
      if (generation !== listGeneration) return;
      const current = currentGitTarget();
      if (!target || !current ||
          target.projectId !== current.projectId || target.sessionId !== current.sessionId ||
          target.windowIdx !== current.windowIdx || target.root !== current.root) {
        // Another tab by now: this list, and what it offers, is not its.
        close();
        return;
      }
      branches = list.branches || [];
      total = list.total;
      truncated = list.truncated;
    } catch (e) {
      console.error('Failed to list git branches:', e);
      if (generation !== listGeneration) return;
      // The badge itself keeps working; only the menu reports the failure.
      failed = true;
      branches = [];
      total = 0;
      truncated = false;
    } finally {
      if (generation === listGeneration) loading = false;
    }
  }

  async function toggle() {
    if (isOpen) {
      close();
      return;
    }
    isOpen = true;
    // One menu at a time, app-wide: the push/pull panel, this badge's twin in
    // the status bar, any other context menu. They used to sit on top of
    // each other.
    claimMenu(close);
    menuTarget = currentGitTarget();
    // Lazily: the badge is mounted for every session, so listing on render
    // would fork a git process per session instead of per click.
    loadBranches();
    await tick();
    positionMenu();
  }

  function toggleSync(direction: GitSyncDirection) {
    if (syncOpen === direction) {
      if (!syncBusy) closeSync();
      return;
    }
    if (syncBusy) return;
    close();
    syncOpen = direction;
    claimMenu(closeSync);
  }

  /** Close the push/pull panel for another menu — unless a push or pull is
   *  running: that panel shows how it ends, as elsewhere. */
  function closeSync() {
    releaseMenu(closeSync);
    if (!syncBusy) syncOpen = null;
  }

  function close() {
    if (!isOpen) return;
    isOpen = false;
    releaseMenu(close);
    // Invalidate any listing still in flight so it can't land into a menu the
    // user has already dismissed.
    listGeneration++;
    loading = false;
    opError = '';
    refusedBranch = '';
  }

  function handleWindowClick(e: MouseEvent) {
    if (!isOpen) return;
    const target = e.target as Node;
    if (triggerRef && triggerRef.contains(target)) return;
    if (menuRef && menuRef.contains(target)) return;
    close();
  }

  function handleWindowKeydown(e: KeyboardEvent) {
    if (isOpen && e.key === 'Escape') {
      e.stopPropagation();
      close();
    }
  }

  // Re-measure after the content swaps from the loading row to the real list,
  // otherwise an upward-opening menu stays anchored to its placeholder height.
  // The tracking variable is assigned INSIDE the block: Svelte 3 orders
  // reactive statements by dependency, so a separate assignment would run at an
  // unpredictable point and could make this fire on every unrelated update.
  let lastMenuSignature = '';
  $: {
    // The operation's error, the stash offer and the "working" line change
    // the height too.
    const signature = `${isOpen}|${loading}|${failed}|${branches.length}|${truncated}|${opError}|${refusedBranch}|${opBusy}`;
    if (signature !== lastMenuSignature) {
      lastMenuSignature = signature;
      if (isOpen) tick().then(positionMenu);
    }
  }

  // Kept at the end: a reactive line placed earlier can reorder the blocks
  // above, which lean on the order they are written in.
  $: merging = !!$gitBranch?.merging;
</script>

<svelte:window on:click={handleWindowClick} on:keydown={handleWindowKeydown} on:resize={close} />

<!-- Nothing is rendered outside a git repo: no icon, no placeholder, no gap. -->
{#if $gitBranch && $gitBranch.branch}
  <!-- Three controls side by side rather than one button: the counts open
       their own panels, and a button inside a button is not valid HTML. -->
  <span class="git-branch git-branch-{variant}">
    <button
      type="button"
      class="git-branch-main"
      class:open={isOpen}
      bind:this={triggerRef}
      title={tooltip}
      aria-haspopup="true"
      aria-expanded={isOpen}
      on:click|stopPropagation={toggle}
    >
      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <line x1="6" y1="3" x2="6" y2="15"/>
        <circle cx="18" cy="6" r="3"/>
        <circle cx="6" cy="18" r="3"/>
        <path d="M18 9a9 9 0 01-9 9"/>
      </svg>
      <span class="git-branch-name">{$gitBranch.branch}</span>
      {#if merging}
        <span class="git-merging" title={$t('gitOps.mergingHint')}>{$t('gitOps.merging')}</span>
      {/if}
      <svg class="git-branch-chevron" class:open={isOpen} width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <polyline points="6 9 12 15 18 9"/>
      </svg>
    </button>
    {#if unpushed > 0}
      {#if pushable}
        <button
          type="button"
          class="git-unpushed-badge git-count-action"
          class:active={syncOpen === 'push'}
          bind:this={pushPillRef}
          title={`${$t('gitBranch.unpushed', { count: unpushed })} · ${$t('gitSync.pushHint')}`}
          aria-haspopup="dialog"
          aria-expanded={syncOpen === 'push'}
          on:click|stopPropagation={() => toggleSync('push')}
        >↑ {unpushed}</button>
      {:else}
        <span class="git-unpushed-badge" title={$t('gitBranch.unpushed', { count: unpushed })}>↑ {unpushed}</span>
      {/if}
    {/if}
    {#if behind}
      {#if pullable}
        <button
          type="button"
          class="git-branch-counts git-count-action"
          class:active={syncOpen === 'pull'}
          bind:this={pullPillRef}
          title={`${$t('gitBranch.tooltipBehind', { count: $gitBranch.behind })} · ${$t('gitSync.pullHint')}`}
          aria-haspopup="dialog"
          aria-expanded={syncOpen === 'pull'}
          on:click|stopPropagation={() => toggleSync('pull')}
        >{behind}</button>
      {:else}
        <span class="git-branch-counts">{behind}</span>
      {/if}
    {/if}
  </span>
{/if}

{#if syncOpen}
  <GitSyncPanel
    direction={syncOpen}
    anchor={syncOpen === 'push' ? pushPillRef : pullPillRef}
    bind:busy={syncBusy}
    on:close={() => { releaseMenu(closeSync); syncOpen = null; }}
  />
{/if}

<PublishRepositoryDialog
  bind:show={showPublish}
  target={publishTarget}
  folderName={publishFolderName}
  on:published={() => { void revalidateGitBranch(); }}
/>

<StashDialog bind:show={showStashes} target={stashTarget} />

<ConfirmDialog
  bind:show={showAbortConfirm}
  title={$t('gitOps.abortMergeTitle')}
  message={$t('gitOps.abortMergeMessage')}
  confirmText={$t('gitOps.abortMerge')}
  cancelText={$t('common.cancel')}
  variant="warning"
  on:confirm={abortMerge}
  on:cancel={() => { abortTarget = null; }}
/>

{#if isOpen}
  <!-- The current branch is a plain row; the others switch to themselves when
       clicked. -->
  <div class="branch-menu" bind:this={menuRef} use:portal>
    <div class="branch-menu-title">{$t('gitBranch.listTitle')}</div>
    <!-- The history lives behind the branch badge because that is where a user
         already is when they are thinking about the repository. Right under
         the title, not after the list: with many branches it sat at the end
         of a long scroll. -->
    <button
      class="branch-menu-action"
      on:click={() => { close(); window.dispatchEvent(new CustomEvent('git:show-history')); }}
    >
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <circle cx="12" cy="12" r="9"/><polyline points="12 7 12 12 15 14"/>
      </svg>
      {$t('history.title')}
    </button>
    {#if publishable}
      <button class="branch-menu-action" on:click={openPublish}>
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M12 16V4"/><polyline points="7 9 12 4 17 9"/><path d="M5 20h14"/>
        </svg>
        {$t('publishRepo.menuItem')}
      </button>
    {/if}
    {#if !$gitBranch?.onServer}
      <button class="branch-menu-action" on:click={openStashes}>
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <rect x="3" y="4" width="18" height="5" rx="1"/><path d="M5 9v10h14V9"/><line x1="10" y1="13" x2="14" y2="13"/>
        </svg>
        {$t('gitOps.stashes')}
      </button>
      {#if merging}
        <button class="branch-menu-action danger" on:click={askAbortMerge}>
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <line x1="6" y1="6" x2="18" y2="18"/><line x1="18" y1="6" x2="6" y2="18"/>
          </svg>
          {$t('gitOps.abortMerge')}
        </button>
      {/if}
    {/if}
    {#if opError}
      <div class="branch-menu-note error op-error" role="alert">{opError}</div>
    {/if}
    {#if loading}
      <div class="branch-menu-note">{$t('gitBranch.listLoading')}</div>
    {:else if failed}
      <div class="branch-menu-note error">{$t('gitBranch.listError')}</div>
    {:else if branches.length === 0}
      <div class="branch-menu-note">{$t('gitBranch.listEmpty')}</div>
    {:else}
      <ul class="branch-list">
        {#each branches as branch (branch.name)}
          {#if branch.current || $gitBranch?.onServer}
            <li class="branch-row" class:current={branch.current}>
              <span class="branch-check">
                {#if branch.current}
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                    <polyline points="20 6 9 17 4 12"/>
                  </svg>
                {/if}
              </span>
              <span class="branch-row-name" title={branch.name}>{branch.name}</span>
              <span class="branch-row-hash">{branch.hash}</span>
            </li>
          {:else}
            <li class="branch-row switchable">
              <button
                type="button"
                class="branch-row-switch"
                title={$t('gitOps.switchHint', { branch: branch.name })}
                disabled={opBusy}
                on:click={() => switchTo(branch.name, false)}
              >
                <span class="branch-check"></span>
                <span class="branch-row-name">{branch.name}</span>
                <span class="branch-row-hash">{branch.hash}</span>
              </button>
            </li>
            {#if refusedBranch === branch.name}
              <li class="branch-refusal">
                <button
                  type="button"
                  class="branch-stash-switch"
                  disabled={opBusy}
                  on:click={() => switchTo(branch.name, true)}
                >{$t('gitOps.stashAndSwitch')}</button>
              </li>
            {/if}
          {/if}
        {/each}
      </ul>
      {#if truncated}
        <div class="branch-menu-note">
          {$t('gitBranch.listTruncated', { shown: branches.length, total })}
        </div>
      {/if}
    {/if}
    {#if !$gitBranch?.onServer && !loading && !failed}
      <div class="branch-new">
        <input
          type="text"
          class="branch-new-input"
          bind:value={newBranchName}
          placeholder={$t('gitOps.newBranchPlaceholder')}
          aria-label={$t('gitOps.newBranchPlaceholder')}
          spellcheck="false"
          disabled={opBusy}
          on:keydown={onNewBranchKeydown}
        />
        <button
          type="button"
          class="branch-new-create"
          disabled={opBusy || !newBranchName.trim()}
          on:click={createBranch}
        >{$t('gitOps.create')}</button>
      </div>
    {/if}
    {#if opBusy}
      <div class="branch-menu-note">{$t('gitOps.working')}</div>
    {/if}

  </div>
{/if}

<style>
  .branch-menu-action {
    display: flex;
    align-items: center;
    gap: 7px;
    width: 100%;
    padding: 8px 12px;
    margin-bottom: 4px;
    border: none;
    border-bottom: 1px solid rgba(255, 255, 255, 0.08);
    background: transparent;
    color: inherit;
    font: inherit;
    /* The menu is portalled to <body> and has no size of its own, so an
       inherited font came out larger than the 13px branch rows under it. */
    font-size: 13px;
    text-align: left;
    cursor: pointer;
  }
  .branch-menu-action:hover {
    background: rgba(255, 255, 255, 0.07);
  }
  .branch-menu-action.danger {
    color: #fca5a5;
  }

  /* A merge stopped half-way: shown on the badge itself, where it is seen
     before the next switch is attempted. */
  .git-merging {
    padding: 0 5px;
    border-radius: 8px;
    border: 1px solid rgba(251, 146, 60, 0.5);
    background: rgba(251, 146, 60, 0.15);
    color: #fdba74;
    font-size: 10px;
    font-weight: 600;
    line-height: 14px;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    flex-shrink: 0;
  }

  .git-branch {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    flex-shrink: 0;
  }

  .git-branch-main {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    background: none;
    border: none;
    padding: 0;
    font: inherit;
    color: inherit;
    cursor: pointer;
  }

  .git-branch svg {
    flex-shrink: 0;
  }

  .git-branch-name {
    font-family: 'JetBrains Mono', 'Fira Code', monospace;
    font-size: 12px;
    max-width: 180px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .git-branch-counts {
    font-size: 12px;
    color: var(--accent-light);
  }

  /* A count that opens a panel: a button reset to look like the count it
     was, with a hover ring so it reads as clickable on its own, apart from
     the branch name beside it. */
  .git-count-action {
    font-family: inherit;
    cursor: pointer;
  }

  button.git-branch-counts {
    background: none;
    border: 1px solid transparent;
    border-radius: 8px;
    padding: 0 4px;
    line-height: 16px;
  }

  button.git-branch-counts:hover,
  button.git-branch-counts.active {
    border-color: rgba(var(--accent-rgb), 0.45);
    background: rgba(var(--accent-rgb), 0.12);
  }

  button.git-unpushed-badge:hover,
  button.git-unpushed-badge.active {
    background: rgba(251, 191, 36, 0.3);
    border-color: rgba(251, 191, 36, 0.8);
  }

  /* A count, not a label: a filled pill so it reads at a glance, in the warm
     colour the app uses for "needs attention" rather than the accent, which
     the badge around it already wears. */
  .git-unpushed-badge {
    display: inline-flex;
    align-items: center;
    min-width: 18px;
    height: 16px;
    padding: 0 5px;
    border-radius: 8px;
    background: rgba(251, 191, 36, 0.18);
    border: 1px solid rgba(251, 191, 36, 0.45);
    color: #fcd34d;
    font-size: 11px;
    font-weight: 600;
    line-height: 1;
    justify-content: center;
    font-variant-numeric: tabular-nums;
  }

  /* The chevron is the only affordance saying the badge opens something; it
     stays faint so the badge still reads as a label first. */
  .git-branch-chevron {
    opacity: 0.5;
    transition: transform 0.15s ease, opacity 0.15s ease;
  }

  .git-branch-main:hover .git-branch-chevron,
  .git-branch-main.open .git-branch-chevron {
    opacity: 1;
  }

  .git-branch-chevron.open {
    transform: rotate(180deg);
  }

  .git-branch-statusbar {
    color: #6b7280;
  }

  .git-branch-statusbar .git-branch-name {
    color: #9ca3af;
  }

  .git-branch-main:hover .git-branch-name,
  .git-branch-main.open .git-branch-name {
    color: #e4e4e7;
  }

  /* In the header the branch trails the session name, so it stays subdued
     enough not to compete with it. The generous gap and the hairline before
     it read as two separate pieces of information rather than one run-on
     label — the same separation IDEs put between the file and the branch. */
  .git-branch-header {
    margin-left: 18px;
    padding-left: 18px;
    border-left: 1px solid rgba(255, 255, 255, 0.1);
    color: #6b7280;
    font-weight: 400;
  }

  .git-branch-header .git-branch-name {
    color: #9ca3af;
  }

  /* Portaled to body, so the menu's own rules need :global. */
  :global(.branch-menu) {
    position: fixed;
    z-index: 1000;
    min-width: 220px;
    max-width: 380px;
    max-height: 320px;
    overflow-y: auto;
    background: var(--bg-raised);
    border: 1px solid rgba(var(--accent-rgb), 0.3);
    border-radius: 8px;
    box-shadow: 0 8px 32px rgba(0, 0, 0, 0.5);
    padding: 6px;
  }

  :global(.branch-menu .branch-menu-title) {
    padding: 4px 8px 6px;
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: #6b7280;
  }

  :global(.branch-menu .branch-menu-note) {
    padding: 6px 8px;
    font-size: 12px;
    color: #6b7280;
    font-style: italic;
  }

  :global(.branch-menu .branch-menu-note.error) {
    color: #f87171;
    font-style: normal;
  }

  :global(.branch-menu .branch-list) {
    list-style: none;
    margin: 0;
    padding: 0;
  }

  /* Rows are <li>, have no hover state and no pointer cursor: nothing suggests
     clicking one does anything, because it does not. Text stays selectable so
     a branch name can still be copied out. */
  :global(.branch-menu .branch-row) {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 5px 8px;
    font-size: 13px;
    color: #9ca3af;
    cursor: default;
    user-select: text;
  }

  /* Other branches switch when clicked: the row is a button filling the
     item, with the hover a clickable row needs. */
  :global(.branch-menu .branch-row.switchable) {
    padding: 0;
  }

  :global(.branch-menu .branch-row-switch) {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 5px 8px;
    border: none;
    border-radius: 4px;
    background: transparent;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }

  :global(.branch-menu .branch-row-switch:hover:not(:disabled)) {
    background: rgba(255, 255, 255, 0.07);
    color: #e4e4e7;
  }

  :global(.branch-menu .branch-row-switch:disabled) {
    cursor: default;
    opacity: 0.6;
  }

  :global(.branch-menu .branch-refusal) {
    padding: 2px 8px 6px 28px;
  }

  :global(.branch-menu .branch-stash-switch),
  :global(.branch-menu .branch-new-create) {
    padding: 3px 10px;
    border-radius: 6px;
    border: 1px solid rgba(var(--accent-rgb), 0.35);
    background: rgba(var(--accent-rgb), 0.12);
    color: #e4e4e7;
    font: inherit;
    font-size: 12px;
    cursor: pointer;
    white-space: nowrap;
  }

  :global(.branch-menu .branch-stash-switch:hover:not(:disabled)),
  :global(.branch-menu .branch-new-create:hover:not(:disabled)) {
    background: rgba(var(--accent-rgb), 0.24);
  }

  :global(.branch-menu .branch-stash-switch:disabled),
  :global(.branch-menu .branch-new-create:disabled) {
    opacity: 0.4;
    cursor: default;
  }

  :global(.branch-menu .op-error) {
    white-space: pre-line;
    overflow-wrap: anywhere;
  }

  :global(.branch-menu .branch-new) {
    display: flex;
    gap: 6px;
    padding: 6px 4px 2px;
    margin-top: 4px;
    border-top: 1px solid rgba(255, 255, 255, 0.08);
  }

  :global(.branch-menu .branch-new-input) {
    flex: 1;
    min-width: 0;
    padding: 4px 8px;
    border-radius: 6px;
    border: 1px solid rgba(255, 255, 255, 0.12);
    background: rgba(0, 0, 0, 0.25);
    color: #e4e4e7;
    font-family: 'JetBrains Mono', 'Fira Code', monospace;
    font-size: 12px;
  }

  :global(.branch-menu .branch-row.current) {
    color: var(--accent-light);
    font-weight: 600;
  }

  :global(.branch-menu .branch-check) {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 12px;
    flex-shrink: 0;
  }

  :global(.branch-menu .branch-row-name) {
    font-family: 'JetBrains Mono', 'Fira Code', monospace;
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  :global(.branch-menu .branch-row-hash) {
    font-family: 'JetBrains Mono', 'Fira Code', monospace;
    font-size: 11px;
    color: #4b5563;
    flex-shrink: 0;
  }
</style>
