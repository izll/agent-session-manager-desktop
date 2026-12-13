<script lang="ts">
  // Owner / name and visibility for a repository to publish on GitHub. Shared
  // by the New Session dialog and the branch menu's "Publish to GitHub…", so
  // the two ask the same three things the same way.
  import Select from '../common/Select.svelte';
  import { t } from '../../i18n';

  /** The user first, then their organisations, as gh lists them. */
  export let owners: string[] = [];
  export let owner = '';
  export let name = '';
  export let visibility: 'private' | 'public' = 'private';
  /** Keeps the ids apart when both dialogs are mounted. */
  export let idPrefix = 'publish';
  export let disabled = false;

  $: ownerOptions = owners.map(login => ({ value: login, label: login }));
</script>

<div class="publish-fields" class:disabled>
  <div class="publish-target">
    <div class="publish-owner">
      <span class="publish-label">{$t('newSession.publishOwner')}</span>
      <Select value={owner} options={ownerOptions} small on:change={e => { owner = e.detail; }} />
    </div>
    <span class="publish-slash">/</span>
    <div class="publish-name">
      <label class="publish-label" for="{idPrefix}-repo-name">{$t('newSession.publishName')}</label>
      <input
        id="{idPrefix}-repo-name"
        type="text"
        class="publish-input"
        bind:value={name}
        on:input
        spellcheck="false"
        autocomplete="off"
        {disabled}
      />
    </div>
  </div>
  <div class="publish-visibility" role="radiogroup">
    <label>
      <input type="radio" bind:group={visibility} value="private" {disabled} />
      {$t('newSession.visibilityPrivate')}
    </label>
    <label>
      <input type="radio" bind:group={visibility} value="public" {disabled} />
      {$t('newSession.visibilityPublic')}
    </label>
  </div>
</div>

<style>
  .publish-fields {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .publish-fields.disabled {
    opacity: 0.5;
    pointer-events: none;
  }

  .publish-target {
    display: flex;
    align-items: flex-end;
    gap: 8px;
  }

  .publish-owner {
    flex: 0 1 40%;
    min-width: 0;
  }

  .publish-name {
    flex: 1;
    min-width: 0;
  }

  .publish-slash {
    padding-bottom: 8px;
    color: #6b7280;
  }

  .publish-label {
    display: block;
    margin-bottom: 4px;
    font-size: 11px;
    color: #8b8b93;
  }

  .publish-input {
    width: 100%;
    padding: 7px 10px;
    background: rgba(0, 0, 0, 0.2);
    border: 1px solid rgba(255, 255, 255, 0.08);
    border-radius: 8px;
    font-size: 13px;
    font-family: var(--font-mono, ui-monospace, monospace);
    color: white;
  }

  .publish-input:focus {
    outline: none;
    border-color: rgba(var(--accent-rgb), 0.5);
  }

  .publish-visibility {
    display: flex;
    gap: 18px;
    font-size: 13px;
    color: #9ca3af;
  }

  .publish-visibility label {
    display: flex;
    align-items: center;
    gap: 6px;
    cursor: pointer;
  }
</style>
