<script lang="ts">
  // A session's or a tab's open pull requests and issues, in the session list.
  import { t } from '../../i18n';
  import type { ShownCounts } from '../../utils/githubView';

  export let counts: ShownCounts;
  /** Open issues stand out when there are any, unless Settings say not to. */
  export let highlightIssues = true;
</script>

<span class="github-badges">
  <span class="github-badge" data-github-badge="prs" title={$t('github.pullRequests')}>
    <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <circle cx="18" cy="18" r="3"/><circle cx="6" cy="6" r="3"/><path d="M13 6h3a2 2 0 0 1 2 2v7"/><line x1="6" y1="9" x2="6" y2="21"/>
    </svg><span class="n">{counts.pullRequests}</span>
  </span>
  <span class="github-badge" data-github-badge="issues" title={$t('github.issues')}
    class:hot={highlightIssues && counts.issues > 0} data-highlight={highlightIssues && counts.issues > 0}>
    <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" aria-hidden="true">
      <circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="1.5" fill="currentColor"/>
    </svg><span class="n">{counts.issues}</span>
  </span>
  {#if counts.reviewRequests > 0}
    <!-- Pull requests waiting for your review: something to do. -->
    <span class="github-badge reviews" data-github-badge="reviews" title={$t('github.reviewRequestsTitle', { count: counts.reviewRequests })}>
      <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg><span class="n">{counts.reviewRequests}</span>
    </span>
  {/if}
</span>

<style>
  .github-badges { display: inline-flex; gap: 4px; flex-shrink: 0; }
  .github-badge {
    display: inline-flex; align-items: center; gap: 2px; padding: 0 4px; border-radius: 999px;
    font-size: 10px; line-height: 14px; color: #d4d4d8; background: rgba(var(--accent-rgb), 0.18);
  }
  .github-badge.hot { color: #fde68a; background: rgba(245, 158, 11, 0.28); }
  .github-badge.reviews { color: #bfdbfe; background: rgba(59, 130, 246, 0.3); }
</style>
