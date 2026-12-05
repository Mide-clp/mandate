<!--
  Cabinet: a slate filing cabinet of three drawers.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';

</script>

<g transform="translate(-102 -50.0)">
    <!-- the paper portfolio: a filing cabinet, a table with a printer, a folder and paper coins -->
    <Box x={86} y={-16} w={30} d={30} h={64} ramp="sl" shadow={24}>
      {#snippet onLeft()}{#each [6, 26, 46] as v (v)}<rect class="sl1" x="4" y={v} width="22" height="16" rx="2" opacity="0.65" /><rect class="sl3" x="11" y={v + 6} width="8" height="3" rx="1.5" />{/each}{/snippet}
    </Box>
</g>
