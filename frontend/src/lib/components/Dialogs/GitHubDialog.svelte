<script lang="ts">
  // The pull requests or the issues of the tab's repository, in a window: what the
  // two buttons on the right of the view bar open, when they are put there.
  import { createEventDispatcher } from 'svelte';
  import { t } from '../../i18n';
  import { portal } from '../../utils/portal';
  import { claimKeyForDialog } from '../../utils/dialogKeys';
  import { autoFocusDialog } from '../../utils/dialogActions';
  import { selectedSessionId, selectedWindowIdx } from '../../stores/sessions';
  import DialogCloseButton from '../common/DialogCloseButton.svelte';
  import GitHubReader from '../MainPanel/GitHubReader.svelte';
  import type { GitHubOpenRequest } from '../../utils/githubWatch';

  export let show = false;
  export let kind: 'prs' | 'issues' = 'prs';
  export let sessionId = '';
  export let windowIdx = 0;
  /** An item to open in it: a toast's Open; "opened" says it was. */
  export let openRequest: GitHubOpenRequest | null = null;

  const dispatch = createEventDispatcher();
  let repo = '';
  $: if (!show) repo = '';

  const MAXIMISED_KEY = 'asmgr.github.maximised';
  let maximised = (() => {
    try { return localStorage.getItem(MAXIMISED_KEY) === '1'; } catch { return false; }
  })();
  function toggleMaximised() {
    maximised = !maximised;
    try { localStorage.setItem(MAXIMISED_KEY, maximised ? '1' : '0'); } catch { /* not kept */ }
  }

  // Bound to the tab it was opened for.
  $: if (show && ($selectedSessionId !== sessionId || $selectedWindowIdx !== windowIdx)) close();

  function close() {
    show = false;
    dispatch('close');
  }

  function handleKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && document.querySelector('body > .select-dropdown')) return;
    if (e.key === 'Escape') {
      e.stopPropagation();
      claimKeyForDialog();
      close();
    }
  }

  $: title = kind === 'prs' ? $t('github.pullRequests') : $t('github.issues');
</script>

{#if show}
  <div class="dialog-overlay" use:portal use:autoFocusDialog on:keydown={handleKeydown} role="dialog" aria-modal="true"
    aria-labelledby="github-title" tabindex="-1" data-github-dialog>
    <div class="dialog-content github-dialog" class:maximised>
      <div class="dialog-header">
        <h2 id="github-title">{repo ? `${title} — ${repo}` : title}</h2>
        <div class="dialog-header-actions">
          <button class="dialog-header-btn" title={maximised ? $t('history.restore') : $t('history.maximise')}
            aria-label={maximised ? $t('history.restore') : $t('history.maximise')} on:click={toggleMaximised}>
            {#if maximised}
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><polyline points="4 14 10 14 10 20"/><polyline points="20 10 14 10 14 4"/></svg>
            {:else}
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><polyline points="15 3 21 3 21 9"/><polyline points="9 21 3 21 3 15"/></svg>
            {/if}
          </button>
          <DialogCloseButton on:click={close} />
        </div>
      </div>
      <div class="github-dialog-body">
        <GitHubReader {kind} {sessionId} {windowIdx} active={show} {openRequest} on:opened on:repo={(e) => { repo = e.detail; }} />
      </div>
    </div>
  </div>
{/if}

<style>
  .github-dialog {
    width: min(1280px, 96vw);
    max-width: min(1280px, 96vw);
    height: min(880px, 92vh);
    display: flex;
    flex-direction: column;
  }
  .github-dialog.maximised { width: 100vw; max-width: 100vw; height: 100vh; max-height: 100vh; border-radius: 0; }
  .github-dialog-body { flex: 1; min-height: 0; }
</style>
