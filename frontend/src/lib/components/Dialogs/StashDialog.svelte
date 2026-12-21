<script lang="ts">
  /**
   * The stash of the tab's repository: put the local changes aside (untracked
   * files too), and apply, pop or drop what is there.
   *
   * The Go side (git_stash.go) refuses to save, apply or pop while an agent
   * works in the repository or a merge is in progress; this shows why.
   */
  import { createEventDispatcher, tick } from 'svelte';
  import * as App from '../../../../wailsjs/go/main/App';
  import type { main } from '../../../../wailsjs/go/models';
  import { t, locale } from '../../i18n';
  import { claimKeyForDialog } from '../../utils/dialogKeys';
  import { autoFocusField, dialogEnterBelongsToControl } from '../../utils/dialogActions';
  import { portal } from '../../utils/portal';
  import { relativeTime } from '../../utils/githubView';
  import { describeGitOpError } from '../../utils/gitOpError';
  import { revalidateGitBranch, type GitRepositoryTarget } from '../../stores/gitBranch';
  import ConfirmDialog from './ConfirmDialog.svelte';
  import DialogCloseButton from '../common/DialogCloseButton.svelte';

  export let show = false;
  /** The tab the badge described when the dialog was opened. */
  export let target: GitRepositoryTarget | null = null;

  const dispatch = createEventDispatcher<{ close: void }>();

  let stashes: main.GitStash[] = [];
  let message = '';
  let loading = false;
  /** One operation at a time; the backend would refuse a second anyway. */
  let working = false;
  let error = '';
  let notice = '';

  let pendingDrop: main.GitStash | null = null;
  let showDropConfirm = false;

  // An answer for an earlier opening, or another tab, is dropped.
  let generation = 0;
  let loadedKey = '';
  $: targetKey = target ? `${target.projectId}\x1f${target.sessionId}\x1f${target.windowIdx}\x1f${target.root}` : '';

  $: if (show && targetKey && targetKey !== loadedKey) {
    loadedKey = targetKey;
    message = '';
    error = '';
    notice = '';
    stashes = [];
    void refresh();
  } else if (!show && loadedKey) {
    loadedKey = '';
    generation++;
  }

  async function refresh() {
    const current = target;
    if (!current) return;
    const mine = ++generation;
    loading = true;
    try {
      const list = await App.ListGitStashes(current.sessionId, current.windowIdx, current.root);
      if (mine !== generation) return;
      stashes = list ?? [];
    } catch (e) {
      if (mine !== generation) return;
      error = describeGitOpError(e);
    } finally {
      if (mine === generation) loading = false;
    }
  }

  async function run(action: (current: GitRepositoryTarget) => Promise<string>) {
    const current = target;
    if (working || !current) return;
    const mine = generation;
    working = true;
    error = '';
    notice = '';
    try {
      const done = await action(current);
      if (mine !== generation) return;
      notice = done;
    } catch (e) {
      if (mine !== generation) return;
      error = describeGitOpError(e);
    } finally {
      working = false;
    }
    // The badge's branch and counts may have moved with the work tree.
    void revalidateGitBranch();
    if (mine === generation) await refresh();
  }

  function save() {
    void run(async (c) => {
      await App.GitStashSave(c.sessionId, c.windowIdx, c.root, c.projectId, message.trim());
      message = '';
      return $t('gitOps.stashSaved');
    });
  }

  function apply(stash: main.GitStash) {
    void run(async (c) => {
      await App.GitStashApply(c.sessionId, c.windowIdx, c.root, c.projectId, stash.ref, stash.hash);
      return $t('gitOps.stashApplied');
    });
  }

  function pop(stash: main.GitStash) {
    void run(async (c) => {
      await App.GitStashPop(c.sessionId, c.windowIdx, c.root, c.projectId, stash.ref, stash.hash);
      return $t('gitOps.stashPopped');
    });
  }

  function askDrop(stash: main.GitStash) {
    pendingDrop = stash;
    showDropConfirm = true;
  }

  function confirmDrop() {
    const stash = pendingDrop;
    pendingDrop = null;
    void refocus();
    if (!stash) return;
    void run(async (c) => {
      await App.GitStashDrop(c.sessionId, c.windowIdx, c.root, c.projectId, stash.ref, stash.hash);
      return $t('gitOps.stashDropped');
    });
  }

  let overlayEl: HTMLDivElement | null = null;

  /** Back into this dialog once the confirmation closes, so Escape still
   *  reaches it. */
  async function refocus() {
    await tick();
    if (!show || !overlayEl) return;
    const field = overlayEl.querySelector<HTMLInputElement>('.message-input');
    (field && !field.disabled ? field : overlayEl).focus();
  }

  function ago(iso: string, language: string): string {
    return iso ? relativeTime(iso, new Date(), language || 'en') : '';
  }

  function when(iso: string): string {
    if (!iso) return '';
    const date = new Date(iso);
    return Number.isNaN(date.getTime()) ? iso : date.toLocaleString();
  }

  function close() {
    show = false;
    dispatch('close');
  }

  function handleKeydown(e: KeyboardEvent) {
    e.stopPropagation();
    if (e.key === 'Escape') {
      claimKeyForDialog();
      close();
    } else if (e.key === 'Enter' && !dialogEnterBelongsToControl(e)) {
      if ((e.target as HTMLElement | null)?.classList?.contains('message-input')) {
        claimKeyForDialog();
        e.preventDefault();
        save();
      }
    }
  }
</script>

