<!--
  ServerRack: the internals. A tall slate rack of units, each with its status lamp.
  Most lamps are green, one is amber and one is red for a failure. A spanner leans on it for the fix.
  It is drawn at its own origin (the floor below the rack).
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { at } from '../iso';
</script>

<Box x={-16} y={-14} w={32} d={28} h={86} ramp="sl" shadow={30}>
  {#snippet onLeft()}
    {#each [0, 1, 2, 3, 4] as i (i)}
      <rect class="sl3" x="3" y={6 + i * 16} width="26" height="12" rx="2" />
      <rect class="sl2" x="5" y={9 + i * 16} width="12" height="2" rx="1" opacity="0.8" />
      <rect class="sl2" x="5" y={13 + i * 16} width="8" height="2" rx="1" opacity="0.8" />
      <circle class={['sg1', 'sg1', 'sa1', 'sg1', 'rd2'][i]} cx="24" cy={12 + i * 16} r="2.2" />
    {/each}
  {/snippet}
  {#snippet onRight()}{#each [0, 1, 2, 3, 4] as i (i)}<rect class="sl2" x="3" y={6 + i * 16} width="22" height="12" rx="2" opacity="0.5" />{/each}{/snippet}
</Box>
<g transform="translate({at(24, 18, 0)}) rotate(-24)">
  <rect class="sl2" x="-2.6" y="-46" width="5.2" height="40" rx="2" />
  <path class="sl2" d="M-7 -52 a7 7 0 1 1 14 0 l-3 4 h-8z" />
  <path class="gnd" d="M-2.6 -58 h5.2 v6 h-5.2z" />
  <path class="sl1 ln" stroke-width="1.2" d="M-1 -42 V-10" opacity="0.8" />
</g>
