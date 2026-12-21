<script lang="ts">
  import { claimKeyForDialog } from '../../utils/dialogKeys';
  import { autoFocusDialog, dialogEnterBelongsToControl } from '../../utils/dialogActions';
  import { createEventDispatcher } from 'svelte';
  import { t } from '../../i18n';
  import type { StartableTab } from '../../utils/startTabs';

  export let show = false;
  export let sessionName = '';
  export let hasFollowedWindows = false;
  /** The tabs that could start: every tab of a stopped session, the stopped ones of a running one. */
  export let tabs: StartableTab[] = [];
  /** 'running': the session runs and several of its tabs are stopped. */
  export let mode: 'stopped' | 'running' = 'stopped';

  const dispatch = createEventDispatcher<{
    startSession: void;
    startTab: void;
    startTabs: number[];
    cancel: void;
  }>();

  // The question first; "Choose…" turns the dialog into a checklist.
  let view: 'question' | 'choose' = 'question';
  let cameBack = false;
  let picked = new Set<number>();
  let wasShown = false;

  $: canChoose = tabs.length > 1;
  $: chosen = tabs.filter(tab => picked.has(tab.index)).map(tab => tab.index);

  function handleStartSession() {
    show = false;
    dispatch('startSession');
  }

  function handleStartTab() {
    show = false;
    dispatch('startTab');
  }

  function handleChoose() {
    view = 'choose';
  }

  function handleBack() {
    cameBack = true;
    view = 'question';
  }

  function toggle(index: number) {
    if (picked.has(index)) picked.delete(index);
    else picked.add(index);
    picked = picked;
  }

  function handleStartChosen() {
    if (chosen.length === 0) return;
    show = false;
    dispatch('startTabs', chosen);
  }

  function handleCancel() {
    show = false;
    dispatch('cancel');
  }

  // After switching views the button that had focus is gone; put focus on the
  // new view's first control so the keyboard still reaches the dialog.
  function focusFirst(node: HTMLElement, enabled: boolean) {
    if (enabled) node.querySelector<HTMLElement>('input, button')?.focus();
  }

  function handleKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      claimKeyForDialog();
      e.stopPropagation();
      handleCancel();
    } else if (e.key === 'Enter' && !dialogEnterBelongsToControl(e)) {
      if (view === 'choose') handleStartChosen();
      else if (mode === 'running') handleStartTab();
      else handleStartSession();
    }
  }

  // Every opening starts at the question with every tab ticked.
  $: if (show !== wasShown) {
    wasShown = show;
    if (show) {
      view = 'question';
      cameBack = false;
      picked = new Set(tabs.map(tab => tab.index));
    }
  }
</script>

