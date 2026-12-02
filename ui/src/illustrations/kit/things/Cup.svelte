<!--
  Cup: one deep dive's spend, a glass cup on a post that fills as the work goes on, under its red limit line. Moving part: meter.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { at } from '../iso';
  const uid = $props.id();
</script>

<g transform="translate(72 -79.0)">
    <!-- the deep dive's spend: a cup on a post that fills as the work goes on, capped at its limit -->
    <Box x={40} y={112} w={6} d={6} h={50} ramp="sl" shadow={20} />
    <g transform="translate({at(43, 115, 50)})">
      <path class="sl1" opacity="0.6" d="M-11 0 v-20 a11 5.5 0 0 0 22 0 v20 a11 5.5 0 0 1 -22 0z" />
      <clipPath id="{uid}-cup"><path d="M-11 0 v-20 a11 5.5 0 0 0 22 0 v20 a11 5.5 0 0 1 -22 0z" /></clipPath>
      <g clip-path="url(#{uid}-cup)">
        <g data-k="meter" style="transform-box: view-box; transform-origin: 0px 6px"><rect class="sa2" x="-12" y="-26" width="24" height="32" /><rect class="sa3" x="2" y="-26" width="10" height="32" opacity="0.6" /></g>
      </g>
      <path class="rd2 ln" stroke-width="1.6" stroke-dasharray="3 2" d="M-11 -22 a11 5.5 0 0 0 22 0" />
      <ellipse class="sl1 ln" cx="0" cy="-20" rx="11" ry="5.5" stroke-width="1.6" />
      <path class="lit ln" stroke-width="1.6" opacity="0.8" d="M-8 -4 V-18" />
    </g>
</g>
