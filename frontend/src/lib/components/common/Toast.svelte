<script lang="ts">
  import { createEventDispatcher, onDestroy } from 'svelte';
  import { fade, fly } from 'svelte/transition';
  import { claimToastSlot, releaseToastSlot, toastSlotHeight, toastLaneTop } from './toastSlots';

  export let message = '';
  export let variant: 'error' | 'success' | 'warning' | 'info' = 'error';
  /**
   * How long it stays up, in ms. 0 keeps it until dismissed.
   *
   * Errors get longer than the default: five seconds is enough to notice a
   * confirmation and not enough to read a failure, decide what it means, and
   * copy a path out of it. Every caller so far is an error, and none was
   * passing anything — the parameter existed but no value ever reached it.
   */
  export let duration = 5000;
  export let show = false;
  /** Distinguishes repeated notifications whose visible text is identical. */
  export let revision = 0;
  /** A button beside the message, dispatching `action`. Empty shows none. */
  export let actionLabel = '';
  /** Greys the button out while what it started is still running. */
  export let actionBusy = false;

  const dispatch = createEventDispatcher<{ action: void }>();

  let timeoutId: ReturnType<typeof setTimeout>;

  // Which slot in the lane this toast occupies while it is visible.
  //
  // Claimed when it appears and released when it goes, so two toasts showing
  // together stack instead of overlapping, and a gap left by one that closes
  // is reused by the next.
  let slot = -1;
  /**
   * Where it sits, in px from the top, when whoever shows it keeps its own slots of
   * the lane for a stack of toasts (GitHubWatchToasts); null takes the next free slot.
   */
  export let top: number | null = null;
  $: slotOffset = top ?? toastLaneTop() + Math.max(slot, 0) * toastSlotHeight;

  $: {
    if (show && slot < 0 && top === null) slot = claimToastSlot();
    if ((!show || top !== null) && slot >= 0) {
      releaseToastSlot(slot);
      slot = -1;
    }
  }

  onDestroy(() => {
    if (slot >= 0) releaseToastSlot(slot);
  });

  $: {
    // Both values are deliberate dependencies. A replacement notification
    // must receive its full reading time even when the toast was already open;
    // `revision` covers the common case where the same backend error repeats.
    void message;
    void revision;
    clearTimeout(timeoutId);
    if (show && duration > 0) {
      timeoutId = setTimeout(() => {
        show = false;
      }, duration);
    }
  }

  function close() {
    show = false;
    clearTimeout(timeoutId);
  }

  onDestroy(() => clearTimeout(timeoutId));

  $: variantConfig = {
    error: {
      bg: 'rgba(239, 68, 68, 0.15)',
      border: 'rgba(239, 68, 68, 0.3)',
      icon: '#f87171',
      iconPath: '<circle cx="12" cy="12" r="10"/><line x1="15" y1="9" x2="9" y2="15"/><line x1="9" y1="9" x2="15" y2="15"/>',
    },
    success: {
      bg: 'rgba(34, 197, 94, 0.15)',
      border: 'rgba(34, 197, 94, 0.3)',
      icon: '#4ade80',
      iconPath: '<circle cx="12" cy="12" r="10"/><path d="M9 12l2 2 4-4"/>',
    },
    warning: {
      bg: 'rgba(251, 191, 36, 0.15)',
      border: 'rgba(251, 191, 36, 0.3)',
      icon: '#fbbf24',
      iconPath: '<path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/>',
    },
    info: {
      bg: 'rgba(96, 165, 250, 0.15)',
      border: 'rgba(96, 165, 250, 0.3)',
      icon: '#60a5fa',
      iconPath: '<circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/>',
    },
  }[variant];
</script>

{#if show}
  <div
    class="toast"
    style="top: {slotOffset}px; background: linear-gradient({variantConfig.bg}, {variantConfig.bg}), var(--bg-raised, #1a1a2e); border-color: {variantConfig.border}"
    transition:fly={{ y: -20, duration: 200 }}
    role="alert"
  >
    <div class="toast-icon" style="color: {variantConfig.icon}">
      {#if $$slots.icon}
        <!-- One who knows better what the toast is about draws its own. -->
        <slot name="icon" />
      {:else if variant === 'error'}
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <circle cx="12" cy="12" r="10"/>
          <line x1="15" y1="9" x2="9" y2="15"/>
          <line x1="9" y1="9" x2="15" y2="15"/>
        </svg>
      {:else if variant === 'success'}
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <circle cx="12" cy="12" r="10"/>
          <path d="M9 12l2 2 4-4"/>
        </svg>
      {:else if variant === 'warning'}
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/>
          <line x1="12" y1="9" x2="12" y2="13"/>
          <line x1="12" y1="17" x2="12.01" y2="17"/>
        </svg>
      {:else}
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <circle cx="12" cy="12" r="10"/>
          <line x1="12" y1="16" x2="12" y2="12"/>
          <line x1="12" y1="8" x2="12.01" y2="8"/>
        </svg>
      {/if}
    </div>
    <span class="toast-message">{message}</span>
    {#if actionLabel}
      <button class="toast-action" disabled={actionBusy} on:click={() => dispatch('action')}>{actionLabel}</button>
    {/if}
    <button class="toast-close" on:click={close}>
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <line x1="18" y1="6" x2="6" y2="18"/>
        <line x1="6" y1="6" x2="18" y2="18"/>
      </svg>
    </button>
  </div>
{/if}

<style>
  /* Toasts share one lane down the right-hand side.
     Several Toast instances are mounted at once — session errors, tab errors,
     folder errors, dictation — and each was positioned at the same fixed
     point, so two showing together drew directly on top of each other and
     both became unreadable. Each now takes the next free slot in a shared
     lane, claimed on mount and released on destroy. */
  .toast {
    position: fixed;
    right: 20px;
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 16px;
    background: rgba(239, 68, 68, 0.15);
    border: 1px solid rgba(239, 68, 68, 0.3);
    border-radius: 12px;
    box-shadow: 0 10px 40px rgba(0, 0, 0, 0.3);
    /* Above everything, dialogs included. A toast reports something that just
       went wrong, and the dialog on screen is usually where it went wrong —
       settings, while testing dictation. At 200 it sat under the log dialog
       and the select dropdowns, which use four figures. */
    z-index: 20000;
    box-sizing: border-box;
    max-width: min(400px, calc(100vw - 40px));
  }

  .toast-icon {
    flex-shrink: 0;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .toast-message {
    /* A failure's output keeps its lines. */
    white-space: pre-line;
    flex: 1;
    min-width: 0;
    font-size: 13px;
    color: #e4e4e7;
    line-height: 1.4;
    overflow-wrap: anywhere;
  }

  .toast-action {
    flex-shrink: 0;
    padding: 4px 10px;
    border-radius: 6px;
    background: transparent;
    border: 1px solid rgba(255, 255, 255, 0.25);
    color: #e4e4e7;
    font-size: 12px;
    font-family: inherit;
    cursor: pointer;
    white-space: nowrap;
  }

  .toast-action:hover:not(:disabled) {
    background: rgba(255, 255, 255, 0.1);
  }

  .toast-action:disabled {
    opacity: 0.6;
    cursor: default;
  }

  .toast-close {
    flex-shrink: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 24px;
    background: transparent;
    border: none;
    border-radius: 6px;
    color: #6b7280;
    cursor: pointer;
    transition: all 0.2s ease;
  }

  .toast-close:hover {
    background: rgba(255, 255, 255, 0.1);
    color: #9ca3af;
  }
</style>
