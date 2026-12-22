<script lang="ts">
  // New issues, pull requests and review requests of the watched repositories, as the
  // backend's watcher finds them (github_watch.go): one toast each, with Open — in the
  // GitHub reader of a tab of that repository, or on github.com when none is open.
  //
  // A toast stays until it is opened or closed: one that went by itself was missed.
  // At most three are on screen, the newest; the rest wait behind one line, "+N more",
  // with "Close all". Every one is in the header's list too (GitHubNotificationsBell).
  import { onDestroy, onMount } from 'svelte';
  import { EventsOn } from '../../../../wailsjs/runtime/runtime';
  import { t } from '../../i18n';
  import { markGitHubNoticeRead, openGitHubItem } from '../../stores/githubWatch';
  import { toastText, visibleToasts, MOST_TOASTS, type GitHubNewItem } from '../../utils/githubWatch';
  import { claimToastSlot, releaseToastSlot, toastSlotHeight, toastLaneTop } from './toastSlots';
  import Toast from './Toast.svelte';
  import GitHubKindIcon from './GitHubKindIcon.svelte';

  interface Entry { id: number; item: GitHubNewItem; show: boolean }
  let entries: Entry[] = [];
  let nextId = 1;
  let mounted = false;

  function told(item: GitHubNewItem) {
    if (!mounted || !item || !item.repo || !item.number) return;
    entries = [...entries.filter((e) => e.show), { id: nextId++, item, show: true }];
  }

  // A toast closed by its own ×: its show turns false through the binding.
  $: if (entries.some((e) => !e.show)) entries = entries.filter((e) => e.show);

  // The newest few are shown; the older wait behind "+N more".
  $: hidden = visibleToasts(entries).hidden;

  function dismiss(id: number) {
    entries = entries.filter((e) => e.id !== id);
  }

  function closeAll() {
    entries = [];
  }

  function open(entry: Entry) {
    dismiss(entry.id);
    openGitHubItem(entry.item);
    void markGitHubNoticeRead(entry.item.id);
  }

  // The stack keeps its own slots of the lane the toasts share (toastSlots.ts), one
  // per toast shown and one for the line, and places each in them in order. Left to
  // claim their own, a new toast took whichever slot was free, under the line or in
  // the gap of the one that made way for it.
  let lane: number[] = [];
  $: lane = fitLane(lane, entries.length - hidden + (hidden > 0 ? 1 : 0));

  function fitLane(had: number[], wanted: number): number[] {
    const slots = [...had];
    while (slots.length > wanted) releaseToastSlot(slots.pop()!);
    while (slots.length < wanted) slots.push(claimToastSlot());
    return slots.sort((x, y) => x - y);
  }

  const laneTop = (slot: number | undefined) => toastLaneTop() + (slot ?? 0) * toastSlotHeight;

  // Only this listener goes with it: EventsOff would take every one of the event.
  let stopListening: (() => void) | null = null;

  onMount(() => {
    mounted = true;
    stopListening = EventsOn('github:new-item', told);
  });

  onDestroy(() => {
    mounted = false;
    stopListening?.();
    stopListening = null;
    lane = fitLane(lane, 0);
  });
</script>

{#each entries as entry, i (entry.id)}
  {#if i >= hidden}
    <Toast
      variant="info"
      message={toastText(entry.item, $t)}
      duration={0}
      top={laneTop(lane[i - hidden])}
      actionLabel={$t('githubWatch.open')}
      bind:show={entry.show}
      on:action={() => open(entry)}
    >
      <GitHubKindIcon slot="icon" kind={entry.item.kind} />
    </Toast>
  {/if}
{/each}

{#if hidden > 0}
  <div class="toasts-more" style="top: {laneTop(lane[entries.length - hidden])}px" data-github-toasts-more data-most={MOST_TOASTS}>
    <span>{$t('githubWatch.toastsMore', { count: hidden })}</span>
    <button type="button" on:click={closeAll} data-github-toasts-close-all>{$t('githubWatch.closeAll')}</button>
  </div>
{/if}

<style>
  /* In the toasts' lane, as narrow as its words: a line under them, not a toast. */
  .toasts-more {
    position: fixed;
    right: 20px;
    z-index: 20000;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 8px 6px 14px;
    border-radius: 10px;
    background: rgba(var(--bg-base-rgb, 15, 23, 42), 0.95);
    border: 1px solid rgba(96, 165, 250, 0.3);
    box-shadow: 0 10px 40px rgba(0, 0, 0, 0.3);
    color: #e4e4e7;
    font-size: 12px;
  }

  .toasts-more button {
    padding: 3px 10px;
    border-radius: 6px;
    background: transparent;
    border: 1px solid rgba(255, 255, 255, 0.25);
    color: #e4e4e7;
    font-size: 12px;
    font-family: inherit;
    cursor: pointer;
    white-space: nowrap;
  }

  .toasts-more button:hover {
    background: rgba(255, 255, 255, 0.1);
  }
</style>
