<script lang="ts">
  import { createEventDispatcher, onMount, onDestroy, tick } from 'svelte';
  import { get } from 'svelte/store';
  import { portal } from '../../utils/portal';
  import { menuPosition } from '../../utils/menuPosition';
  import { claimMenu, releaseMenu } from '../../utils/openMenu';
  import StatusIndicator from '../common/StatusIndicator.svelte';
  import AgentIcon from '../common/AgentIcon.svelte';
  import SessionColorDialog from '../Dialogs/SessionColorDialog.svelte';
  import SaveAsTemplateDialog from '../Dialogs/SaveAsTemplateDialog.svelte';
  import ConfirmDialog from '../Dialogs/ConfirmDialog.svelte';
  import MoveTabDialog from '../Dialogs/MoveTabDialog.svelte';
  import { TAB_DRAG_MIME, decodeTabDrag, tabDropState, type TabDropState } from '../../utils/tabMoveRules';
  import { tabDrag, endTabDrag, requestTabMove } from '../../utils/tabMove';
  import { describeBackendError } from '../../utils/backendError';
  import type { Session } from '../../stores/sessions';
  import { selectedSessionId, renameSession, deleteSession, toggleFavorite, setSessionGitHubCounts } from '../../stores/sessions';
  import { sessionGitHubRepos } from '../../stores/sessionGitHub';
  import { githubOpenCounts } from '../../stores/githubCounts';
  import { effectiveGitHubCounts, reposOfTabs, shownCounts, sessionShown, repoCountModes } from '../../utils/githubView';
  import GitHubCountBadges from './GitHubCountBadges.svelte';
  import { activeSidebarEntry, selectSidebarEntry, revealTicket, claimReveal, type SidebarSection } from '../../stores/sidebarOrder';
  import { settings } from '../../stores/settings';
  import { t } from '../../i18n';
  import { focusTerminal } from '../../utils/focus';
  import type { TabStatusInfo } from '../../stores/statusLines';
  import { yoloBadge } from '../../utils/yoloBadge';
  import { updateBadge, updateTooltip } from '../../utils/updateBadge';
  import { getAgentName } from '../../stores/agents';
  import { sortByTabOrder } from '../../utils/tabOrder';
  import { afterUnsavedChanges } from '../../stores/unsavedChanges';
  import { activeProjectId } from '../../stores/projects';
  import { chooseDiffFolder, setDiffFolder } from '../../stores/diffFolder';
  import { UnfinishedTasksForSession } from '../../../../wailsjs/go/main/App';
  import {
    gradientTextStyle,
    getNameStyle,
    getRowBackgroundStyle,
    isGradient as isGradientColor,
  } from '../../utils/rowColors';

  export let session: Session;
  export let activity: 'idle' | 'busy' | 'waiting' = 'idle';
  export let statusLine: string = '';
  export let spinnerText: string = '';
  export let tabStatuses: TabStatusInfo[] = [];
  export let index: number = 0;
  /**
   * 1-7 when Ctrl+Shift+N reaches this session, 0 when it does not.
   *
   * Only surfaced in the row's tooltip: a number printed beside every
   * favourite read as clutter in a list that already carries a status dot,
   * agent icons and badges.
   */
  export let favoriteSlot: number = 0;
  /**
   * Which part of the list this row is in. A favourite in a group is shown
   * twice, and clicking or stepping onto one copy has to be told apart from
   * the other, or the next step starts from the wrong place.
   */
  export let section: SidebarSection = 'list';

  const dispatch = createEventDispatcher();

  // Context menu state
  let showContextMenu = false;
  let contextMenuX = 0;
  let contextMenuY = 0;
  let showDeleteConfirm = false;
  let deleteTarget: { projectId: string; id: string; name: string; generation: number } | null = null;
  let deleteGeneration = 0;
  let pendingTasks: { title: string }[] = [];

  // Inline rename state
  let isRenaming = false;
  let renameValue = '';
  let renameInput: HTMLInputElement;
  let renameTarget: { projectId: string; id: string; name: string } | null = null;
  let uiProjectId = '';
  let hasUIProject = false;

  $: isSelected = $selectedSessionId === session.id;
  // The copy the keyboard is on. The other copy of a selected favourite is
  // still selected, but drawn fainter, so it is clear where the next step goes.
  $: isCursor = !!$activeSidebarEntry && $activeSidebarEntry.id === session.id &&
    $activeSidebarEntry.section === section;

  // Keep the row the cursor is on in view. Stepping past the bottom of the
  // list used to select sessions that were scrolled out of sight. Only when
  // the user moved (see revealTicket), not when the list changed under the
  // cursor — folding the favourites scrolled down to the other copy.
  let rowEl: HTMLDivElement;
  $: if (isCursor && rowEl && claimReveal($revealTicket)) void revealRow();
  async function revealRow() {
    await tick();
    rowEl?.scrollIntoView({ block: 'nearest' });
  }
  $: sessionStatus = session.status as 'running' | 'paused' | 'stopped';
  $: isGradient = isGradientColor(session.color);
  $: rowStyle = getRowBackgroundStyle(session.bgColor, session.fullRowColor);
  $: nameStyle = getNameStyle(session.color, session.bgColor, session.fullRowColor);

  // Live YOLO (bypass-permissions) state, read per-tab from the pane.
  //  - single tab  → "Y" next to the session NAME (in the badges)
  //  - multi tab   → "Y" at the end of the specific tab's status row
  //  - a crossed-out "Y" where YOLO was asked for but is not in effect
  $: singleTabYolo = tabStatuses.length === 1 ? yoloBadge(tabStatuses[0]) : '';
  $: nameYolo = sessionStatus === 'running' ? singleTabYolo : (session.autoYes ? 'on' : '');

  // YOLO shows unless switched off; the resume marker is opt-in.
  $: showYolo = !$settings?.hideYoloBadge;
  $: showResume = !!$settings?.showResumeBadge;
  /** A tab row worth drawing: it has status text, or a YOLO badge that shows. */
  // The backend lists tabs in the order they were created; the tab bar shows
  // them in the order the user dragged them into.
  $: orderedTabStatuses = sortByTabOrder(tabStatuses, session.tabOrder, (tab) => tab.windowIdx);
  $: tabRowVisible = (tab: TabStatusInfo) =>
    !!tab.statusLine || (!!yoloBadge(tab) && showYolo) || (!!updateBadge(tab) && showUpdate) || !!ghTabCounts(tab.windowIdx);

  // The open pull requests and issues, when asked for this session: in each tab's
  // row, or summed up in the session's own — where they also go when there are no
  // tab rows to put them in (stopped, or the rows hidden). Settings can hide them all.
  $: githubMode = $settings?.githubHideCounts ? '' : effectiveGitHubCounts(session.githubCounts, $settings?.githubSessionCounts);
  $: ghRepos = githubMode ? $sessionGitHubRepos[session.id] : undefined;
  $: statusRowsShown = !$settings?.hideStatusLines && sessionStatus === 'running';
  $: ghInTabs = githubMode === 'tabs' && statusRowsShown;
  // Tab rows hidden by their own switch have no place for counts; theirs stand in
  // the session's row instead.
  $: ghHiddenRows = !ghInTabs ? [] : tabStatuses.length > 1
    ? tabStatuses.filter((tab) => tab.hideStatusLine).map((tab) => tab.windowIdx)
    : session.hideStatusLine ? [session.mainWindowIndex ?? 0] : [];
  // The numbers shown: each repository counted as it chooses (Settings, or its own).
  $: ghReviews = !$settings?.githubHideReviews;
  $: ghSessionCounts = !githubMode ? null
    : !ghInTabs ? sessionShown(ghRepos, $githubOpenCounts, $settings ?? {}, ghReviews)
      : ghHiddenRows.length ? sessionShown(reposOfTabs(ghRepos, ghHiddenRows), $githubOpenCounts, $settings ?? {}, ghReviews) : null;
  $: ghTabCounts = (windowIdx: number) => {
    const repo = ghInTabs ? ghRepos?.[windowIdx] : undefined;
    if (!repo) return null;
    const modes = repoCountModes(repo, $settings ?? {});
    return shownCounts($githubOpenCounts[repo], modes.issues, modes.prs, ghReviews);
  };
  $: ghMainCounts = ghTabCounts(session.mainWindowIndex ?? 0);

  // An agent's own "newer version" notice, per tab: next to the name for a
  // single tab, at the end of the tab's row otherwise — where YOLO goes.
  $: showUpdate = !!$settings?.showUpdateBadge;
  $: nameUpdateTab = sessionStatus === 'running' && tabStatuses.length === 1 ? tabStatuses[0] : null;
  // Rebuilt when the language changes, so the tooltip follows it.
  $: updateTitle = (tab: TabStatusInfo | null) =>
    updateTooltip(tab, getAgentName(tab?.agent ?? '')).map((m) => $t(m.key, m.params)).join('\n');

  // Unique agent types for multi-agent sessions (only when 2+ different agents)
  $: uniqueAgents = (() => {
    if (tabStatuses.length <= 1) return [];
    const agents = new Set<string>();
    for (const tab of tabStatuses) {
      if (tab.agent) agents.add(tab.agent);
    }
    return agents.size > 1 ? Array.from(agents) : [];
  })();

  let isDragging = false;
  let isDragOver = false;
  // A tab from the tab bar held over this row: whether it would be taken.
  let tabDropOver: TabDropState = 'none';

  // Session ids are unique only inside a project, and keyed rows can be reused
  // for a same-id session after switching. Never carry A's menu/modal/editor
  // into B, where its next click could mutate or delete the replacement row.
  $: if (!hasUIProject) {
    hasUIProject = true;
    uiProjectId = $activeProjectId;
  } else if (uiProjectId !== $activeProjectId) {
    uiProjectId = $activeProjectId;
    closeContextMenu();
    deleteGeneration++;
    deleteTarget = null;
    pendingTasks = [];
    showDeleteConfirm = false;
    renameTarget = null;
    isRenaming = false;
    showColorDialog = false;
    showSaveAsTemplate = false;
    isDragging = false;
    isDragOver = false;
    tabDropOver = 'none';
    showMergeDialog = false;
  }

  function handleContextMenu(e: MouseEvent) {
    e.preventDefault();
    e.stopPropagation();
    contextMenuX = e.clientX;
    contextMenuY = e.clientY;
    showContextMenu = true;
    // A right-click fires contextmenu, not click, so the window listener that
    // closes menus never sees it — without this, opening this menu leaves any
    // other one on screen.
    claimMenu(closeContextMenu);
  }

  function closeContextMenu() {
    showContextMenu = false;
    releaseMenu(closeContextMenu);
  }

  function handleWindowClick() {
    if (showContextMenu) {
      closeContextMenu();
    }
  }

  async function startRename() {
    closeContextMenu();
    renameValue = session.name;
    renameTarget = { projectId: get(activeProjectId), id: session.id, name: session.name };
    isRenaming = true;
    await tick();
    renameInput?.focus();
    renameInput?.select();
  }

  async function confirmRename() {
    const target = renameTarget;
    renameTarget = null;
    if (!target || target.projectId !== get(activeProjectId) || target.id !== session.id) {
      isRenaming = false;
      return;
    }
    const trimmed = renameValue.trim();
    if (trimmed && trimmed !== target.name) {
      await renameSession(target.id, trimmed);
    }
    if (target.projectId === get(activeProjectId) && target.id === session.id) {
      isRenaming = false;
      focusTerminal();
    }
  }

  function cancelRename() {
    renameTarget = null;
    isRenaming = false;
    focusTerminal();
  }

  function handleRenameKeydown(e: KeyboardEvent) {
    e.stopPropagation();
    if (e.key === 'Enter') {
      e.preventDefault();
      confirmRename();
    } else if (e.key === 'Escape') {
      e.preventDefault();
      cancelRename();
    }
  }

  async function handleDelete() {
    closeContextMenu();
    const generation = ++deleteGeneration;
    const target = { projectId: get(activeProjectId), id: session.id, name: session.name, generation };
    deleteTarget = target;
    try {
      const tasks = await UnfinishedTasksForSession(target.id);
      if (deleteTarget?.generation !== generation || target.projectId !== get(activeProjectId)) return;
      pendingTasks = tasks || [];
    } catch {
      if (deleteTarget?.generation !== generation || target.projectId !== get(activeProjectId)) return;
      pendingTasks = [];
    }
    showDeleteConfirm = true;
  }

  function confirmDelete() {
    const target = deleteTarget;
    deleteTarget = null;
    if (!target || target.generation !== deleteGeneration || target.projectId !== get(activeProjectId)) return;
    afterUnsavedChanges(() => { void deleteSession(target.id); });
  }

  function cancelDelete() {
    deleteGeneration++;
    deleteTarget = null;
    pendingTasks = [];
  }

  const githubCountModes: { key: string; mode: '' | 'off' | 'tabs' | 'session'; label: string }[] = [
    { key: 'default', mode: '', label: 'sessionMenu.githubCountsDefault' },
    { key: 'off', mode: 'off', label: 'sessionMenu.githubCountsOff' },
    { key: 'tabs', mode: 'tabs', label: 'sessionMenu.githubCountsTabs' },
    { key: 'session', mode: 'session', label: 'sessionMenu.githubCountsSession' },
  ];
  // What following Settings means now, in the menu's own words.
  const globalCountLabels: Record<string, string> = {
    '': 'sessionMenu.githubCountsOff', tabs: 'sessionMenu.githubCountsTabs', session: 'sessionMenu.githubCountsSession',
  };

  async function handleGitHubCounts(mode: '' | 'off' | 'tabs' | 'session') {
    closeContextMenu();
    await setSessionGitHubCounts(session.id, mode);
  }

  async function handleToggleFavorite() {
    closeContextMenu();
    await toggleFavorite(session.id);
  }

  /**
   * Put the whole session on the quick-jump list.
   *
   * A negative window index means the session rather than one of its tabs, so
   * jumping to it lands on whichever tab was last open there — what "go to
   * that session" means everywhere else in the app. Adding a specific tab is
   * Alt+J, from the tab itself.
   */
  function handleAddToQuickJump() {
    closeContextMenu();
    // Named where the naming dialog lives, so every route into the list asks
    // the same question the same way.
    window.dispatchEvent(new CustomEvent('quickjump:add',
      { detail: { sessionId: session.id, windowIdx: -1 } }));
  }

  // Colour belongs to the session, so it is set from the session's own menu —
  // the tab bar's button repeated it on every tab of that one session. Opened
  // here rather than dispatched, matching GroupItem: SessionItem is rendered
  // from three places, all of which would otherwise have to forward the event.
  let showColorDialog = false;

  function handleColor() {
    closeContextMenu();
    showColorDialog = true;
  }

  // Here as well as in the diff's header: while the session's own folder is not
  // a repository the diff cannot be opened, and this is the way in.
  async function handleChooseDiffFolder() {
    closeContextMenu();
    try {
      await chooseDiffFolder(session.id, session.diffDir || session.path);
    } catch (e) {
      console.error('Failed to choose the diff folder:', e);
    }
  }

  async function handleResetDiffFolder() {
    closeContextMenu();
    try {
      await setDiffFolder(session.id, '');
    } catch (e) {
      console.error('Failed to reset the diff folder:', e);
    }
  }

  // Saving an arrangement starts from the session that already has it, so the
  // entry belongs on the session's own menu — same reasoning as the colour.
  let showSaveAsTemplate = false;

  function handleSaveAsTemplate() {
    closeContextMenu();
    showSaveAsTemplate = true;
  }

  // Merging this session into another, from its own menu. Opened here for the
  // same reason as the colour dialog: this row is rendered from three places.
  let showMergeDialog = false;

  function handleMerge() {
    closeContextMenu();
    showMergeDialog = true;
  }

  // A drag that ended anywhere — dropped on another row, or let go of —
  // leaves no row lit.
  $: if (!$tabDrag) tabDropOver = 'none';

  // Why a tab held over this row would be refused, for its tooltip.
  $: tabDropRefusal = tabDropOver === 'refused' && $tabDrag?.refusals
    ? describeBackendError($tabDrag.refusals[session.id])
    : '';

  /**
   * A tab dragged out of the tab bar, over this row.
   *
   * Told apart from a session being reordered by its drag type, the only part
   * of a drag readable before the drop. A refusing row does not call
   * preventDefault, so the cursor says "no" and nothing drops; the reason is
   * in the row's tooltip.
   */
  function handleTabDragOver(e: DragEvent): boolean {
    if (!e.dataTransfer?.types.includes(TAB_DRAG_MIME)) return false;
    tabDropOver = tabDropState($tabDrag, session.id, get(activeProjectId));
    if (tabDropOver === 'ok') {
      e.preventDefault();
      e.dataTransfer.dropEffect = 'move';
    }
    return true;
  }

  function handleTabDrop(e: DragEvent): boolean {
    if (!e.dataTransfer?.types.includes(TAB_DRAG_MIME)) return false;
    e.preventDefault();
    const state = tabDropState($tabDrag, session.id, get(activeProjectId));
    tabDropOver = 'none';
    const payload = decodeTabDrag(e.dataTransfer.getData(TAB_DRAG_MIME));
    // The tab bar the drag came from may never see its dragend once the view
    // has followed the tab elsewhere.
    endTabDrag();
    if (state !== 'ok' || !payload || payload.projectId !== get(activeProjectId) ||
        payload.sessionId === session.id) {
      return true;
    }
    requestTabMove(payload.sessionId, payload.windowIdx, session.id, payload.name, !!payload.onlyTab);
    return true;
  }

  function handleDragStart(e: DragEvent) {
    if (!e.dataTransfer) return;
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/plain', JSON.stringify({
      id: session.id,
      index,
      projectId: get(activeProjectId),
    }));
    isDragging = true;
  }

  function handleDragEnd() {
    isDragging = false;
  }

  function handleDragOver(e: DragEvent) {
    if (handleTabDragOver(e)) return;
    e.preventDefault();
    if (e.dataTransfer) {
      e.dataTransfer.dropEffect = 'move';
    }
    isDragOver = true;
  }

  function handleDragLeave() {
    isDragOver = false;
    tabDropOver = 'none';
  }

  function handleDrop(e: DragEvent) {
    if (handleTabDrop(e)) return;
    e.preventDefault();
    isDragOver = false;
    if (!e.dataTransfer) return;

    try {
      const data = JSON.parse(e.dataTransfer.getData('text/plain'));
      if (data.projectId === get(activeProjectId) && data.id && data.id !== session.id) {
        dispatch('drop', { sourceId: data.id, targetIndex: index, projectId: data.projectId });
      }
    } catch {
      // Invalid drop data
    }
  }

  onMount(() => {
    window.addEventListener('click', handleWindowClick);
  });

  onDestroy(() => {
    window.removeEventListener('click', handleWindowClick);
  });
