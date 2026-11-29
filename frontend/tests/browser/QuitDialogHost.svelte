<script>
  // Hosts the quit question as App does: shown with a count, the choice reported.
  import QuitDialog from '../../src/lib/components/Dialogs/QuitDialog.svelte';

  let show = false;
  let running = 0;
  const choices = [];
  window.quitFixture = {
    request: (count) => { running = count; show = true; },
    choices: () => JSON.parse(JSON.stringify(choices)),
  };
</script>

<QuitDialog bind:show {running} on:choose={(e) => choices.push(e.detail)} />