{#if show}
  <div
    class="dialog-overlay" use:portal use:autoFocusField
    bind:this={overlayEl}
    on:keydown={handleKeydown}
    role="dialog"
    aria-modal="true"
    aria-labelledby="stash-title"
    tabindex="-1"
  >
    <div class="dialog-content">
      <div class="dialog-header">
        <h2 id="stash-title">{$t('gitOps.stashTitle')}</h2>
        <DialogCloseButton on:click={close} />
      </div>

      <div class="dialog-body">
        <p class="intro">{$t('gitOps.stashIntro')}</p>

        <div class="create-row">
          <input
            class="text-input message-input"
            type="text"
            bind:value={message}
            maxlength="200"
            spellcheck="false"
            placeholder={$t('gitOps.stashMessagePlaceholder')}
            aria-label={$t('gitOps.stashMessagePlaceholder')}
            disabled={working}
          />
          <button class="btn-primary" on:click={save} disabled={working}>
            {working ? $t('gitOps.working') : $t('gitOps.stashSave')}
          </button>
        </div>

        {#if error}
          <p class="message error" role="alert">{error}</p>
        {:else if notice}
          <p class="message notice" role="status">{notice}</p>
        {/if}

        <div class="list" aria-busy={loading}>
          {#if loading && stashes.length === 0}
            <p class="empty">{$t('common.loading')}</p>
          {:else if stashes.length === 0}
            <p class="empty">{$t('gitOps.stashEmpty')}</p>
          {:else}
            {#each stashes as stash (stash.ref)}
              <div class="row">
                <div class="info">
                  <div class="name" title={stash.message}>{stash.message}</div>
                  <div class="meta">
                    <span class="ref">{stash.ref}</span>
                    {#if stash.branch}
                      <span class="sep">·</span><span>{$t('gitOps.stashOn', { branch: stash.branch })}</span>
                    {/if}
                    {#if stash.created}
                      <span class="sep">·</span><span title={when(stash.created)}>{ago(stash.created, $locale)}</span>
                    {/if}
                  </div>
                </div>
                <div class="actions">
                  <button class="row-btn" on:click={() => apply(stash)} disabled={working}
                    title={$t('gitOps.stashApplyHint')}>{$t('gitOps.stashApply')}</button>
                  <button class="row-btn" on:click={() => pop(stash)} disabled={working}
                    title={$t('gitOps.stashPopHint')}>{$t('gitOps.stashPop')}</button>
                  <button class="row-btn danger" on:click={() => askDrop(stash)} disabled={working}
                  >{$t('gitOps.stashDrop')}</button>
                </div>
              </div>
            {/each}
          {/if}
        </div>
      </div>

      <div class="dialog-actions">
        <button class="btn-cancel" on:click={close}>{$t('common.close')}</button>
      </div>
    </div>
  </div>
{/if}

<ConfirmDialog
  bind:show={showDropConfirm}
  title={$t('gitOps.stashDropTitle')}
  message={pendingDrop ? $t('gitOps.stashDropMessage', { message: pendingDrop.message }) : ''}
  confirmText={$t('gitOps.stashDrop')}
  cancelText={$t('common.cancel')}
  variant="danger"
  on:confirm={confirmDrop}
  on:cancel={() => { pendingDrop = null; void refocus(); }}
/>

<style>
  .dialog-content {
    width: min(620px, 94vw);
    max-width: min(620px, 94vw);
  }

  .dialog-body { gap: 12px; }

  .intro {
    margin: 0;
    font-size: 13px;
    line-height: 1.5;
    color: #9ca3af;
  }

  .create-row {
    display: flex;
    gap: 8px;
    align-items: stretch;
  }

  .create-row .text-input {
    flex: 1;
    min-width: 0;
    padding: 9px 12px;
  }

  .create-row .btn-primary {
    white-space: nowrap;
  }

  .message {
    margin: 0;
    padding: 8px 12px;
    border-radius: 8px;
    font-size: 13px;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }

  .message.error {
    background: rgba(239, 68, 68, 0.12);
    color: #fca5a5;
  }

  .message.notice {
    background: rgba(34, 197, 94, 0.1);
    color: #86efac;
  }

  .list {
    display: flex;
    flex-direction: column;
    gap: 6px;
    max-height: 50vh;
    overflow-y: auto;
  }

  .empty {
    margin: 12px 0;
    text-align: center;
    font-size: 13px;
    color: #6b7280;
  }

  .row {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 12px;
    border-radius: 10px;
    background: rgba(0, 0, 0, 0.2);
    border: 1px solid rgba(255, 255, 255, 0.05);
  }

  .info {
    flex: 1;
    min-width: 0;
  }

  .name {
    font-size: 14px;
    font-weight: 500;
    color: #e4e4e7;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .meta {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    margin-top: 2px;
    font-size: 12px;
    color: #8b8b95;
  }

  .ref {
    font-family: 'JetBrains Mono', 'Fira Code', monospace;
  }

  .sep {
    opacity: 0.6;
  }

  .actions {
    display: flex;
    gap: 6px;
    flex-shrink: 0;
  }

  .row-btn {
    padding: 5px 10px;
    border-radius: 6px;
    border: 1px solid rgba(var(--accent-rgb), 0.25);
    background: rgba(var(--accent-rgb), 0.08);
    color: #d4d4d8;
    font-size: 12px;
    cursor: pointer;
  }

  .row-btn:hover:not(:disabled) {
    background: rgba(var(--accent-rgb), 0.18);
    color: white;
  }

  .row-btn.danger {
    border-color: rgba(239, 68, 68, 0.25);
    background: rgba(239, 68, 68, 0.06);
  }

  .row-btn.danger:hover:not(:disabled) {
    background: rgba(239, 68, 68, 0.16);
    color: #fecaca;
  }

  .row-btn:disabled {
    opacity: 0.4;
    cursor: not-allowed;
  }

  .dialog-actions {
    display: flex;
    justify-content: flex-end;
    align-items: center;
    gap: 10px;
  }
</style>
