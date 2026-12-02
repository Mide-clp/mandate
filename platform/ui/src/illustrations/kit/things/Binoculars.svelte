<!--
  Binoculars: watching, a pair of binoculars on a tripod. Moving part: bino.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import { at } from '../iso';

</script>

<g transform="translate(20 36.0)">
    <!-- binoculars on a tripod, looking at the board -->
    <g transform="translate({at(-46, -26, 0)})">
      <ellipse class="shd" opacity="0.14" cx="10" cy="1" rx="16" ry="5" />
      <path class="ink ln" stroke-width="2" d="M0 -46 L-12 0 M0 -46 L10 2 M0 -46 L2 4" />
      <g data-k="bino" style="transform-box: view-box; transform-origin: 0px -46px">
        <g transform="translate(0 -50) rotate(-36)">
          <rect class="sl3" x="-6" y="-14" width="24" height="10" rx="4" />
          <rect class="sl2" x="-6" y="-3" width="24" height="10" rx="4" />
          <rect class="ink" x="16" y="-15" width="6" height="12" rx="2.4" />
          <rect class="ink" x="16" y="-4" width="6" height="12" rx="2.4" />
          <rect class="sl1" x="-2" y="-12" width="12" height="2" rx="1" opacity="0.8" />
        </g>
      </g>
    </g>
</g>
