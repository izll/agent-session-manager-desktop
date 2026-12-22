<script lang="ts">
  /**
   * What a GitHub notification is about, at a glance: an opened issue, a pull
   * request, a review asked of the user. Drawn like the app's other icons (the pull
   * request one is the PR button's), coloured as GitHub colours open items.
   */
  export let kind: string = 'issue';
  export let size = 20;
</script>

<svg
  width={size}
  height={size}
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width="2"
  stroke-linecap="round"
  stroke-linejoin="round"
  aria-hidden="true"
  class="github-kind-icon kind-{kind}"
>
  {#if kind === 'pr'}
    <circle cx="18" cy="18" r="3" /><circle cx="6" cy="6" r="3" />
    <path d="M13 6h3a2 2 0 0 1 2 2v7" /><line x1="6" y1="9" x2="6" y2="21" />
  {:else if kind === 'review'}
    <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z" /><circle cx="12" cy="12" r="3" />
  {:else if kind === 'issue'}
    <circle cx="12" cy="12" r="9" /><circle cx="12" cy="12" r="1.6" fill="currentColor" />
  {/if}
</svg>

<style>
  .github-kind-icon { flex-shrink: 0; }
  .kind-issue, .kind-pr { color: #3fb950; }
  .kind-review { color: #fbbf24; }
</style>
