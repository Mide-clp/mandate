<!--
  Plant: a potted plant, for a corner that needs life.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import { at } from '../iso';

</script>

<g transform="translate(-4 -60.0)">
    <!-- a plant at the edge -->
    <g transform="translate({at(62, 58, 0)})">
      <ellipse class="shd" opacity="0.14" cx="10" cy="2" rx="14" ry="5" />
      <path class="pl2" d="M-9 0 v-14 h18 v14 a9 4.5 0 0 1 -18 0z" />
      <ellipse class="pl3" cx="0" cy="-14" rx="9" ry="4.5" />
      <path class="sg3" d="M0 -15 c-12 -4 -15 -18 -9 -26 c6 6 9 15 9 26z" />
      <path class="sg2" d="M1 -15 c2 -14 9 -22 18 -24 c0 12 -7 21 -18 24z" />
      <path class="sg2" d="M-1 -15 c-3 -15 0 -28 6 -35 c3 11 2 25 -6 35z" />
    </g>
</g>
