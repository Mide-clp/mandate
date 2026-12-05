<!--
  Chance: the chance it is right, a board of ten lamps with six lit. Moving parts: c1-c10.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { LEFT } from '../iso';

</script>

<g transform="translate(-107 10.5)">
    <!-- the chance board: ten lamps -->
    <Box x={10} y={-70} w={66} d={12} h={14} ramp="sl" shadow={16} />
    <g transform={LEFT(12, -58, 66)}>
      <rect class="sl3" x="-2" y="-2" width="66" height="40" rx="4" />
      <rect class="sl2" x="1" y="1" width="60" height="34" rx="3" />
      {#each Array.from({ length: 10 }, (_, i) => i) as i (i)}
        {@const cx = 9 + (i % 5) * 11}
        {@const cy = 11 + Math.floor(i / 5) * 14}
        <circle class="sl3" {cx} {cy} r="4.4" />
        <circle class="ink" {cx} {cy} r="3.4" opacity="0.6" />
        <g data-k="c{i + 1}" opacity={i < 6 ? 1 : 0}><circle class="sa1" {cx} {cy} r="3.8" /><circle class="lit" cx={cx - 1.2} cy={cy - 1.2} r="1.2" /></g>
      {/each}
    </g>
</g>
