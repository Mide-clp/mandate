<!--
  StepsBoard: the steps of one AI session. A standing board lists its steps in order.
  Each step has a tick. The last step is still running. It is drawn at its own origin (the floor below the board).
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { LEFT } from '../iso';
</script>

<Box x={-26} y={-3} w={4} d={4} h={60} ramp="sa" rim={false} shadow={20} />
<Box x={24} y={-3} w={4} d={4} h={60} ramp="sa" rim={false} shadow={20} />
<g transform={LEFT(-32, 0, 82)}>
  <rect class="sa3" x="-2" y="-2" width="68" height="56" rx="3" />
  <rect class="ppr" x="1" y="1" width="62" height="50" rx="2" />
  {#each [0, 1, 2, 3] as i (i)}
    {#if i < 3}<circle class="sg2" cx="10" cy={10 + i * 11} r="3.6" /><path class="ppr ln" stroke-width="1.4" d="M8 {10 + i * 11} l1.4 1.4 l2.6 -2.8" />
    {:else}<circle class="sa2" cx="10" cy={10 + i * 11} r="3.6" /><circle class="ppr" cx="10" cy={10 + i * 11} r="1.4" />{/if}
    <path class="sl2 ln" stroke-width="2" d="M18 {10 + i * 11} h{[34, 26, 38, 22][i]}" />
  {/each}
</g>
