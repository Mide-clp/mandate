<!--
  SkySign: the sun by day, the moon at night, on a post. Moving parts: sun, moon.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { at } from '../iso';

</script>

<g transform="translate(138 43.0)">
    <!-- the sky sign: the sun by day, the moon at night -->
    <Box x={-114} y={24} w={4} d={4} h={92} ramp="sl" rim={false} shadow={30} />
    <g transform="translate({at(-112, 26, 104)})">
      <circle class="sl3" r="15" />
      <g data-k="sun"><circle class="sa2" r="12.4" /><circle class="sa1" cx="-3" cy="-3" r="6" /></g>
      <g data-k="moon" opacity="0"><circle class="sl2" r="12.4" /><circle class="sl3" cx="5" cy="-3" r="10" /><circle class="sl1" cx="-4" cy="2" r="2" opacity="0.6" /></g>
    </g>
</g>
