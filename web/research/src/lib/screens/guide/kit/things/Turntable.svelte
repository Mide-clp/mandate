<!--
  Turntable: the slate drum the coin is studied on, with a soft glow.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Prism from '../Prism.svelte';
  import { P, ngon } from '../iso';
  const uid = $props.id();
</script>

<defs>
  <radialGradient id="{uid}-glow"><stop offset="0" class="sa1" stop-opacity="0.95" /><stop offset="1" class="sa1" stop-opacity="0" /></radialGradient>
</defs>
<g transform="translate(0 -0.0)">
    <!-- the coin's turntable, with a soft glow -->
    <Prism shape={ngon(0, 0, 30, 40)} z={0} h={12} ramp="sl" top="sl1" band={5} bandClass="sl2" />
    <g class="glow"><circle cx={P(0, 0, 40)[0]} cy={P(0, 0, 40)[1]} r="48" fill="url(#{uid}-glow)" /></g>
</g>
