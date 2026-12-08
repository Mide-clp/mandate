<!--
  PrintTable: the paper portfolio. A table with a small printer that prints a practice trade as a paper certificate, a folder and paper coins. Moving part: cert.
  The origin is the point on the floor where it stands. Thus a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks that the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import Coin from '../Coin.svelte';
  import { P, TOP } from '../iso';

</script>

<g transform="translate(0 -56.0)">
    <Box x={28} y={30} w={56} d={52} h={26} ramp="sa" shadow={22} />
    <g transform={TOP(60, 58, 26)}>
      <rect class="pl3" width="22" height="18" rx="2" />
      <rect class="ppr" x="2" y="2" width="18" height="14" rx="1" transform="rotate(-5 11 9)" />
      <path class="sl2 ln" stroke-width="1" d="M5 6 h10 M5 9 h7" transform="rotate(-5 11 9)" />
      <circle class="rd2" cx="15" cy="12" r="2.4" />
    </g>
    {#each [[72, 36], [78, 46]] as [cx, cy], i (i)}
      {@const c = P(cx, cy, 27)}<g transform="translate({c[0]} {c[1]})"><Coin r={6} view="lie" tone="paper" /></g>
    {/each}
    <Box x={32} y={34} z={26} w={22} d={20} h={12} ramp="ppr">
      {#snippet onRight()}<rect class="ink" x="3" y="4" width="14" height="3" rx="1.5" /><circle class="sg2" cx="17" cy="9" r="1.4" />{/snippet}
    </Box>
    <g data-k="cert" style="transform-box: view-box; transform-origin: 0px 0px">
      <g transform={TOP(54, 38, 26.4)}>
        <rect class="ppr" width="20" height="14" rx="1" />
        <path class="sl2 ln" stroke-width="0.9" d="M3 4 h10 M3 7 h7" />
        <path class="sg2 ln" stroke-width="1" d="M3 11 l3 -2 l3 1 l4 -3" />
        <circle class="rd2" cx="16" cy="10" r="2.2" />
      </g>
    </g>
</g>
