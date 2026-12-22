<script lang="ts">
  // The bell beside a tab's GitHub buttons: what is told of the repository the tab
  // shows as it comes — new issues, new pull requests, review requests. The setting is
  // the repository's, so every tab of it shows the same.
  import { onDestroy, tick } from 'svelte';
  import { t } from '../../i18n';
  import { settings } from '../../stores/settings';
  import { githubWatchUnavailable } from '../../stores/githubWatch';
  import { isWatched, watchLabel } from '../../utils/githubWatch';
  import { portal } from '../../utils/portal';
  import { claimMenu, releaseMenu } from '../../utils/openMenu';
  import GitHubWatchControls from './GitHubWatchControls.svelte';

  export let repo = '';

  let open = false;
  let button: HTMLButtonElement;
  let menu: HTMLDivElement | null = null;
  let top = 0;
  let right = 0;
  let unavailable = '';
  let statusGeneration = 0;

  $: watch = $settings.githubWatch?.[repo.toLowerCase()];
  $: watched = isWatched(watch);
  $: label = `${$t('githubWatch.button')} — ${repo}: ${watchLabel(watch, $t)}`;
  // Another repository shown: the menu was about the one before.
  $: if (open && repo !== openedFor) close();

  let openedFor = '';

  async function toggle() {
    if (open) {
      close();
      return;
    }
    if (!repo) return;
    const rect = button.getBoundingClientRect();
    top = rect.bottom + 4;
    right = Math.max(8, window.innerWidth - rect.right);
    openedFor = repo;
    open = true;
    claimMenu(close);
    const generation = ++statusGeneration;
    unavailable = '';
    const reason = await githubWatchUnavailable();
    if (generation === statusGeneration && open) unavailable = reason;
    await tick();
  }

  function close() {
    if (!open) return;
    open = false;
    statusGeneration++;
    releaseMenu(close);
  }

  function onWindowMouseDown(e: MouseEvent) {
    if (!open) return;
    const target = e.target as Node | null;
    if (target && (menu?.contains(target) || button?.contains(target))) return;
    close();
  }

  function onWindowKeydown(e: KeyboardEvent) {
    if (open && e.key === 'Escape') {
      e.stopPropagation();
      close();
    }
  }

  onDestroy(() => {
    statusGeneration++;
    releaseMenu(close);
  });
</script>

<svelte:window on:mousedown={onWindowMouseDown} on:keydown|capture={onWindowKeydown} />

<button
  bind:this={button}
  type="button"
  class="watch-btn"
  class:watched
  class:active={open}
  data-github-watch-button
  disabled={!repo}
  on:click={toggle}
  title={label}
  aria-label={label}
  aria-haspopup="true"
  aria-expanded={open}
>
  <svg width="15" height="15" viewBox="0 0 24 24" fill={watched ? 'currentColor' : 'none'} stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path d="M18 8a6 6 0 0 0-12 0c0 7-3 9-3 9h18s-3-2-3-9"/><path d="M13.73 21a2 2 0 0 1-3.46 0"/>
  </svg>
</button>

{#if open}
  <div bind:this={menu} class="watch-menu" use:portal style="top: {top}px; right: {right}px" role="dialog"
    aria-label={$t('githubWatch.menuTitle', { repo })} data-github-watch-menu>
    <div class="watch-menu-title">{$t('githubWatch.menuTitle', { repo })}</div>
    <GitHubWatchControls {repo} />
    <p class="watch-menu-hint">{$t('githubWatch.hint')}</p>
    {#if unavailable}
      <p class="watch-menu-warning" data-github-watch-unavailable>{$t('githubWatch.unavailable', { reason: unavailable })}</p>
    {/if}
  </div>
{/if}

<style>
  .watch-btn {
    display: flex; align-items: center; padding: 5px 7px;
    background: rgba(var(--accent-rgb), 0.08); border: 1px solid rgba(var(--accent-rgb), 0.2);
    border-radius: 6px; color: #8b8b95; cursor: pointer;
  }
  .watch-btn:hover:not(:disabled),
  .watch-btn.active { color: var(--accent-lighter); background: rgba(var(--accent-rgb), 0.16); border-color: rgba(var(--accent-rgb), 0.38); }
  .watch-btn.watched { color: var(--accent-lighter); }
  .watch-btn:disabled { opacity: .35; cursor: not-allowed; }
  .watch-menu {
    position: fixed; z-index: 1000; min-width: 280px; max-width: 360px; padding: 10px 12px;
    background: var(--bg-raised, #1f1f23); border: 1px solid rgba(var(--accent-rgb), 0.3); border-radius: 8px;
    box-shadow: 0 8px 24px rgba(0, 0, 0, 0.45); display: flex; flex-direction: column; gap: 8px;
  }
  .watch-menu-title { font-size: 12px; font-weight: 600; color: #e4e4e7; word-break: break-all; }
  .watch-menu-hint { margin: 0; font-size: 11px; color: #8b8b95; }
  .watch-menu-warning { margin: 0; font-size: 11px; color: #fbbf24; }
</style>
