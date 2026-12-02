<!--
  Easel: a price chart on a tripod easel.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import { at, LEFT } from '../iso';

</script>

<g transform="translate(104 62.0)">
    <!-- the market story researcher at the chart easel, with a magnifier -->
    <path class="ink ln" stroke-width="2" d="M{at(-128, -4, 0)} L{at(-122, -10, 66)} M{at(-100, -4, 0)} L{at(-108, -10, 66)} M{at(-114, -18, 0)} L{at(-115, -10, 60)}" />
    <g transform={LEFT(-134, -6, 82)}>
      <rect class="sa3" x="-2" y="-2" width="40" height="32" rx="2" />
      <rect class="ppr" x="1" y="1" width="34" height="26" rx="1" />
      <path class="sl1" d="M4 22 L10 17 L15 19 L21 11 L26 13 L32 5 V24 H4Z" />
      <path class="sl3 ln" stroke-width="1.6" d="M4 22 L10 17 L15 19 L21 11 L26 13 L32 5" />
      <circle class="sg2" cx="32" cy="5" r="2" />
    </g>
</g>
