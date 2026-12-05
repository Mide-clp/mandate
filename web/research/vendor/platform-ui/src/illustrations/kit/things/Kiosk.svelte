<!--
  Kiosk: the quick screen, a slate kiosk with three grade lamps (strong, fair, weak). Moving parts: grade1-3.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { P, at } from '../iso';

</script>

<g transform="translate(-145 -21.5)">
    <!-- the quick-screen kiosk and its arm -->
    <Box x={78} y={-66} w={32} d={30} h={62} ramp="sl" shadow={30}>
      {#snippet onLeft()}
        <rect class="ink" x="4" y="6" width="24" height="22" rx="3" />
        {#each [['sg', 0], ['sa', 1], ['sl', 2]] as [c, i] (c)}
          <circle class="sl3" cx={8 + (i as number) * 8} cy="16" r="3.4" />
          <circle data-k="grade{(i as number) + 1}" class="{c}1" cx={8 + (i as number) * 8} cy="16" r="3.4" opacity="0" />
        {/each}
        <rect class="sl1" x="6" y="34" width="20" height="3" rx="1.5" opacity="0.6" />
        <rect class="sl1" x="6" y="40" width="14" height="3" rx="1.5" opacity="0.6" />
      {/snippet}
      {#snippet onRight()}<circle class="sl1" cx="15" cy="12" r="5" opacity="0.5" /><path class="sl3 ln" stroke-width="1.4" d="M8 46 h14 M8 50 h14" />{/snippet}
    </Box>
    <Box x={86} y={-58} z={62} w={14} d={14} h={6} ramp="sl" />
    <path class="sl3 ln" stroke-width="5" d="M{at(93, -51, 68)} L{at(84, -40, 96)}" />
    <circle class="sl2" cx={P(84, -40, 96)[0]} cy={P(84, -40, 96)[1]} r="4" />
</g>
