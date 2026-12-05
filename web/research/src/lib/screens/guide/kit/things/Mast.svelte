<!--
  Mast: the data sources, a lattice mast carrying three dish aerials, each sending its signal. Moving parts: dish1-3, wave1-3.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import { P, at } from '../iso';
  const dishes = [{ z: 122, s: 1 }, { z: 94, s: 0.86 }, { z: 68, s: 0.74 }];

</script>

<g transform="translate(0 65.0)">
    <!-- the mast and its three dishes -->
    <Box x={-70} y={-70} w={10} d={10} h={128} ramp="sl" shadow={30}
      onLeft={lattice} onRight={lattice} />
    <Box x={-74} y={-74} z={128} w={18} d={18} h={4} ramp="sl" />
    <circle class="rd2" cx={P(-65, -65, 140)[0]} cy={P(-65, -65, 140)[1]} r="2.6" />
    <path class="sl3 ln" stroke-width="1.6" d="M{at(-65, -65, 132)} L{at(-65, -65, 140)}" />
    {#each dishes as d, i (i)}
      {@const m = P(-58, -58, d.z)}
      <g transform="translate({m[0]} {m[1]}) scale({d.s})">
        <path class="sl3 ln" stroke-width="3" d="M-4 2 L8 4" />
        <g data-k="dish{i + 1}" style="transform-box: view-box; transform-origin: 8px 4px">
          <g transform="translate(18 6) rotate(-28)">
            <ellipse class="sl3" cx="1.6" cy="0" rx="9" ry="19" />
            <ellipse class="ppr" cx="0" cy="0" rx="8" ry="18" />
            <ellipse class="sl1" cx="0.8" cy="0" rx="6" ry="13.6" />
            <path class="lit ln" stroke-width="1.6" opacity="0.9" d="M-5 -10 a8 16 0 0 1 4 -6" />
            <path class="sl3 ln" stroke-width="1.6" d="M0 0 L14 0 M3 -12 L14 0 M3 12 L14 0" />
            <circle class="sa3" cx="15" cy="0" r="2.6" />
          </g>
        </g>
        <g data-k="wave{i + 1}" style="transform-box: view-box; transform-origin: 36px 8px">
          <path class="sa3 ln" stroke-width="2.4" opacity="0.85" d="M44 -2 a14 14 0 0 1 2 18 M52 -8 a22 22 0 0 1 3 29 M60 -14 a30 30 0 0 1 4 40" />
        </g>
      </g>
    {/each}
</g>

{#snippet lattice()}
  <path class="sl1 ln" stroke-width="1" opacity="0.8" d="M0 0 L10 16 L0 32 L10 48 L0 64 L10 80 L0 96 L10 112 L0 128 M10 0 L0 16 L10 32 L0 48 L10 64 L0 80 L10 96 L0 112 L10 128" />
{/snippet}
