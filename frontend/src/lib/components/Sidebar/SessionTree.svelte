<script lang="ts">
  import SessionItem from './SessionItem.svelte';
  import GroupItem from './GroupItem.svelte';
  import NewSessionDropZone from './NewSessionDropZone.svelte';
  import {
    sessions,
    favorites,
    favoritesCollapsed,
    toggleFavoritesCollapsed,
    sessionsByActivity,
    groups,
    sessionsByGroup,
    ungroupedSessions,
    searchFilter,
    sidebarActivityFilter,
    sidebarFiltered,
    moveSessionToIndex,
    assignToGroup,
    isLoading
  } from '../../stores/sessions';
  import { onDestroy } from 'svelte';
  import { startSessionGitHub } from '../../stores/sessionGitHub';
  import { activities, getActivity } from '../../stores/activities';
  import { statusLines, spinnerTexts, tabStatuses, getStatusLine } from '../../stores/statusLines';
  import { settings, saveSettings } from '../../stores/settings';
  import { t } from '../../i18n';
  import { portal } from '../../utils/portal';
  import { menuPosition } from '../../utils/menuPosition';
  import { claimMenu, releaseMenu } from '../../utils/openMenu';
  import { ACTIVE_WITHIN_CHOICES, isActivityFilterOn, type ActivityFilter } from '../../utils/sessionFilter';
  import { activeProjectId } from '../../stores/projects';

  function toggleSortByActivity() {
    void saveSettings({ sortByActivity: !$settings?.sortByActivity });
  }

  // The activity filter menu. A choice closes it: it used to stay open so
  // both halves could be set in one go, but the usual case is a single
  // choice, after which the open menu only covered the list it had filtered.
  let filterMenuOpen = false;
  let filterMenuAnchor = { x: 0, y: 0 };
  let filterButton: HTMLButtonElement;

  const WINDOW_LABELS: Record<number, string> = {
    0: 'sidebar.filterAnyTime',
    1: 'sidebar.filterDay',
    7: 'sidebar.filterWeek',
    30: 'sidebar.filterMonth',
  };

  function toggleFilterMenu() {
    if (filterMenuOpen) {
      closeFilterMenu();
      return;
    }
    const rect = filterButton.getBoundingClientRect();
    filterMenuAnchor = { x: rect.left, y: rect.bottom + 4 };
    filterMenuOpen = true;
    claimMenu(closeFilterMenu);
  }

  function closeFilterMenu() {
    filterMenuOpen = false;
    releaseMenu(closeFilterMenu);
  }

  function handleWindowKeydown(e: KeyboardEvent) {
    if (filterMenuOpen && e.key === 'Escape') {
      e.stopPropagation();
      closeFilterMenu();
    }
  }

  function toggleHideInactive() {
    closeFilterMenu();
    void saveSettings({ sidebarHideInactive: !$sidebarActivityFilter.hideInactive });
  }

  function setActiveWithin(days: number) {
    closeFilterMenu();
    void saveSettings({ sidebarActiveWithinDays: days });
  }

  /** Everything that narrows the list, search included, back off. */
  function clearFilters() {
    closeFilterMenu();
    searchFilter.set('');
    if (isActivityFilterOn($sidebarActivityFilter)) {
      void saveSettings({ sidebarHideInactive: false, sidebarActiveWithinDays: 0 });
    }
  }

  /** The tooltip: what the button does, or what is filtered while it is on. */
  function filterTitle(filter: ActivityFilter, translate: typeof $t): string {
    if (!isActivityFilterOn(filter)) return translate('sidebar.filter');
    const parts: string[] = [];
    if (filter.hideInactive) parts.push(translate('sidebar.filterHideInactive'));
    if (filter.activeWithinDays > 0) parts.push(translate(WINDOW_LABELS[filter.activeWithinDays]));
    return translate('sidebar.filterActive', { filters: parts.join(' · ') });
  }

  $: activityFilterOn = isActivityFilterOn($sidebarActivityFilter);
  $: filterButtonTitle = filterTitle($sidebarActivityFilter, $t);

  // Nothing left on screen although the project has sessions: the search or
  // the filter emptied the list, and it has to say so.
  $: listEmpty = $settings?.sortByActivity
    ? $sessionsByActivity.length === 0
    : $favorites.length === 0 && $ungroupedSessions.length === 0 &&
      Array.from($sessionsByGroup.values()).every((arr) => arr.length === 0);
  // While filtering, a group with nothing left to show is hidden.
  $: visibleGroupCount = $sidebarFiltered
    ? $groups.filter((g) => ($sessionsByGroup.get(g.id) || []).length > 0).length
    : $groups.length;

  export let onNewSession: () => void;
  export let onNewGroup: () => void;
  export let onCollapse: () => void;

  let ungroupedDragOver = false;
  let sessionListEl: HTMLDivElement;
  let autoScrollRAF: number | null = null;

  // Auto-scroll zone: covers top/bottom 40% of the list for large responsive zone
  // Speed increases as cursor gets closer to the edge
  const SCROLL_ZONE_RATIO = 0.4; // 40% of list height from each edge
  const SCROLL_SPEED_MIN = 2;
  const SCROLL_SPEED_MAX = 20;

  function handleListDragOver(e: DragEvent) {
    if (!sessionListEl) return;
    const rect = sessionListEl.getBoundingClientRect();
    const y = e.clientY - rect.top;
    const height = rect.height;
    const zone = Math.max(80, height * SCROLL_ZONE_RATIO);

    if (autoScrollRAF) cancelAnimationFrame(autoScrollRAF);

    if (y < zone) {
      // Near top - scroll up, speed increases toward edge
      const intensity = 1 - (y / zone);
      const speed = SCROLL_SPEED_MIN + (SCROLL_SPEED_MAX - SCROLL_SPEED_MIN) * (intensity * intensity);
      autoScrollStep(-speed);
    } else if (y > height - zone) {
      // Near bottom - scroll down
      const intensity = 1 - ((height - y) / zone);
      const speed = SCROLL_SPEED_MIN + (SCROLL_SPEED_MAX - SCROLL_SPEED_MIN) * (intensity * intensity);
      autoScrollStep(speed);
    } else {
      autoScrollRAF = null;
    }
  }

  function autoScrollStep(delta: number) {
    if (!sessionListEl) return;
    sessionListEl.scrollTop += delta;
    autoScrollRAF = requestAnimationFrame(() => autoScrollStep(delta));
  }

  function stopAutoScroll() {
    if (autoScrollRAF) {
      cancelAnimationFrame(autoScrollRAF);
      autoScrollRAF = null;
    }
  }

  // Allow mouse wheel scrolling during drag (browsers may block default scroll during DnD)
  let isDragging = false;

  function handleDragStartGlobal() {
    isDragging = true;
  }

  function handleDragEndGlobal() {
    isDragging = false;
    stopAutoScroll();
  }

  // The open pull requests and issues of the sessions that show them.
  const stopSessionGitHub = startSessionGitHub();
  onDestroy(stopSessionGitHub);

  onDestroy(() => {
    stopAutoScroll();
  });

  async function handleSessionDrop(e: CustomEvent<{ sourceId: string; targetIndex: number; projectId: string }>) {
    const { sourceId, targetIndex, projectId } = e.detail;
    if (projectId !== $activeProjectId) return;
    await moveSessionToIndex(sourceId, targetIndex);
  }

  function handleUngroupedDragOver(e: DragEvent) {
    e.preventDefault();
    if (e.dataTransfer) {
      e.dataTransfer.dropEffect = 'move';
    }
    ungroupedDragOver = true;
  }

  function handleUngroupedDragLeave() {
    ungroupedDragOver = false;
  }

  async function handleUngroupedDrop(e: DragEvent) {
    e.preventDefault();
    ungroupedDragOver = false;
    if (!e.dataTransfer) return;

    try {
      const data = JSON.parse(e.dataTransfer.getData('text/plain'));
      if (data.projectId === $activeProjectId && data.id) {
        const session = $sessions.find(s => s.id === data.id);
        if (session && session.groupId) {
          await assignToGroup(data.id, '');
        }
      }
    } catch {
      // Invalid drop data
    }
  }

  // Which Ctrl+Shift+N reaches a favourite, or 0 for the ones past the last
  // slot. Stops at 7 to match App.svelte, where Ctrl+Shift+8 already toggles
  // the favourite mark.
  //
  // Counted from the UNFILTERED list, like the shortcut itself: numbering the
  // rows as they appear would renumber them as the search box narrows the
  // list, and the badge would stop matching the key that works.
  const FAVORITE_SLOTS = 7;
  $: favoriteOrder = $sessions.filter(s => s.favorite).map(s => s.id);
  $: favoriteSlot = (id: string) => {
    const i = favoriteOrder.indexOf(id);
    return i >= 0 && i < FAVORITE_SLOTS ? i + 1 : 0;
  };

  // Count sessions by status
  $: statusCounts = (() => {
    let busy = 0, waiting = 0, idle = 0, stopped = 0;
    for (const session of $sessions) {
      if (session.status !== 'running') {
        stopped++;
      } else {
        const activity = $activities[session.id];
        if (activity === 'busy') busy++;
        else if (activity === 'waiting') waiting++;
        else idle++;
      }
    }
    return { busy, waiting, idle, stopped };
  })();
