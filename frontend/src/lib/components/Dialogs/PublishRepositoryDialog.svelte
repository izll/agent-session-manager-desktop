<script lang="ts">
  // "Publish to GitHub…" from the branch menu: a tab's repository that has no
  // remote yet goes to GitHub — the retry after a publish that failed when the
  // session was made, and the way for repositories made before.
  import { claimKeyForDialog } from '../../utils/dialogKeys';
  import { autoFocusDialog } from '../../utils/dialogActions';
  import { createEventDispatcher } from 'svelte';
  import * as App from '../../../../wailsjs/go/main/App';
  import type { main } from '../../../../wailsjs/go/models';
  import { activeProjectId } from '../../stores/projects';
  import type { GitRepositoryTarget } from '../../stores/gitBranch';
  import { reportError, reportNotice } from '../../stores/appErrors';
  import { describeBackendError } from '../../utils/backendError';
  import { describeSetup, safeRepoName, validGitHubName } from '../../utils/newRepository';
  import { t } from '../../i18n';
  import DialogCloseButton from '../common/DialogCloseButton.svelte';
  import GitHubPublishFields from './GitHubPublishFields.svelte';

  export let show = false;
  /** The tab and root the badge showed when the item was chosen. */
  export let target: GitRepositoryTarget | null = null;
  /** The repository's folder name, the default for its name on GitHub. */
  export let folderName = '';

  const dispatch = createEventDispatcher();

  let targets: main.GitHubPublishTargets | null = null;
  let loadingTargets = false;
  let owner = '';
  let name = '';
  let visibility: 'private' | 'public' = 'private';
  let publishing = false;
  let error = '';
  let lastShow = false;
  let generation = 0;

  // Reset on the hidden → shown edge only; the tracking variable is assigned
  // inside the same block so the comparison runs before it changes.
  $: {
    if (show && !lastShow) void open();
    lastShow = show;
  }

  // Published from project A's tab, never into project B's.
  $: if (show && target && $activeProjectId !== target.projectId) close();

  $: canPublish = !!targets?.available && validGitHubName(owner) && validGitHubName(name.trim()) && !publishing;

  async function open() {
    const current = ++generation;
    error = '';
    publishing = false;
    visibility = 'private';
    name = safeRepoName(folderName);
    owner = '';
    targets = null;
    loadingTargets = true;
    try {
      const answer = await App.GitHubPublishTargets();
      if (current !== generation) return;
      targets = answer;
      owner = answer.owners?.[0] ?? '';
    } catch (e) {
      if (current !== generation) return;
      targets = { available: false, reason: String(e), owners: [] };
    } finally {
      if (current === generation) loadingTargets = false;
    }
  }

  function close() {
    generation++;
    publishing = false;
    show = false;
    dispatch('close');
  }

  async function publish() {
    if (!canPublish || !target) return;
    const current = generation;
    publishing = true;
    error = '';
    try {
      const result = await App.PublishSessionRepository(target.sessionId, target.windowIdx, target.root,
        owner, name.trim(), visibility, target.projectId);
      if (current !== generation) return;
      // Told after the dialog has gone, like the New Session dialog does: the
      // repository is made either way, and a push that failed is the badge's.
      const summary = describeSetup(result, $t);
      if (summary.message) (summary.ok ? reportNotice : reportError)(summary.message);
      dispatch('published');
      close();
    } catch (e) {
      if (current !== generation) return;
      error = describeBackendError(e);
    } finally {
      if (current === generation) publishing = false;
    }
  }

  function handleKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      claimKeyForDialog();
      e.stopPropagation();
      if (!publishing) close();
    }
  }
</script>

{#if show}
  <div
    class="dialog-overlay" use:autoFocusDialog
    on:keydown={handleKeydown}
    role="dialog"
    aria-modal="true"
    tabindex="-1"
  >
    <div class="dialog-content">
      <div class="dialog-header">
        <h2>{$t('publishRepo.title')}</h2>
        <DialogCloseButton on:click={close} disabled={publishing} />
      </div>

      <div class="dialog-body">
        <p class="publish-hint">{$t('publishRepo.hint')}</p>
        {#if loadingTargets}
          <p class="publish-hint">{$t('newSession.publishChecking')}</p>
        {:else if targets && !targets.available}
          <div class="error-message">{describeBackendError(targets.reason)}</div>
        {:else if targets}
          <GitHubPublishFields
            idPrefix="publish-dialog"
            owners={targets.owners || []}
            bind:owner
            bind:name
            bind:visibility
            disabled={publishing}
          />
        {/if}

        {#if error}
          <div class="error-message">{error}</div>
        {/if}
      </div>

      <div class="dialog-footer">
        <button class="btn-cancel" on:click={close} disabled={publishing}>{$t('common.cancel')}</button>
        <button class="btn-primary" on:click={publish} disabled={!canPublish}>
          {publishing ? $t('publishRepo.publishing') : $t('publishRepo.publish')}
        </button>
      </div>
    </div>
  </div>
{/if}

<style>
  .dialog-content {
    max-width: 460px;
  }

  .publish-hint {
    margin: 0 0 14px;
    font-size: 12px;
    color: #8b8b93;
    line-height: 1.5;
  }

  .error-message {
    margin-top: 12px;
  }
</style>
