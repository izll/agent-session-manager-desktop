<script lang="ts">
  // Asked on quitting while sessions run on this computer: stop them — as a reboot
  // would, so the next launch offers them back — or leave them running. This is the
  // quit's confirmation; App shows it (see quitFlow.ts) and carries out the choice.
  import { createEventDispatcher } from 'svelte';
  import { claimKeyForDialog } from '../../utils/dialogKeys';
  import { autoFocusDialog } from '../../utils/dialogActions';
  import { t } from '../../i18n';

  export let show = false;
  /** How many sessions run on this computer. */
  export let running = 0;

  const dispatch = createEventDispatcher<{ choose: { stop: boolean; remember: boolean } }>();
  let remember = false;
  $: if (show) remember = false;

  function choose(stop: boolean) {
    show = false;
    dispatch('choose', { stop, remember });
  }

  function cancel() {
    show = false;
  }

  function handleKeydown(e: KeyboardEvent) {
    e.stopPropagation();
    if (e.key === 'Escape') {
      claimKeyForDialog();
      cancel();
    }
  }
</script>

<!-- Escape works wherever the focus is: the window was closing, and nothing in the
     app below it should take the key. -->
<svelte:window on:keydown={(e) => { if (show) handleKeydown(e); }} />

{#if show}
  <div
    class="dialog-overlay" use:autoFocusDialog
    role="dialog"
    aria-modal="true"
    aria-labelledby="quit-title"
    tabindex="-1"
    data-quit-dialog
  >
    <div class="dialog-content">
      <div class="dialog-icon">
        <svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="#f97316" stroke-width="2" aria-hidden="true">
          <path d="M18.36 6.64a9 9 0 1 1-12.73 0"/>
          <line x1="12" y1="2" x2="12" y2="12"/>
        </svg>
      </div>

      <h2 class="dialog-title" id="quit-title">{$t('quit.title')}</h2>
      <p class="dialog-message">{$t('quit.message', { count: String(running) })}</p>

      <div class="dialog-actions">
        <button class="btn-primary" data-quit-stop on:click={() => choose(true)}>
          {$t('quit.stop')}
        </button>
        <button class="btn-secondary" data-quit-keep on:click={() => choose(false)}>
          {$t('quit.keep')}
        </button>
        <button class="btn-cancel" data-quit-cancel on:click={cancel}>
          {$t('common.cancel')}
        </button>
      </div>

      <label class="remember">
        <input type="checkbox" data-quit-remember bind:checked={remember} />
        <span>{$t('quit.remember')}</span>
      </label>
    </div>
  </div>
{/if}

<style>
  .dialog-content {
    padding: 28px 32px 24px;
    text-align: center;
    max-width: 440px;
  }
  .dialog-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 52px;
    height: 52px;
    border-radius: 50%;
    background: rgba(249, 115, 22, 0.12);
    margin-bottom: 14px;
  }
  .dialog-title {
    font-size: 16px;
    font-weight: 600;
    margin: 0 0 8px;
    color: #f4f4f5;
  }
  .dialog-message {
    margin: 0 0 20px;
    color: #a1a1aa;
    font-size: 13px;
    line-height: 1.5;
  }
  .dialog-actions {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .dialog-actions button {
    width: 100%;
    justify-content: center;
  }
  .remember {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    margin-top: 16px;
    color: #a1a1aa;
    font-size: 12px;
    cursor: pointer;
  }
</style>