{#if show}
  <div
    class="dialog-overlay" use:autoFocusDialog
    on:keydown={handleKeydown}
    role="dialog"
    aria-modal="true"
  >
    <div class="dialog-content">
      <div class="dialog-icon">
        <svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="#22c55e" stroke-width="2">
          <polygon points="5 3 19 12 5 21 5 3"/>
        </svg>
      </div>

      <h2 class="dialog-title">{mode === 'running' ? $t('start.tabsTitle') : $t('start.title')}</h2>
      {#if view === 'choose'}
        <p class="dialog-message">{$t('start.chooseMessage')}</p>

        <div class="tab-list" use:focusFirst={true}>
          {#each tabs as tab (tab.index)}
            <label class="tab-row">
              <input type="checkbox" checked={picked.has(tab.index)} on:change={() => toggle(tab.index)} />
              <span class="tab-name">{tab.name}</span>
              {#if tab.current}<span class="tab-this">{$t('start.thisTab')}</span>{/if}
              <span class="tab-agent">{tab.agent}</span>
            </label>
          {/each}
        </div>

        <div class="dialog-actions">
          <button class="btn-option session" disabled={chosen.length === 0} on:click={handleStartChosen}>
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polygon points="5 3 19 12 5 21 5 3"/>
            </svg>
            <span>{$t('start.startCount', { count: chosen.length })}</span>
          </button>
          <div class="secondary-actions">
            <button class="btn-cancel" on:click={handleBack}>{$t('start.back')}</button>
            <button class="btn-cancel" on:click={handleCancel}>{$t('start.cancel')}</button>
          </div>
        </div>
      {:else}
        <p class="dialog-message">
          {mode === 'running'
            ? $t('start.runningMessage', { name: sessionName, count: tabs.length })
            : $t('start.message', { name: sessionName })}
        </p>

        <div class="dialog-actions" use:focusFirst={cameBack}>
          {#if mode === 'stopped'}
            <button class="btn-option session" on:click={handleStartSession}>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <rect x="3" y="3" width="18" height="18" rx="2"/>
                <line x1="9" y1="3" x2="9" y2="21"/>
                <line x1="15" y1="3" x2="15" y2="21"/>
              </svg>
              <span>{hasFollowedWindows ? $t('start.entireSessionTabs') : $t('start.entireSession')}</span>
            </button>
          {/if}
          {#if hasFollowedWindows || mode === 'running'}
            <button class="btn-option tab" on:click={handleStartTab}>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <rect x="3" y="3" width="18" height="18" rx="2"/>
                <polygon points="10 8 16 12 10 16 10 8"/>
              </svg>
              <span>{$t('start.currentTab')}</span>
            </button>
          {/if}
          {#if canChoose}
            <button class="btn-option choose" on:click={handleChoose}>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <polyline points="9 11 12 14 22 4"/>
                <path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11"/>
              </svg>
              <span>{$t('start.choose')}</span>
            </button>
          {/if}
          <button class="btn-cancel" on:click={handleCancel}>
            {$t('start.cancel')}
          </button>
        </div>
      {/if}
    </div>
  </div>
{/if}

<style>
  .dialog-content {
    padding: 32px;
    text-align: center;
    max-width: 420px;
  }

  .dialog-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 56px;
    height: 56px;
    border-radius: 50%;
    background: rgba(34, 197, 94, 0.15);
    margin-bottom: 20px;
  }

  .dialog-title {
    font-size: 16px;
    font-weight: 600;
    color: #e4e4e7;
    margin: 0 0 12px;
  }

  .dialog-message {
    font-size: 14px;
    color: #9ca3af;
    margin: 0 0 28px;
    line-height: 1.6;
  }

  .dialog-actions {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .btn-option {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 10px;
    padding: 12px 20px;
    border: 2px solid transparent;
    border-radius: 10px;
    font-size: 14px;
    font-weight: 600;
    color: white;
    cursor: pointer;
    transition: all 0.2s ease;
  }

  .btn-option.tab {
    background: linear-gradient(135deg, #3b82f6 0%, #2563eb 100%);
    box-shadow: 0 4px 15px rgba(59, 130, 246, 0.3);
  }

  .btn-option.tab:hover {
    transform: translateY(-1px);
    box-shadow: 0 6px 20px rgba(59, 130, 246, 0.4);
  }

  .btn-option.session {
    background: linear-gradient(135deg, #22c55e 0%, #16a34a 100%);
    box-shadow: 0 4px 15px rgba(34, 197, 94, 0.3);
  }

  .btn-option.session:hover {
    transform: translateY(-1px);
    box-shadow: 0 6px 20px rgba(34, 197, 94, 0.4);
  }

  .btn-option.choose {
    background: linear-gradient(135deg, #8b5cf6 0%, #7c3aed 100%);
    box-shadow: 0 4px 15px rgba(139, 92, 246, 0.3);
  }

  .btn-option.choose:hover {
    transform: translateY(-1px);
    box-shadow: 0 6px 20px rgba(139, 92, 246, 0.4);
  }

  .btn-option:disabled,
  .btn-option:disabled:hover {
    opacity: 0.45;
    cursor: not-allowed;
    transform: none;
    box-shadow: none;
  }

  .tab-list {
    display: flex;
    flex-direction: column;
    gap: 4px;
    max-height: 40vh;
    overflow-y: auto;
    margin: -12px 0 20px;
    text-align: left;
  }

  .tab-row {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 10px;
    border-radius: 8px;
    font-size: 13px;
    color: #e4e4e7;
    cursor: pointer;
  }

  .tab-row:hover {
    background: rgba(255, 255, 255, 0.05);
  }

  .tab-row input {
    accent-color: #22c55e;
    flex-shrink: 0;
  }

  .tab-name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .tab-this {
    color: #9ca3af;
    flex-shrink: 0;
  }

  .tab-agent {
    margin-left: auto;
    padding-left: 12px;
    font-size: 12px;
    color: #6b7280;
    flex-shrink: 0;
  }

  .secondary-actions {
    display: flex;
    gap: 10px;
  }

  .secondary-actions .btn-cancel {
    flex: 1;
  }

  .btn-cancel {
    padding: 10px 18px;
    background: transparent;
    border: 1px solid rgba(255, 255, 255, 0.1);
    border-radius: 8px;
    font-size: 13px;
    font-weight: 500;
    color: #9ca3af;
    cursor: pointer;
    transition: all 0.15s ease;
  }

  .btn-cancel:hover {
    background: rgba(255, 255, 255, 0.05);
    color: white;
  }
</style>
