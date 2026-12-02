<script lang="ts">
  // What a branch has not pushed, and what waits for it on the remote, in the commit
  // history's branch list.
  import { t } from '../../i18n';
  import type { main } from '../../../../wailsjs/go/models';

  export let entry: main.GitBranchEntry | undefined;
</script>

{#if entry}
  {#if entry.ahead > 0}
    <span class="mark ahead" data-unpushed
      title={entry.tracking ? $t('history.unpushed', { count: entry.ahead }) : $t('history.unpushedNoRemote', { count: entry.ahead })}
    >↑{entry.ahead}</span>
  {/if}
  {#if entry.behind > 0}
    <span class="mark behind" data-behind title={$t('history.behind', { count: entry.behind })}>↓{entry.behind}</span>
  {/if}
  {#if entry.gone}
    <span class="mark gone" data-gone title={$t('history.remoteGone')}>⨯</span>
  {/if}
{/if}

<style>
  .mark {
    flex-shrink: 0; padding: 0 5px; border-radius: 999px; font-size: 10.5px; line-height: 15px;
    font-variant-numeric: tabular-nums;
  }
  .ahead { color: #fde68a; background: rgba(245, 158, 11, 0.25); }
  .behind { color: #bfdbfe; background: rgba(59, 130, 246, 0.25); }
  .gone { color: #a1a1aa; background: rgba(161, 161, 170, 0.18); }
</style>