</script>

<div
  bind:this={rowEl}
  class="session-item"
  data-session-id={session.id}
  class:selected={isSelected}
  class:echo={isSelected && !isCursor}
  class:running={sessionStatus === 'running'}
  class:dragging={isDragging}
  class:drag-over={isDragOver}
  class:tab-drop-ok={tabDropOver === 'ok'}
  class:tab-drop-refused={tabDropOver === 'refused'}
  class:compact={$settings?.compactList}
  style={rowStyle}
  title={tabDropRefusal || (favoriteSlot > 0 ? $t('sidebar.favoriteShortcut', { n: favoriteSlot }) : undefined)}
  on:click={() => selectSidebarEntry(session.id, section)}
  on:contextmenu={handleContextMenu}
  on:keydown={(e) => e.key === 'Enter' && selectSidebarEntry(session.id, section)}
  draggable="true"
  on:dragstart={handleDragStart}
  on:dragend={handleDragEnd}
  on:dragover={handleDragOver}
  on:dragleave={handleDragLeave}
  on:drop={handleDrop}
  role="button"
  tabindex="0"
>
  <div class="session-main">
    <StatusIndicator
      status={sessionStatus}
      {activity}
      size="sm"
    />

    {#if isRenaming}
      <!-- svelte-ignore a11y-autofocus -->
      <input
        class="rename-input"
        type="text"
        bind:this={renameInput}
        bind:value={renameValue}
        on:keydown={handleRenameKeydown}
        on:blur={confirmRename}
        on:click|stopPropagation
      />
    {:else}
      <span class="session-name">
        {#if isGradient}
          <!-- Two spans: the background chip outside, the gradient inside.
               background-clip: text clips a background to the letters, so on
               a single element it clipped the chip away and the chosen
               background colour was lost. -->
          <span style={nameStyle}><span style={gradientTextStyle(session.color, `font-weight: ${isSelected ? 800 : 600};`)}>{session.name}</span></span>
        {:else}
          <span style={nameStyle}>{session.name}</span>
        {/if}
      </span>
    {/if}

    {#if $settings?.showAgentIcons && !(!$settings?.hideStatusLines && sessionStatus === 'running')}
      <div class="multi-agent-icons">
        {#if uniqueAgents.length > 0}
          {#each uniqueAgents as agent}
            <AgentIcon {agent} size="xs" />
          {/each}
        {:else}
          <AgentIcon agent={session.agent} size="xs" />
        {/if}
      </div>
    {/if}

    <div class="badges">
      <!-- Which machine this session runs on. Only for remote ones: a marker
           on every session would say nothing, and most are local. -->
      {#if session.serverName}
        <span
          class="badge server"
          title={$t('servers.onServer').replace('{server}', session.serverName)}
        >&#9729;</span>
      {/if}
      {#if session.resumeSessionId && showResume}
        <span class="badge resume" title={$t('sessionItem.resumed')}>&#8635;</span>
      {/if}
      <!-- The open pull requests and issues before the star, as asked. -->
      {#if ghSessionCounts}<GitHubCountBadges counts={ghSessionCounts} highlightIssues={!$settings?.githubPlainIssues} />{/if}
      {#if session.favorite}
        <span class="badge favorite">&#9733;</span>
      {/if}
      <!-- YOLO next to the name ONLY for a single-tab session. When running we
           use the live pane state; when not running fall back to the stored
           launch flag so the marker is still visible while stopped. -->
      {#if nameYolo && showYolo}
        <span class="badge yolo" class:not-in-effect={nameYolo === 'notInEffect'}
          title={$t(nameYolo === 'on' ? 'sessionItem.yoloTooltip' : 'sessionItem.yoloNotInEffect')}>Y</span>
      {/if}
      {#if updateBadge(nameUpdateTab) && showUpdate}
        <span class="badge update {updateBadge(nameUpdateTab)}" title={updateTitle(nameUpdateTab)}>&#8593;</span>
      {/if}
    </div>
  </div>

  {#if !$settings?.hideStatusLines && sessionStatus === 'running'}
    {#if tabStatuses.length > 1}
      <!-- Multi-tab: show per-tab status lines, in the tab bar's order -->
      {#each orderedTabStatuses as tab}
        {@const ghCounts = ghTabCounts(tab.windowIdx)}
        {#if tab.hideStatusLine}
          <!-- per-tab opt-out: user hid this tab's status line -->
        {:else if tab.activity === 'busy'}
          <div class="status-text busy tab-status" data-tab-row={tab.windowIdx}>
            <span>{tab.spinnerText || tab.statusLine || ''}</span>
            {#if $settings?.showAgentIcons}<AgentIcon agent={tab.agent} size="xs" />{/if}
            {#if yoloBadge(tab) && showYolo}<span class="badge yolo" class:not-in-effect={yoloBadge(tab) === 'notInEffect'} title={$t(yoloBadge(tab) === 'on' ? 'sessionItem.yoloTooltip' : 'sessionItem.yoloNotInEffect')}>Y</span>{/if}
            {#if updateBadge(tab) && showUpdate}<span class="badge update {updateBadge(tab)}" title={updateTitle(tab)}>&#8593;</span>{/if}
            {#if ghCounts}<GitHubCountBadges counts={ghCounts} highlightIssues={!$settings?.githubPlainIssues} />{/if}
          </div>
        {:else if tab.activity === 'waiting'}
          <div class="status-text waiting tab-status" data-tab-row={tab.windowIdx}>
            <span>{$t('sessionItem.waitingInput')}</span>
            {#if $settings?.showAgentIcons}<AgentIcon agent={tab.agent} size="xs" />{/if}
            {#if yoloBadge(tab) && showYolo}<span class="badge yolo" class:not-in-effect={yoloBadge(tab) === 'notInEffect'} title={$t(yoloBadge(tab) === 'on' ? 'sessionItem.yoloTooltip' : 'sessionItem.yoloNotInEffect')}>Y</span>{/if}
            {#if updateBadge(tab) && showUpdate}<span class="badge update {updateBadge(tab)}" title={updateTitle(tab)}>&#8593;</span>{/if}
            {#if ghCounts}<GitHubCountBadges counts={ghCounts} highlightIssues={!$settings?.githubPlainIssues} />{/if}
          </div>
        {:else if tabRowVisible(tab)}
          <div class="status-text tab-status" data-tab-row={tab.windowIdx}>
            <span>{tab.statusLine}</span>
            {#if $settings?.showAgentIcons}<AgentIcon agent={tab.agent} size="xs" />{/if}
            {#if yoloBadge(tab) && showYolo}<span class="badge yolo" class:not-in-effect={yoloBadge(tab) === 'notInEffect'} title={$t(yoloBadge(tab) === 'on' ? 'sessionItem.yoloTooltip' : 'sessionItem.yoloNotInEffect')}>Y</span>{/if}
            {#if updateBadge(tab) && showUpdate}<span class="badge update {updateBadge(tab)}" title={updateTitle(tab)}>&#8593;</span>{/if}
            {#if ghCounts}<GitHubCountBadges counts={ghCounts} highlightIssues={!$settings?.githubPlainIssues} />{/if}
          </div>
        {/if}
      {/each}
    {:else}
      <!-- Single tab: original behavior. YOLO shows next to the name (badges),
           not in the status line. -->
      {#if session.hideStatusLine}
        <!-- user hid this session's status line -->
      {:else if activity === 'busy'}
        <div class="status-text busy tab-status" data-tab-row={session.mainWindowIndex ?? 0}>
          <span>{spinnerText || statusLine || ''}</span>
          {#if $settings?.showAgentIcons}<AgentIcon agent={session.agent} size="xs" />{/if}
          {#if ghMainCounts}<GitHubCountBadges counts={ghMainCounts} highlightIssues={!$settings?.githubPlainIssues} />{/if}
        </div>
      {:else if activity === 'waiting'}
        <div class="status-text waiting tab-status" data-tab-row={session.mainWindowIndex ?? 0}>
          <span>{$t('sessionItem.waitingInput')}</span>
          {#if $settings?.showAgentIcons}<AgentIcon agent={session.agent} size="xs" />{/if}
          {#if ghMainCounts}<GitHubCountBadges counts={ghMainCounts} highlightIssues={!$settings?.githubPlainIssues} />{/if}
        </div>
      {:else if statusLine || ghMainCounts}
        <div class="status-text tab-status" data-tab-row={session.mainWindowIndex ?? 0}>
          <span>{statusLine}</span>
          {#if $settings?.showAgentIcons}<AgentIcon agent={session.agent} size="xs" />{/if}
          {#if ghMainCounts}<GitHubCountBadges counts={ghMainCounts} highlightIssues={!$settings?.githubPlainIssues} />{/if}
        </div>
      {/if}
    {/if}
  {/if}
</div>

{#if showContextMenu}
  <div
    class="context-menu"
    use:portal
    use:menuPosition={{ x: contextMenuX, y: contextMenuY }}
    on:click|stopPropagation
  >
    <button class="context-menu-item" on:click={startRename}>
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/>
        <path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/>
      </svg>
      {$t('sessionMenu.rename')}
    </button>
    <button class="context-menu-item" on:click={handleToggleFavorite}>
      <svg width="14" height="14" viewBox="0 0 24 24" fill={session.favorite ? 'currentColor' : 'none'} stroke="currentColor" stroke-width="2">
        <polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/>
      </svg>
      {session.favorite ? $t('sessionMenu.unfavorite') : $t('sessionMenu.favorite')}
    </button>
    <button class="context-menu-item" on:click={handleAddToQuickJump}>
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <polyline points="13 17 18 12 13 7"/><polyline points="6 17 11 12 6 7"/>
      </svg>
      {$t('sessionMenu.addToQuickJump')}
    </button>
    <button class="context-menu-item" on:click={handleColor}>
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <circle cx="13.5" cy="6.5" r=".5"/><circle cx="17.5" cy="10.5" r=".5"/>
        <circle cx="8.5" cy="7.5" r=".5"/><circle cx="6.5" cy="12.5" r=".5"/>
        <path d="M12 2C6.5 2 2 6.5 2 12s4.5 10 10 10c.926 0 1.648-.746 1.648-1.688 0-.437-.18-.835-.437-1.125-.29-.289-.438-.652-.438-1.125a1.64 1.64 0 0 1 1.668-1.668h1.996c3.051 0 5.555-2.503 5.555-5.554C21.965 6.012 17.461 2 12 2z"/>
      </svg>
      {$t('sessionMenu.color')}
    </button>
    {#if !session.serverId}
      <button
        class="context-menu-item"
        data-menu-action="diff-folder"
        title={session.diffDir ? $t('diffFolder.current', { path: session.diffDir }) : $t('diffFolder.hint')}
        on:click={handleChooseDiffFolder}
      >
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>
          <path d="M9 14h6M12 11v6"/>
        </svg>
        {$t('diffFolder.choose')}
      </button>
      {#if session.diffDir}
        <button class="context-menu-item" data-menu-action="diff-folder-reset" on:click={handleResetDiffFolder}>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/>
          </svg>
          {$t('diffFolder.reset')}
        </button>
      {/if}
    {/if}
    <!-- Where the session list shows this session's open pull requests and issues. -->
    <div class="context-menu-caption">{$t('sessionMenu.githubCounts')}</div>
    {#each githubCountModes as choice (choice.key)}
      <button class="context-menu-item" role="menuitemradio" data-github-counts={choice.key}
        aria-checked={(session.githubCounts || '') === choice.mode}
        on:click={() => handleGitHubCounts(choice.mode)}>
        <span class="radio-mark" aria-hidden="true">{(session.githubCounts || '') === choice.mode ? '●' : '○'}</span>
        {choice.key === 'default'
          ? $t(choice.label, { current: $t(globalCountLabels[$settings?.githubSessionCounts || '']) })
          : $t(choice.label)}
      </button>
    {/each}
    <button class="context-menu-item" on:click={handleSaveAsTemplate}>
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/>
        <polyline points="17 21 17 13 7 13 7 21"/>
        <polyline points="7 3 7 8 15 8"/>
      </svg>
      {$t('sessionMenu.saveAsTemplate')}
    </button>
    <button class="context-menu-item" data-menu-action="merge-into" on:click={handleMerge}>
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <path d="M6 3v6a6 6 0 0 0 6 6h6"/>
        <polyline points="15 12 18 15 15 18"/>
        <line x1="6" y1="21" x2="6" y2="15"/>
      </svg>
      {$t('sessionMenu.mergeInto')}
    </button>
    <button class="context-menu-item danger" on:click={handleDelete}>
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <polyline points="3 6 5 6 21 6"/>
        <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>
      </svg>
      {$t('sessionMenu.delete')}
    </button>
  </div>
{/if}

<SessionColorDialog bind:show={showColorDialog} {session} />
<SaveAsTemplateDialog bind:show={showSaveAsTemplate} {session} />
<MoveTabDialog bind:show={showMergeDialog} mode="merge" sourceId={session.id} name={session.name} />
<ConfirmDialog
  bind:show={showDeleteConfirm}
  title={$t('confirm.deleteSession')}
  message={pendingTasks.length
    ? $t('confirm.deleteSessionMessage', { name: deleteTarget?.name || '' }) + '\n\n' +
      $t('confirm.deleteSessionTasks', { count: String(pendingTasks.length) }) + '\n' +
      pendingTasks.slice(0, 5).map((task) => '• ' + task.title).join('\n') +
      (pendingTasks.length > 5 ? '\n…' : '')
    : $t('confirm.deleteSessionMessage', { name: deleteTarget?.name || '' })}
  confirmText={$t('confirm.deleteConfirm')}
  cancelText={$t('common.cancel')}
  variant="danger"
  on:confirm={confirmDelete}
  on:cancel={cancelDelete}
/>

<style>
  .context-menu-caption {
    padding: 6px 12px 2px;
    font-size: 11px;
    color: #a1a1aa;
    border-top: 1px solid rgba(255, 255, 255, 0.08);
    margin-top: 4px;
  }
  .radio-mark { width: 14px; text-align: center; font-size: 10px; }
  /* ORIGINAL SESSION ITEM STYLES (for restoring later):
  .session-item {
    background: rgba(255, 255, 255, 0.02);
    border: 1px solid rgba(255, 255, 255, 0.04);
  }
  .session-item:hover {
    background: rgba(255, 255, 255, 0.05);
    border-color: rgba(255, 255, 255, 0.08);
  }
  .session-item.selected {
    background: rgba(var(--accent-rgb), 0.12);
    border-color: rgba(var(--accent-rgb), 0.3);
    box-shadow: 0 0 0 1px rgba(var(--accent-rgb), 0.1), 0 4px 12px rgba(0, 0, 0, 0.2);
  }
  .session-item.selected:hover {
    background: rgba(var(--accent-rgb), 0.15);
  }
  .session-item.running {
    background: rgba(255, 255, 255, 0.03);
  }
  */

  .session-item {
    padding: 10px 12px;
    margin: 4px 0;
    border-radius: 10px;
    cursor: pointer;
    transition: all 0.2s ease;
    background: rgba(255, 255, 255, 0.01);
    border: 1px solid rgba(255, 255, 255, 0.02);
    position: relative;
  }

  .session-item:hover {
    background: rgba(255, 255, 255, 0.025);
    border-color: rgba(255, 255, 255, 0.04);
    transform: translateX(2px);
  }

  .session-item.selected {
    background: rgba(var(--accent-rgb), 0.15);
    border-color: rgba(var(--accent-rgb), 0.4);
    box-shadow:
      0 0 0 1px rgba(var(--accent-rgb), 0.15),
      0 4px 12px rgba(0, 0, 0, 0.2);
  }

  .session-item.selected:hover {
    background: rgba(var(--accent-rgb), 0.2);
  }

  /* The same session, shown in its other place (favourites and its group). */
  .session-item.selected.echo {
    background: rgba(var(--accent-rgb), 0.06);
    border-color: rgba(var(--accent-rgb), 0.2);
    box-shadow: none;
  }

  /* Running indicator - subtle glow effect */
  .session-item.running:not(.selected) {
    background: rgba(255, 255, 255, 0.015);
  }

  .session-main {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  .session-name {
    flex: 1;
    font-size: 13px;
    font-weight: 500;
    color: #d4d4d8;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    letter-spacing: 0.01em;
  }

  .rename-input {
    flex: 1;
    font-size: 13px;
    font-weight: 500;
    color: #e4e4e7;
    background: rgba(var(--accent-rgb), 0.15);
    border: 1px solid rgba(var(--accent-rgb), 0.4);
    border-radius: 4px;
    padding: 2px 6px;
    outline: none;
    min-width: 0;
  }

  .rename-input:focus {
    border-color: rgba(var(--accent-rgb), 0.7);
    box-shadow: 0 0 0 2px rgba(var(--accent-rgb), 0.2);
  }

  .session-item:hover .session-name span {
    color: #e4e4e7;
  }

  .session-item.selected .session-name span {
    color: #fff;
    font-weight: 600;
  }

  .multi-agent-icons {
    display: flex;
    align-items: center;
    gap: 3px;
    opacity: 0.7;
    flex-shrink: 0;
  }

  .badges {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .badge {
    font-size: 10px;
    font-weight: 700;
    padding: 2px 5px;
    border-radius: 4px;
    text-transform: uppercase;
    letter-spacing: 0.02em;
  }

  .badge.favorite {
    color: #fbbf24;
    background: transparent;
    text-shadow: 0 0 10px rgba(251, 191, 36, 0.8);
    font-size: 13px;
    padding: 0;
  }

  .badge.server {
    color: #60a5fa;
    font-size: 12px;
  }

  .badge.resume {
    color: var(--accent-light);
    background: rgba(var(--accent-rgb), 0.1);
    border: 1px solid rgba(var(--accent-rgb), 0.25);
    font-size: 11px;
    padding: 0 4px;
  }

  .badge.yolo {
    color: #ff6b6b;
    background: rgba(255, 107, 107, 0.1);
    border: 1px solid rgba(255, 107, 107, 0.25);
    font-size: 9px;
  }

  /* Asked for, not in effect: amber and struck through. */
  .badge.yolo.not-in-effect {
    color: #fbbf24;
    background: rgba(251, 191, 36, 0.1);
    border-color: rgba(251, 191, 36, 0.3);
    text-decoration: line-through;
  }

  /* An agent update: blue when it can wait, amber when the agent is sitting
     on the prompt, green when installed and only a restart is left. */
  .badge.update {
    color: #60a5fa;
    background: rgba(96, 165, 250, 0.1);
    border: 1px solid rgba(96, 165, 250, 0.3);
    font-size: 9px;
  }

  .badge.update.blocking {
    color: #fbbf24;
    background: rgba(251, 191, 36, 0.1);
    border-color: rgba(251, 191, 36, 0.3);
  }

  .badge.update.restart {
    color: #4ade80;
    background: rgba(74, 222, 128, 0.1);
    border-color: rgba(74, 222, 128, 0.3);
  }

  .status-text.tab-status .badge.update {
    flex: 0 0 auto;
    overflow: visible;
    padding: 0 4px;
    line-height: 13px;
    align-self: center;
  }

  .status-text {
    font-size: 11px;
    line-height: 14px;
    height: 14px;
    color: #888888;
    margin-top: 6px;
    margin-left: 18px;
    font-style: italic;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .status-text.tab-status {
    display: flex;
    align-items: center;
    gap: 4px;
    margin-top: 3px;
    /* Override the fixed 14px height + clip from .status-text so a slightly
       taller badge (the YOLO "Y") isn't cut off at the top/bottom. */
    height: auto;
    min-height: 14px;
    overflow: visible;
  }

  .status-text.tab-status:first-child {
    margin-top: 6px;
  }

  .status-text.tab-status span {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* The YOLO "Y" badge at the end of a tab row must stay compact, not stretch
     like the status text span above, and must fit the short row height. */
  .status-text.tab-status .badge.yolo {
    flex: 0 0 auto;
    overflow: visible;
    padding: 0 4px;
    line-height: 13px;
    font-size: 9px;
    align-self: center;
  }

  .status-text.busy {
    color: #FFA500;
  }

  .status-text.waiting {
    color: #00CED1;
  }

  /* Stopped sessions are slightly faded */
  .session-item:not(.running) {
    opacity: 0.7;
  }

  .session-item:not(.running):hover {
    opacity: 0.85;
  }

  .session-item:not(.running).selected {
    opacity: 1;
  }

  /* Drag & Drop styles */
  .session-item.dragging {
    opacity: 0.5;
    transform: scale(0.98);
  }

  .session-item.drag-over {
    border-color: rgba(var(--accent-rgb), 0.6);
    background: rgba(var(--accent-rgb), 0.15);
    box-shadow: 0 0 0 2px rgba(var(--accent-rgb), 0.2);
  }

  /* A tab held over the row: a session that would take it, or one that
     would refuse it (the reason is the row's tooltip). */
  .session-item.tab-drop-ok {
    border-color: rgba(var(--accent-rgb), 0.7);
    background: rgba(var(--accent-rgb), 0.18);
    box-shadow: inset 0 0 0 1px rgba(var(--accent-rgb), 0.5);
  }

  .session-item.tab-drop-refused {
    border-color: rgba(239, 68, 68, 0.55);
    background: rgba(239, 68, 68, 0.08);
    cursor: not-allowed;
  }

  .session-item.drag-over::before {
    content: '';
    position: absolute;
    top: -2px;
    left: 0;
    right: 0;
    height: 2px;
    background: var(--accent);
    border-radius: 1px;
  }

  /* Context menu */
  .context-menu {
    position: fixed;
    z-index: 1000;
    min-width: 160px;
    background: var(--bg-raised);
    border: 1px solid rgba(var(--accent-rgb), 0.3);
    border-radius: 8px;
    box-shadow: 0 8px 32px rgba(0, 0, 0, 0.5);
    padding: 4px;
  }

  .context-menu-item {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 8px 12px;
    font-size: 13px;
    color: #e4e4e7;
    background: none;
    border: none;
    border-radius: 6px;
    cursor: pointer;
    transition: all 0.15s ease;
    text-align: left;
  }

  .context-menu-item:hover {
    background: rgba(var(--accent-rgb), 0.15);
  }

  .context-menu-item.danger {
    color: #f87171;
  }

  .context-menu-item.danger:hover {
    background: rgba(239, 68, 68, 0.15);
  }

  /* Compact mode */
  .session-item.compact {
    padding: 5px 10px;
    margin: 1px 0;
    border-radius: 6px;
  }

  .session-item.compact .session-main {
    gap: 6px;
  }

  .session-item.compact .session-name {
    font-size: 13px;
  }

  .session-item.compact .status-text {
    margin-top: 2px;
    margin-left: 14px;
    font-size: 10px;
    line-height: 12px;
    height: 12px;
  }

  .session-item.compact .status-text.tab-status {
    gap: 3px;
    margin-top: 1px;
  }

  .session-item.compact .status-text.tab-status:first-child {
    margin-top: 2px;
  }

  .session-item.compact .badge {
    font-size: 7px;
    padding: 1px 4px;
  }

  .session-item.compact .badge.favorite {
    font-size: 11px;
  }

  .session-item.compact .badge.resume {
    font-size: 9px;
    padding: 0 3px;
  }
</style>
