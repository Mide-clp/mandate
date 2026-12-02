<!--
  Bin: where the noise goes, a slate bin of pale coins under a short chute.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import Coin from '../Coin.svelte';
  import { P, pts } from '../iso';

</script>

<g transform="translate(85 -4.5)">
    <!-- the noise chute and the bin -->
    <Box x={-58} y={30} w={40} d={34} h={20} ramp="sl" top="sl3" shadow={14}>
      {#snippet onLeft()}<rect class="sl1" x="6" y="6" width="28" height="3" rx="1.5" opacity="0.7" />{/snippet}
    </Box>
    {#each [[-46, 44], [-34, 50], [-28, 40], [-40, 56]] as [cx, cy], i (i)}
      {@const c = P(cx, cy, 18)}<g transform="translate({c[0]} {c[1]})"><Coin r={6} view="lie" tone="pale" /></g>
    {/each}
    <polygon class="sl2" points={pts(P(-42, 10, 26), P(-28, 10, 26), P(-28, 32, 20), P(-42, 32, 20))} />
    <polygon class="sl3" points={pts(P(-28, 10, 26), P(-28, 32, 20), P(-28, 32, 17), P(-28, 10, 23))} />
</g>
