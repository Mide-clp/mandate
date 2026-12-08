<!--
  Cabinet: a slate filing cabinet with three drawers.
  The origin is the point on the floor where it stands. Thus a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks that the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';

</script>

<g transform="translate(-102 -50.0)">
    <Box x={86} y={-16} w={30} d={30} h={64} ramp="sl" shadow={24}>
      {#snippet onLeft()}{#each [6, 26, 46] as v (v)}<rect class="sl1" x="4" y={v} width="22" height="16" rx="2" opacity="0.65" /><rect class="sl3" x="11" y={v + 6} width="8" height="3" rx="1.5" />{/each}{/snippet}
    </Box>
</g>
