<script lang="ts">
  /**
   * The header's list of what the GitHub watcher told (github_notifications.go): a
   * bell with the number not yet read, opening the newest notices. A click opens one
   * as its toast's Open does, and marks it read.
   *
   * There while a repository is watched or something is unread: with neither it
   * would only take room.
   */
  import { onDestroy, onMount } from 'svelte';
  import { EventsOn } from '../../../../wailsjs/runtime/runtime';
  import { t, locale } from '../../i18n';
  import { settings } from '../../stores/settings';
  import {
    githubNotices, reloadGitHubNotices, markGitHubNoticeRead, markAllGitHubNoticesRead, openGitHubItem,
  } from '../../stores/githubWatch';
  import { bellShown, unreadCount, noticeText, type GitHubNotice } from '../../utils/githubWatch';
  import { relativeTime } from '../../utils/githubView';
  import GitHubKindIcon from './GitHubKindIcon.svelte';

  let open = false;
  let now = new Date();

  $: unread = unreadCount($githubNotices);
  $: shown = bellShown($settings.githubWatch, $githubNotices);
  $: if (!shown) open = false;
  $: label = unread > 0 ? `${$t('githubNotices.title')} — ${$t('githubNotices.unread', { count: unread })}` : $t('githubNotices.title');

  function toggle() {
    open = !open;
    if (open) {
      now = new Date();
      void reloadGitHubNotices();
    }
  }

  function choose(notice: GitHubNotice) {
    open = false;
    openGitHubItem(notice);
    void markGitHubNoticeRead(notice.id);
  }

  function when(notice: GitHubNotice): string {
    return relativeTime(notice.at, now, $locale || 'en');
  }

  // Another window of the app may have told or marked: what it wrote is read when
  // this one is looked at again.
  function onFocus() {
    void reloadGitHubNotices();
  }

  function onKey(event: KeyboardEvent) {
    if (open && event.key === 'Escape') {
      event.stopPropagation();
      open = false;
    }
  }

  // Only this listener goes with it: EventsOff would take every one of the event.
  let stopListening: (() => void) | null = null;

  onMount(() => {
    stopListening = EventsOn('github:notices-changed', () => void reloadGitHubNotices());
    void reloadGitHubNotices();
  });

  onDestroy(() => {
    stopListening?.();
    stopListening = null;
  });
</script>

<svelte:window on:click={() => { open = false; }} on:focus={onFocus} on:keydown={onKey} />

{#if shown}
  <div class="notices-wrap">
    <button
      class="notices-button"
      class:open
      on:click|stopPropagation={toggle}
      title={label}
      aria-label={label}
      aria-expanded={open}
      data-github-notices-bell
    >
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M18 8a6 6 0 0 0-12 0c0 7-3 9-3 9h18s-3-2-3-9"/>
        <path d="M13.73 21a2 2 0 0 1-3.46 0"/>
      </svg>
      {#if unread > 0}
        <span class="unread-badge" data-github-notices-unread>{unread > 99 ? '99+' : unread}</span>
      {/if}
    </button>
    {#if open}
      <!-- svelte-ignore a11y-click-events-have-key-events a11y-no-static-element-interactions -->
      <div class="notices-panel" on:click|stopPropagation data-github-notices-panel>
        <div class="notices-head">
          <span class="notices-title">{$t('githubNotices.title')}</span>
          <button class="mark-all" disabled={unread === 0} on:click={() => void markAllGitHubNoticesRead()} data-github-notices-mark-all>
            {$t('githubNotices.markAllRead')}
          </button>
        </div>
        {#if $githubNotices.length === 0}
          <p class="notices-empty">{$t('githubNotices.empty')}</p>
        {:else}
          {#each $githubNotices as notice (notice.id)}
            <button class="notice-row" class:unread={!notice.read} on:click={() => choose(notice)} data-github-notice={notice.id}>
              <span class="notice-dot" aria-hidden="true"></span>
              <GitHubKindIcon kind={notice.kind} size={15} />
              <span class="notice-text">{noticeText(notice, $t)}</span>
              <span class="notice-when">{when(notice)}</span>
            </button>
          {/each}
        {/if}
      </div>
    {/if}
  </div>
{/if}

<style>
  .notices-wrap {
    position: relative;
    display: flex;
  }

  /* The header's .btn .btn-ghost .btn-icon, which are App's own styles. */
  .notices-button {
    position: relative;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 32px;
    height: 32px;
    margin: 2px 0;
    padding: 0;
    border-radius: 8px;
    background: rgba(255, 255, 255, 0.05);
    border: 1px solid rgba(255, 255, 255, 0.1);
    color: #a1a1aa;
    cursor: pointer;
    transition: all 0.2s ease;
  }

  .notices-button:hover,
  .notices-button.open {
    background: rgba(255, 255, 255, 0.1);
    border-color: rgba(255, 255, 255, 0.2);
    color: white;
  }

  /* Blue, as the toasts are: something came, nothing is wrong. */
  .unread-badge {
    position: absolute;
    top: 1px;
    right: 1px;
    min-width: 13px;
    height: 13px;
    padding: 0 3px;
    box-sizing: border-box;
    border-radius: 999px;
    background: rgba(59, 130, 246, 0.95);
    color: #fff;
    font-size: 9px;
    font-weight: 600;
    line-height: 13px;
    text-align: center;
    box-shadow: 0 0 0 1.5px var(--bg-primary, #0f172a);
    pointer-events: none;
  }

  .notices-panel {
    position: absolute;
    top: calc(100% + 8px);
    right: 0;
    z-index: 100;
    width: min(460px, calc(100vw - 40px));
    max-height: 60vh;
    overflow-y: auto;
    padding: 6px;
    border-radius: 10px;
    border: 1px solid rgba(96, 165, 250, 0.25);
    background: rgba(var(--bg-base-rgb), 0.98);
    box-shadow: 0 12px 34px rgba(0, 0, 0, 0.5);
  }

  .notices-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 4px 6px 8px;
  }

  .notices-title {
    color: #e4e4e7;
    font-size: 13px;
    font-weight: 650;
  }

  .mark-all {
    padding: 3px 10px;
    border-radius: 6px;
    background: transparent;
    border: 1px solid rgba(255, 255, 255, 0.2);
    color: #d4d4d8;
    font-size: 12px;
    font-family: inherit;
    cursor: pointer;
  }

  .mark-all:hover:not(:disabled) {
    background: rgba(255, 255, 255, 0.1);
  }

  .mark-all:disabled {
    opacity: 0.5;
    cursor: default;
  }

  .notices-empty {
    margin: 0;
    padding: 10px 6px;
    color: #8b8b95;
    font-size: 12px;
  }

  .notice-row {
    display: flex;
    align-items: baseline;
    gap: 8px;
    width: 100%;
    padding: 7px 6px;
    border: 0;
    border-radius: 7px;
    background: none;
    color: #a1a1aa;
    font-size: 12px;
    font-family: inherit;
    text-align: start;
    cursor: pointer;
  }

  .notice-row:hover {
    background: rgba(96, 165, 250, 0.08);
  }

  .notice-row.unread {
    color: #e4e4e7;
  }

  .notice-dot {
    flex-shrink: 0;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: transparent;
    transform: translateY(-1px);
  }

  .notice-row.unread .notice-dot {
    background: #60a5fa;
  }

  .notice-text {
    flex: 1;
    min-width: 0;
    line-height: 1.4;
    overflow-wrap: anywhere;
  }

  .notice-when {
    flex-shrink: 0;
    color: #71717a;
    font-size: 11px;
    white-space: nowrap;
  }
</style>