</script>

<svelte:window on:click={() => filterMenuOpen && closeFilterMenu()} on:keydown={handleWindowKeydown} />

<div class="session-tree" class:compact={$settings?.compactList}>
  <!-- Status Summary -->
  {#if $sessions.length > 0}
    <div class="status-summary">
      <span class="status-item busy" title={$t('sidebar.statusBusy')} class:dimmed={statusCounts.busy === 0}>
        <span class="status-dot"></span>
        <span class="status-count">{statusCounts.busy}</span>
      </span>
      <span class="status-item waiting" title={$t('sidebar.statusWaiting')} class:dimmed={statusCounts.waiting === 0}>
        <span class="status-dot"></span>
        <span class="status-count">{statusCounts.waiting}</span>
      </span>
      <span class="status-item idle" title={$t('sidebar.statusIdle')} class:dimmed={statusCounts.idle === 0}>
        <span class="status-dot"></span>
        <span class="status-count">{statusCounts.idle}</span>
      </span>
      <span class="status-item stopped" title={$t('sidebar.statusStopped')} class:dimmed={statusCounts.stopped === 0}>
        <span class="status-dot"></span>
        <span class="status-count">{statusCounts.stopped}</span>
      </span>
    </div>
  {/if}

  <!-- Search -->
  <div class="search-container">
    <div class="search-box">
      <svg class="search-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <circle cx="11" cy="11" r="8"/>
        <path d="M21 21l-4.35-4.35"/>
      </svg>
      <input
        type="text"
        placeholder={$t('sidebar.searchPlaceholder')}
        class="search-input"
        bind:value={$searchFilter}
      />
    </div>
    <!-- Ordering, not filtering: the list beneath is the same sessions,
         arranged by when each last did something. -->
    <button
      class="sort-toggle"
      class:active={$settings?.sortByActivity}
      title={$settings?.sortByActivity ? $t('sidebar.sortDefault') : $t('sidebar.sortByActivity')}
      on:click={toggleSortByActivity}
    >
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <path d="M3 6h13M3 12h9M3 18h5"/>
        <path d="M19 8v11M16 16l3 3 3-3"/>
      </svg>
    </button>
    <!-- Filtering: hides sessions by whether they run and how recently they
         did anything. Applies in either order. -->
    <button
      bind:this={filterButton}
      class="sort-toggle filter-toggle"
      class:active={activityFilterOn}
      class:open={filterMenuOpen}
      title={filterButtonTitle}
      aria-label={filterButtonTitle}
      aria-haspopup="menu"
      aria-expanded={filterMenuOpen}
      on:click|stopPropagation={toggleFilterMenu}
    >
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <path d="M3 5h18l-7 8.5V19l-4 2v-7.5L3 5z"/>
      </svg>
      {#if activityFilterOn}<span class="filter-dot"></span>{/if}
    </button>
  </div>

  {#if filterMenuOpen}
    <div
      class="context-menu filter-menu"
      role="menu"
      tabindex="-1"
      use:portal
      use:menuPosition={filterMenuAnchor}
      on:click|stopPropagation
      on:keydown={handleWindowKeydown}
    >
      <button
        class="context-menu-item"
        role="menuitemcheckbox"
        aria-checked={$sidebarActivityFilter.hideInactive}
        on:click={toggleHideInactive}
      >
        <span class="menu-check">{#if $sidebarActivityFilter.hideInactive}✓{/if}</span>
        {$t('sidebar.filterHideInactive')}
      </button>
      <div class="menu-separator"></div>
      <div class="menu-label">{$t('sidebar.filterLastActivity')}</div>
      {#each ACTIVE_WITHIN_CHOICES as days (days)}
        <button
          class="context-menu-item"
          role="menuitemradio"
          aria-checked={$sidebarActivityFilter.activeWithinDays === days}
          on:click={() => setActiveWithin(days)}
        >
          <span class="menu-check">{#if $sidebarActivityFilter.activeWithinDays === days}✓{/if}</span>
          {$t(WINDOW_LABELS[days])}
        </button>
      {/each}
      {#if activityFilterOn}
        <div class="menu-separator"></div>
        <button class="context-menu-item" on:click={clearFilters}>
          <span class="menu-check"></span>
          {$t('sidebar.filterClear')}
        </button>
      {/if}
    </div>
  {/if}

  <!-- Session List -->
  <!-- svelte-ignore a11y-no-static-element-interactions -->
  <div class="session-list" bind:this={sessionListEl} on:dragover={handleListDragOver} on:dragstart={handleDragStartGlobal} on:dragend={handleDragEndGlobal} on:drop={handleDragEndGlobal}>
    {#if $settings?.sortByActivity}
      <!-- One flat list, most recently active first. No groups and no
           favourites section: this view answers "where was I", and a
           session pinned to the top for being important is not an answer
           to that. -->
      {#each $sessionsByActivity as session (session.id)}
        <SessionItem {session} index={$sessions.findIndex(s => s.id === session.id)} favoriteSlot={favoriteSlot(session.id)} activity={getActivity(session.id, $activities)} statusLine={getStatusLine(session.id, $statusLines)} spinnerText={$spinnerTexts[session.id] || ''} tabStatuses={$tabStatuses[session.id] || []} on:drop={handleSessionDrop} />
      {/each}
      {#if $sessions.length > 0 && listEmpty}
        <div class="no-matches">
          {activityFilterOn ? $t('sidebar.filterNoMatches') : $t('sidebar.noMatches')}
          <button class="clear-filter-btn" on:click={clearFilters}>{$t('sidebar.filterClear')}</button>
        </div>
      {/if}
    {:else}
    <!-- Favorites -->
    <!-- Folds like a group does: the header stays, with the count, and the
         rows go. Nothing is lost by it — every favourite is also in the list
         below, in its group or (while folded) among the ungrouped sessions.
         A search does not unfold it, as it does not unfold a group; the count
         says how many favourites match. -->
    {#if $favorites.length > 0}
      <div class="section" class:collapsed={$favoritesCollapsed}>
        <button
          class="section-header favorites"
          aria-expanded={!$favoritesCollapsed}
          title={$favoritesCollapsed ? $t('sidebar.expandFavorites') : $t('sidebar.collapseFavorites')}
          on:click={() => void toggleFavoritesCollapsed()}
        >
          <span class="chevron" class:expanded={!$favoritesCollapsed}>
            <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor">
              <path d="M9 18l6-6-6-6"/>
            </svg>
          </span>
          <span class="star">★</span>
          <span class="favorites-label">{$t('sidebar.favorites')}</span>
          <span class="favorites-count">{$favorites.length}</span>
        </button>
        {#if !$favoritesCollapsed}
          {#each $favorites as session, i (session.id)}
            <SessionItem {session} section="favorites" index={$sessions.findIndex(s => s.id === session.id)} favoriteSlot={favoriteSlot(session.id)} activity={getActivity(session.id, $activities)} statusLine={getStatusLine(session.id, $statusLines)} spinnerText={$spinnerTexts[session.id] || ''} tabStatuses={$tabStatuses[session.id] || []} on:drop={handleSessionDrop} />
          {/each}
        {/if}
      </div>
    {/if}

    <!-- Sessions header (after favorites) -->
    {#if visibleGroupCount > 0 || $ungroupedSessions.length > 0}
      <div
        class="section-header sessions-label"
        on:dragover={handleUngroupedDragOver}
        on:dragleave={handleUngroupedDragLeave}
        on:drop={handleUngroupedDrop}
      >
        {$t('sidebar.sessions')}
      </div>
    {/if}

    <!-- Groups.
         When a search filter is active, hide groups that have no matches —
         otherwise the one group that DOES have a hit gets buried among
         empty headers and is hard to find. Without a filter we still show
         every group (the user wants to see the structure). -->
    {#each $groups as group, i (group.id)}
      {@const groupSessions = $sessionsByGroup.get(group.id) || []}
      {#if !$sidebarFiltered || groupSessions.length > 0}
        <GroupItem
          {group}
          sessions={groupSessions}
          index={i}
          groupCount={$groups.length}
          on:sessionDrop={handleSessionDrop}
        />
      {/if}
    {/each}

    <!-- Ungrouped -->
    {#if $ungroupedSessions.length > 0}
      <div class="section">
        {#each $ungroupedSessions as session (session.id)}
          <SessionItem {session} index={$sessions.findIndex(s => s.id === session.id)} favoriteSlot={favoriteSlot(session.id)} activity={getActivity(session.id, $activities)} statusLine={getStatusLine(session.id, $statusLines)} spinnerText={$spinnerTexts[session.id] || ''} tabStatuses={$tabStatuses[session.id] || []} on:drop={handleSessionDrop} />
        {/each}
      </div>
    {/if}

    <!-- Still reading the store.
         Without this the empty state appears first and says there are no
         sessions — which on a slow multiplexer is both alarming and wrong. The
         store has always known; nothing was asking it. -->
    {#if $isLoading && $sessions.length === 0 && $groups.length === 0}
      <div class="empty-state">
        <div class="loading-spinner"></div>
        <p>{$t('common.loading')}</p>
      </div>
    <!-- Empty state -->
    {:else if $sessions.length === 0 && $groups.length === 0}
      <div class="empty-state">
        <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5">
          <path d="M3 7v10a2 2 0 002 2h14a2 2 0 002-2V9a2 2 0 00-2-2h-6l-2-2H5a2 2 0 00-2 2z"/>
        </svg>
        <p>{$t('sidebar.noSessions')}</p>
        <button class="create-first-btn" on:click={onNewSession}>
          {$t('sidebar.createFirst')}
        </button>
      </div>
    {:else if $sidebarFiltered && listEmpty}
      <!-- Filter is active but nothing matches anywhere. Without this the
           sidebar looks blankly empty and the user can't tell whether the
           filter wiped everything out or the project is actually empty. -->
      <div class="no-matches">
        {activityFilterOn ? $t('sidebar.filterNoMatches') : $t('sidebar.noMatches')}
        <button class="clear-filter-btn" on:click={clearFilters}>{$t('sidebar.filterClear')}</button>
      </div>
    {/if}
    {/if}
  </div>

  <!-- A tab dragged here becomes a session of its own. Outside the list, so
       it is in reach however far the list is scrolled. -->
  <NewSessionDropZone />

  <!-- Footer Buttons -->
  <div class="footer">
    <div class="footer-buttons">
      <button class="new-btn session" on:click={onNewSession} title={$t('sidebar.newSession')}>
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
          <line x1="12" y1="5" x2="12" y2="19"/>
          <line x1="5" y1="12" x2="19" y2="12"/>
        </svg>
        <span>{$t('sidebar.session')}</span>
      </button>
      <button class="new-btn group icon-only" on:click={onNewGroup} title={$t('sidebar.newGroup')}>
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M22 19a2 2 0 01-2 2H4a2 2 0 01-2-2V5a2 2 0 012-2h5l2 3h9a2 2 0 012 2z"/>
        </svg>
      </button>
      <!-- No templates button here: a fourth control pushed the footer wide
           enough to shift the whole list. Templates stay reachable from the
           new-session dialog, the command palette and a session's own menu. -->
      <button class="collapse-btn" on:click={onCollapse} title={$t('sidebar.collapseSidebar')}>
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <polyline points="15 18 9 12 15 6"/>
        </svg>
      </button>
    </div>
  </div>
</div>

<style>
  .session-tree {
    display: flex;
    flex-direction: column;
    height: 100%;
    background: transparent;
  }

  .status-summary {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 12px;
    padding: 8px 12px;
    border-bottom: 1px solid rgba(255, 255, 255, 0.05);
  }

  .status-item {
    display: flex;
    align-items: center;
    gap: 4px;
    font-size: 13px;
    font-weight: 500;
  }

  .status-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
  }

  .status-item.busy .status-dot {
    background: #FFA500;
    box-shadow: 0 0 6px rgba(255, 165, 0, 0.6);
    animation: pulse 1.5s ease-in-out infinite;
  }

  .status-item.waiting .status-dot {
    background: #00CED1;
    box-shadow: 0 0 6px rgba(0, 206, 209, 0.6);
  }

  .status-item.idle .status-dot {
    background: #888888;
  }

  .status-item.stopped .status-dot {
    background: #FF5F87;
    box-shadow: 0 0 6px rgba(255, 95, 135, 0.4);
  }

  .status-count {
    color: #9ca3af;
  }

  .status-item.busy .status-count {
    color: #FFA500;
  }

  .status-item.waiting .status-count {
    color: #00CED1;
  }

  .status-item.stopped .status-count {
    color: #FF5F87;
  }

  @keyframes pulse {
    0%, 100% { opacity: 1; }
    50% { opacity: 0.5; }
  }

  .status-item.dimmed {
    opacity: 0.3;
  }

  .status-item.dimmed .status-dot {
    box-shadow: none;
    animation: none;
  }

  .search-container {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 12px;
  }


  .search-box {
    position: relative;
    display: flex;
    align-items: center;
    /* The toggle beside it is a fixed square; the box takes the rest. */
    flex: 1;
    min-width: 0;
  }

  .search-icon {
    position: absolute;
    left: 10px;
    color: #6b7280;
    pointer-events: none;
  }

  .search-input {
    width: 100%;
    padding: 8px 12px 8px 34px;
    background: rgba(0, 0, 0, 0.3);
    border: 1px solid rgba(255, 255, 255, 0.08);
    border-radius: 8px;
    font-size: 13px;
    color: #e4e4e7;
    outline: none;
    transition: all 0.2s ease;
  }

  .search-input::placeholder {
    color: #6b7280;
  }

  .search-input:focus {
    border-color: rgba(var(--accent-rgb), 0.5);
    background: rgba(var(--accent-rgb), 0.05);
    box-shadow: 0 0 0 2px rgba(var(--accent-rgb), 0.1);
  }

  .session-list {
    flex: 1;
    overflow-y: auto;
    padding: 0 8px;
    /* Pin this scroll container to its own, explicitly-positioned compositor
       layer. Without it WebKitGTK sometimes composites the scroll layer's
       first tile at the WINDOW origin instead of the sidebar: a small black
       rectangle (containing the top group-header's chevron) stuck in the
       window's top-left corner after a resize or a session-tree re-render.
       Collapsing the sidebar destroyed the layer and the artifact with it —
       that was the diagnostic tell. */
    transform: translateZ(0);
    contain: paint;
  }

  .section {
    margin-bottom: 16px;
  }

  .section-header {
    padding: 8px 12px;
    font-size: 12px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    color: #6b7280;
  }

  .section-header.favorites {
    color: #fbbf24;
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    padding-left: 4px;
    background: none;
    border: 1px solid transparent;
    border-radius: 6px;
    cursor: pointer;
    font-family: inherit;
    text-align: left;
    transition: background 0.15s ease, border-color 0.15s ease;
  }

  .section-header.favorites:hover {
    background: rgba(251, 191, 36, 0.06);
    border-color: rgba(251, 191, 36, 0.15);
  }

  .section-header.favorites:focus-visible {
    outline: 2px solid rgba(251, 191, 36, 0.5);
    outline-offset: -2px;
  }

  /* The group header's chevron, a size down to match this header. */
  .section-header .chevron {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 18px;
    height: 18px;
    color: #a1a1aa;
    transition: transform 0.2s ease;
  }

  .section-header .chevron.expanded {
    transform: rotate(90deg);
  }

  .favorites-label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* Same pill as a group's session count. */
  .favorites-count {
    font-size: 11px;
    font-weight: 500;
    letter-spacing: 0;
    color: #6b7280;
    background: rgba(107, 114, 128, 0.2);
    padding: 1px 7px;
    border-radius: 10px;
  }

  /* Folded, the section is a single header: no gap as deep as a full one. */
  .section.collapsed {
    margin-bottom: 8px;
  }

  .section-header .star {
    font-size: 13px;
    text-shadow: 0 0 6px rgba(251, 191, 36, 0.6);
  }

  .section-header.droppable {
    cursor: pointer;
    border-radius: 6px;
    margin: 0 4px;
    transition: all 0.15s ease;
  }

  .section-header.droppable:hover {
    background: rgba(255, 255, 255, 0.03);
  }

  .section-header.drag-over {
    background: rgba(var(--accent-rgb), 0.2);
    box-shadow: 0 0 0 2px rgba(var(--accent-rgb), 0.3), inset 0 0 15px rgba(var(--accent-rgb), 0.1);
  }

  .section-header.sessions-label {
    margin-top: 0;
    padding-top: 4px;
    margin-bottom: 4px;
  }

  .empty-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 40px 20px;
    color: #6b7280;
    text-align: center;
  }

  /* A ring rather than the SVG the dialogs spin: this sits where the empty
     state's icon would be, at the same size, so the two do not jump. */
  .loading-spinner {
    width: 24px;
    height: 24px;
    margin-bottom: 12px;
    border: 2px solid rgba(255, 255, 255, 0.1);
    border-top-color: rgba(var(--accent-rgb), 0.7);
    border-radius: 50%;
    animation: sidebar-spin 0.9s linear infinite;
  }

  @keyframes sidebar-spin {
    to { transform: rotate(360deg); }
  }

  .empty-state svg {
    margin-bottom: 12px;
    opacity: 0.5;
  }

  .empty-state p {
    margin: 0 0 16px;
    font-size: 14px;
  }

  .no-matches {
    padding: 16px 12px;
    color: #6b7280;
    font-size: 13px;
    text-align: center;
    font-style: italic;
  }

  .create-first-btn {
    padding: 8px 16px;
    background: rgba(var(--accent-rgb), 0.15);
    border: 1px solid rgba(var(--accent-rgb), 0.3);
    border-radius: 8px;
    font-size: 13px;
    font-weight: 500;
    color: var(--accent-light);
    cursor: pointer;
    transition: all 0.2s ease;
  }

  .create-first-btn:hover {
    background: rgba(var(--accent-rgb), 0.25);
    border-color: rgba(var(--accent-rgb), 0.5);
    box-shadow: 0 0 15px rgba(var(--accent-rgb), 0.2);
  }

  .footer {
    padding: 12px;
    border-top: 1px solid rgba(255, 255, 255, 0.05);
  }

  .footer-buttons {
    display: flex;
    gap: 8px;
  }

  .new-btn {
    /* Sized to their labels rather than split evenly: at flex: 1 the longer
       "Munkamenet" ran out of room and ellipsised while "Csoport" sat in
       spare space. min-width lets them still give way before the collapse
       button gets pushed off the sidebar's edge. */
    flex: 1 1 auto;
    min-width: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    padding: 10px 12px;
    border: none;
    border-radius: 8px;
    font-size: 13px;
    font-weight: 600;
    color: white;
    cursor: pointer;
    transition: all 0.2s ease;
  }

  /* The icon must keep its size; only the words give way. */
  .new-btn svg {
    flex-shrink: 0;
  }

  /* Creating a group is the rarer action, so it gives its label back to the
     primary button — which then fits at any sidebar width without ellipsis.
     Its meaning lives in the tooltip. */
  .new-btn.icon-only {
    flex: 0 0 auto;
    padding: 10px 14px;
  }

  .new-btn span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .new-btn.session {
    background: linear-gradient(135deg, var(--accent) 0%, var(--accent-dark) 100%);
    box-shadow: 0 2px 10px rgba(var(--accent-rgb), 0.3);
  }

  .new-btn.session:hover {
    transform: translateY(-1px);
    box-shadow: 0 4px 15px rgba(var(--accent-rgb), 0.4);
  }

  .new-btn.group {
    background: rgba(255, 255, 255, 0.05);
    border: 1px solid rgba(255, 255, 255, 0.1);
    color: #9ca3af;
  }

  .new-btn.group:hover {
    background: rgba(255, 255, 255, 0.1);
    border-color: rgba(255, 255, 255, 0.2);
    color: white;
  }

  .new-btn:active {
    transform: translateY(0);
  }

  .collapse-btn {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 40px;
    flex-shrink: 0;
    background: rgba(255, 255, 255, 0.05);
    border: 1px solid rgba(255, 255, 255, 0.1);
    border-radius: 8px;
    color: #6b7280;
    cursor: pointer;
    transition: all 0.2s ease;
  }

  .collapse-btn:hover {
    background: rgba(var(--accent-rgb), 0.15);
    border-color: rgba(var(--accent-rgb), 0.3);
    color: var(--accent-light);
  }

  /* Compact mode */
  .session-tree.compact .search-container {
    padding: 8px 12px;
  }

  .session-tree.compact .search-input {
    padding: 5px 10px 5px 30px;
    font-size: 13px;
  }

  .session-tree.compact .status-summary {
    padding: 5px 12px;
    gap: 8px;
  }

  .session-tree.compact .status-item {
    font-size: 12px;
  }

  .session-tree.compact .status-dot {
    width: 6px;
    height: 6px;
  }

  .session-tree.compact .section {
    margin-bottom: 8px;
  }

  .session-tree.compact .section-header {
    padding: 4px 10px;
    font-size: 11px;
  }

  .session-tree.compact .footer {
    padding: 8px 12px;
  }

  .session-tree.compact .new-btn {
    padding: 7px 10px;
    font-size: 12px;
  }

  /* Wider than the app default, like the other scrollers that sit against an
     edge: the sidebar's bar is up against the panel divider, where the pointer
     cannot overshoot onto it and has to stop exactly on it. The thumb is inset
     by 3px as everywhere else, so it looks no heavier. */



  .sort-toggle {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 26px;
    height: 26px;
    flex-shrink: 0;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 5px;
    background: var(--bg-secondary);
    color: var(--text-secondary);
    cursor: pointer;
    transition: background 0.12s, color 0.12s, border-color 0.12s;
  }

  .sort-toggle:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }

  .sort-toggle.active {
    background: var(--accent);
    border-color: var(--accent);
    color: #fff;
  }

  /* Room for the dot that says a filter is on, beside the accent fill: the
     fill alone reads the same as the sort toggle next to it. */
  .filter-toggle {
    position: relative;
  }

  .filter-toggle.open:not(.active) {
    background: var(--bg-hover);
    color: var(--text-primary);
  }

  .filter-dot {
    position: absolute;
    top: -3px;
    right: -3px;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--accent-light);
    border: 1px solid var(--bg-secondary);
  }

  /* The filter menu, in the look of the session context menu. */
  .context-menu {
    position: fixed;
    z-index: 1000;
    min-width: 200px;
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
    padding: 7px 12px 7px 8px;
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

  .menu-check {
    width: 14px;
    flex-shrink: 0;
    text-align: center;
    color: var(--accent-light);
  }

  .menu-separator {
    height: 1px;
    margin: 4px 6px;
    background: rgba(255, 255, 255, 0.08);
  }

  .menu-label {
    padding: 4px 12px 2px 30px;
    font-size: 11px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    color: #6b7280;
  }

  .clear-filter-btn {
    display: block;
    margin: 8px auto 0;
    padding: 4px 10px;
    font-size: 12px;
    font-style: normal;
    color: var(--accent-light);
    background: rgba(var(--accent-rgb), 0.1);
    border: 1px solid rgba(var(--accent-rgb), 0.3);
    border-radius: 6px;
    cursor: pointer;
  }

  .clear-filter-btn:hover {
    background: rgba(var(--accent-rgb), 0.2);
  }
</style>