<!--
  Clipboard: the bill check, a receipt clipped to a board on a post, ticked when our count matches the bill. Moving part: billok.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { at } from '../iso';

</script>

<g transform="translate(-28 34.0)">
    <Box x={-24} y={-52} w={8} d={8} h={34} ramp="sl" rim={false} shadow={14} />
    <g transform="translate({at(-20, -48, 46)}) rotate(-6)">
      <rect class="sa3" x="-11" y="-16" width="22" height="30" rx="2" />
      <rect class="ppr" x="-9" y="-13" width="18" height="25" rx="1" />
      <rect class="ink" x="-5" y="-18" width="10" height="4" rx="1.4" />
      <path class="sl2 ln" stroke-width="1.2" d="M-6 -7 h12 M-6 -3 h12 M-6 1 h8" />
      <g data-k="billok" opacity="0"><circle class="sg2" cx="5" cy="8" r="5" /><path class="ppr ln" stroke-width="1.6" d="M2.6 8 l1.6 1.6 l3 -3.2" /></g>
    </g>
</g>
