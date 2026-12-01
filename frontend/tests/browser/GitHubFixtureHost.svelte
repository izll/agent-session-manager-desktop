<script lang="ts">
  // Lets a test close the window and open it again on another tab, as the header
  // button would.
  import GitHubDialog from '../../src/lib/components/Dialogs/GitHubDialog.svelte';
  import { selectedWindowIdx } from '../../src/lib/stores/sessions';

  let show = true;
  let windowIdx = 0;
  const kind = new URLSearchParams(location.search).has('issues') ? 'issues' : 'prs';
  (window as any).githubHost = {
    reopen(next: number) {
      show = false;
      selectedWindowIdx.set(next);
      windowIdx = next;
      setTimeout(() => { show = true; }, 0);
    },
  };
</script>

<GitHubDialog bind:show {kind} sessionId="s1" {windowIdx} />
