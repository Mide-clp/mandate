<!--
  LaptopDesk: a small desk with a laptop and an unrolled blueprint. Moving part: tap (the cursor).
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { LEFT, TOP } from '../iso';

</script>

<g transform="translate(167 6.5)">
    <!-- the project researcher at the laptop, the blueprint unrolled -->
    <Box x={-112} y={60} w={44} d={34} h={24} ramp="sa" shadow={20} />
    <g transform={TOP(-110, 64, 24)}>
      <rect class="sl1" x="2" y="4" width="18" height="24" rx="1" />
      <path class="sl3 ln" stroke-width="0.9" d="M5 8 h12 M5 12 h8 M5 16 h12 M11 8 V24" opacity="0.8" />
      <rect class="sl2" x="1" y="2" width="20" height="3" rx="1.5" />
    </g>
    <Box x={-86} y={68} z={24} w={14} d={18} h={1.6} ramp="sl" rim={false} />
    <g transform={LEFT(-86, 68, 40)}>
      <rect class="ink" x="0" y="0" width="18" height="15" rx="1.6" />
      <rect class="sl2" x="1.6" y="1.6" width="14.8" height="11" rx="0.8" />
      <path class="sl1 ln" stroke-width="1.2" d="M4 5 h7 M4 8 h4" />
      <rect data-k="tap" class="sg1" x="9" y="7" width="1.6" height="2" />
    </g>
</g>
