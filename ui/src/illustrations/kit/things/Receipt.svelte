<!--
  Receipt: the activity log, a small paper printer with a long receipt of logged lines running out of it and curling
  across the floor. Drawn at its own origin (the floor under the printer). Moving part (data-k): feed.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { TOP } from '../iso';
</script>

<g transform={TOP(4, -2, 0.4)}>
  <path class="shd" opacity="0.12" d="M2 2 h20 v62 q0 10 10 10 h22 v18 h-24 q-28 0 -28 -26z" />
  <path class="ppr" d="M0 0 h20 v60 q0 10 10 10 h22 v18 h-24 q-28 0 -28 -26z" />
  {#each [8, 16, 24, 32, 40, 48] as v (v)}<path class="sl2 ln" stroke-width="1.6" d="M4 {v} h{v % 16 ? 9 : 13}" />{/each}
  <path class="sl2 ln" stroke-width="1.6" d="M26 76 h12 M26 82 h20" />
  <circle class="rd2" cx="16" cy="32" r="1.8" />
</g>
<Box x={-16} y={-18} w={30} d={36} h={22} ramp="ppr" shadow={18}>
  {#snippet onRight()}<rect class="ink" x="6" y="7" width="22" height="3" rx="1.5" /><circle class="sg2" cx="28" cy="16" r="1.8" />{/snippet}
  {#snippet onLeft()}<rect class="flr" x="4" y="6" width="22" height="9" rx="2" />{/snippet}
</Box>
<g data-k="feed"><g transform={TOP(4, -10, 22.2)}><rect class="ppr" x="0" y="0" width="20" height="10" rx="1" /><path class="sl2 ln" stroke-width="1.4" d="M4 4 h12" /></g></g>
