<!--
  Monitor: what the harness is doing now, a screen on a stand showing a live line, with a small status lamp; three
  pipes (the AI services) run into its back. Drawn at its own origin (the floor under the stand).
  Moving part (data-k): beat (the dot running along the line).
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { P, pts, LEFT } from '../iso';
</script>

{#each [['sg', -14], ['sl', -4], ['sa', 6]] as [c, dz], i (i)}
  <path class="{c}3 ln" stroke-width="7" d="M{P(-6, -22, 30 + (dz as number)).join(' ')} C{P(-30, -22, 30 + (dz as number)).join(' ')} {P(-52, -10, 6).join(' ')} {P(-70, 4, 6).join(' ')}" />
  <path class="{c}2 ln" stroke-width="4" d="M{P(-6, -22, 30 + (dz as number)).join(' ')} C{P(-30, -22, 30 + (dz as number)).join(' ')} {P(-52, -10, 6).join(' ')} {P(-70, 4, 6).join(' ')}" />
{/each}
<Box x={-12} y={-12} w={24} d={20} h={4} ramp="sl" shadow={14} />
<Box x={-3} y={-6} z={4} w={6} d={6} h={18} ramp="sl" rim={false} />
<Box x={-6} y={-30} z={20} w={8} d={52} h={40} ramp="ink" />
<g transform={LEFT(-6, 22, 58)}>
  <rect class="sl3" x="1.6" y="1.6" width="4.8" height="34" rx="1" />
</g>
<g transform="matrix(1 -0.5 0 1 {P(2, 20, 58).join(' ')})">
  <rect class="sl3" x="1" y="1" width="46" height="34" rx="2" />
  <rect class="ink" x="3" y="3" width="42" height="30" rx="1.4" />
  <path class="sg2 ln" stroke-width="1.8" d="M6 20 h9 l3 -9 l4 16 l4 -12 l3 5 h10" />
  <g data-k="beat"><circle class="sg1" cx="39" cy="20" r="2" /></g>
  <circle class="sa2" cx="41" cy="7" r="1.6" />
</g>
<polyline class="kl" stroke-width="1" opacity="0.7" points={pts(P(2, 22, 60), P(2, -30, 60))} />
