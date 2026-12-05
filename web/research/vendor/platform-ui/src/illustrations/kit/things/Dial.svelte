<!--
  Dial: the evidence score, a big dial on a plinth, its needle at 62 of 100. Moving part: needle.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { LEFT } from '../iso';
  const arc = (r: number, a0: number, a1: number) => {
    const p = (a: number) => `${(Math.cos(a) * r).toFixed(2)} ${(Math.sin(a) * r).toFixed(2)}`;
    return `M${p(a0)} A${r} ${r} 0 0 1 ${p(a1)}`;
  };
  const deg = Math.PI / 180;

</script>

<g transform="translate(-27 49.5)">
    <!-- the dial on its plinth -->
    <Box x={-66} y={-70} w={60} d={14} h={22} ramp="sl" shadow={20} />
    <g transform={LEFT(-70, -56, 96)}>
      <path class="sl3" d="M2 74 V40 a34 34 0 0 1 68 0 V74z" />
      <path class="ppr" d="M6 72 V40 a30 30 0 0 1 60 0 V72z" />
      <g transform="translate(36 44)">
        <path class="sl1 ln" stroke-width="7" d={arc(22, 180 * deg, 240 * deg)} />
        <path class="sa1 ln" stroke-width="7" d={arc(22, 240 * deg, 300 * deg)} />
        <path class="sg1 ln" stroke-width="7" d={arc(22, 300 * deg, 360 * deg)} />
        {#each Array.from({ length: 11 }, (_, i) => 180 + i * 18) as a (a)}
          <path class="sl3 ln" stroke-width="1.2" d="M{(Math.cos(a * deg) * 27).toFixed(2)} {(Math.sin(a * deg) * 27).toFixed(2)} L{(Math.cos(a * deg) * 30).toFixed(2)} {(Math.sin(a * deg) * 30).toFixed(2)}" />
        {/each}
        <g data-k="needle" style="transform-box: view-box; transform-origin: 0px 0px; rotate: 21.6deg">
          <path class="rd2" d="M-2.2 0 L0 -25 L2.2 0Z" transform="rotate(-90)" />
        </g>
        <circle class="ink" r="4" /><circle class="sl1" r="1.6" />
        <rect class="sl1" x="-16" y="14" width="32" height="8" rx="2" />
      </g>
    </g>
</g>
