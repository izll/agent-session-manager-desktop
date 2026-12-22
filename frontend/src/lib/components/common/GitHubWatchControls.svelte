<script lang="ts">
  // What is told of one repository as it comes: new issues and new pull requests (off,
  // every one, or the user's — assigned to them or mentioning them), and review
  // requests; and whether the user's own issues and pull requests are told too. The
  // same controls at a tab's GitHub buttons and in Settings.
  import { t } from '../../i18n';
  import { settings } from '../../stores/settings';
  import { setGitHubWatchField } from '../../stores/githubWatch';
  import { normalWatch } from '../../utils/githubWatch';

  export let repo = '';

  // What is shown; a click sends only what it changes (setGitHubWatchField).
  $: watch = normalWatch($settings.githubWatch?.[repo.toLowerCase()]);

  $: rows = [
    { field: 'issues' as const, label: $t('githubWatch.issues') },
    { field: 'prs' as const, label: $t('githubWatch.prs') },
  ];
  $: modes = [
    { value: '' as const, label: $t('githubWatch.off'), title: '' },
    { value: 'all' as const, label: $t('githubWatch.all'), title: '' },
    { value: 'mine' as const, label: $t('githubWatch.mine'), title: $t('githubWatch.mineDesc') },
  ];
</script>

<div class="watch-controls" data-github-watch-controls={repo}>
  {#each rows as row (row.field)}
    <div class="watch-row">
      <span class="watch-label">{row.label}</span>
      <div class="watch-modes" role="radiogroup" aria-label={row.label}>
        {#each modes as m (m.value)}
          <button type="button" class="watch-mode" class:active={(watch[row.field] ?? '') === m.value}
            role="radio" aria-checked={(watch[row.field] ?? '') === m.value} title={m.title || undefined}
            data-watch={row.field} data-mode={m.value || 'off'}
            on:click={() => void setGitHubWatchField(repo, row.field, m.value)}>{m.label}</button>
        {/each}
      </div>
    </div>
  {/each}
  <div class="watch-row">
    <span class="watch-label">{$t('githubWatch.reviews')}</span>
    <div class="watch-modes" role="radiogroup" aria-label={$t('githubWatch.reviews')}>
      <button type="button" class="watch-mode" class:active={!watch.reviews} role="radio" aria-checked={!watch.reviews}
        data-watch="reviews" data-mode="off" on:click={() => void setGitHubWatchField(repo, 'reviews', '')}>{$t('githubWatch.off')}</button>
      <button type="button" class="watch-mode" class:active={!!watch.reviews} role="radio" aria-checked={!!watch.reviews}
        data-watch="reviews" data-mode="on" on:click={() => void setGitHubWatchField(repo, 'reviews', 'on')}>{$t('githubWatch.on')}</button>
    </div>
  </div>
  <!-- Only issues and pull requests have an author that could be the user's own. -->
  <label class="watch-own" class:disabled={!watch.issues && !watch.prs} title={$t('githubWatch.ownDesc')}>
    <input type="checkbox" data-watch="own" checked={!!watch.own} disabled={!watch.issues && !watch.prs}
      on:change={(e) => void setGitHubWatchField(repo, 'own', e.currentTarget.checked ? 'on' : '')} />
    <span class="watch-own-text">
      <span class="watch-label">{$t('githubWatch.own')}</span>
      <span class="watch-own-desc">{$t('githubWatch.ownDesc')}</span>
    </span>
  </label>
</div>

<style>
  .watch-controls { display: flex; flex-direction: column; gap: 6px; }
  .watch-row { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  .watch-label { font-size: 12px; color: #a1a1aa; white-space: nowrap; }
  .watch-modes { display: inline-flex; border: 1px solid rgba(var(--accent-rgb), 0.25); border-radius: 6px; overflow: hidden; }
  .watch-mode {
    background: transparent; border: none; color: #8b8b95;
    font-size: 12px; padding: 3px 9px; cursor: pointer;
  }
  .watch-mode + .watch-mode { border-left: 1px solid rgba(var(--accent-rgb), 0.25); }
  .watch-mode:hover { color: #e4e4e7; background: rgba(var(--accent-rgb), 0.08); }
  .watch-mode.active { color: #fff; background: rgba(var(--accent-rgb), 0.3); }
  .watch-own { display: flex; align-items: flex-start; gap: 8px; cursor: pointer; margin-top: 2px; }
  .watch-own input { margin: 2px 0 0; accent-color: rgb(var(--accent-rgb)); cursor: inherit; }
  .watch-own.disabled { opacity: 0.5; cursor: default; }
  .watch-own-text { display: flex; flex-direction: column; gap: 1px; }
  .watch-own-desc { font-size: 11px; color: #71717a; }
</style>
