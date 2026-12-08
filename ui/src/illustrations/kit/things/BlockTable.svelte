<!--
  BlockTable: the blockchain as a table of linked green blocks.
  The origin is the point on the floor where it stands. Thus a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks that the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { LEFT } from '../iso';

</script>

<g transform="translate(-180 18.0)">
    <Box x={44} y={-122} w={56} d={28} h={22} ramp="sl" shadow={18} />
    {#each [52, 70] as bx (bx)}
      <Box x={bx} y={-114} z={22} w={13} d={13} h={13} ramp="sg" />
    {/each}
    <g transform={LEFT(65, -101, 29)}><rect class="sg3 ln" x="-3" y="-1.6" width="9" height="3.2" rx="1.6" stroke-width="1.6" /></g>
</g>
