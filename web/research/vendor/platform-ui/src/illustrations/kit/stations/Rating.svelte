<!--
  Station 4, the rating stand (The rating): a square stand raised high on legs. At the back, a big dial reads how
  much solid evidence the report found (its needle swings up and settles), and beside it a board of ten lamps shows
  the report's chance of being right, lit one by one; the final reviewer brings the report to the lectern.
  Moving parts (data-k): needle, c1-c10 (the lamps), and the reviewer's rev-* hooks.
  Props: layer ('back' draws everything; this station has no front layer).
-->
<script lang="ts">
  import Chance from '../things/Chance.svelte';
  import Dial from '../things/Dial.svelte';
  import Prism from '../Prism.svelte';
  import Box from '../Box.svelte';
  import Person from '../Person.svelte';
  import { cast } from '../cast';
  import { P, at, rect } from '../iso';
  let { layer = 'back' }: { layer?: 'back' | 'front' } = $props();
</script>

{#if layer === 'back'}
  {#each [[-82, -72], [74, -72], [-82, 64], [74, 64]] as [lx, ly] (`${lx}${ly}`)}
    <Box x={lx} y={ly} z={-72} w={8} d={8} h={58} ramp="sl" rim={false} />
  {/each}
  <Prism shape={rect(-90, -78, 180, 156)} z={-14} h={14} ramp="sa" top="flr" band={8} bandClass="sa1" />

<g transform="translate({at(-36, -63, 0)})"><Dial /></g>
  <g transform="translate({at(43, -64, 0)})"><Chance /></g>
    <!-- the lectern beside the belt, and the final reviewer with the report -->
  <!-- the lectern: a foot, a post and a slanted reading top with the report on it -->
  <Box x={-26} y={42} w={20} d={20} h={4} ramp="pl" shadow={16} />
  <Box x={-19} y={49} z={4} w={6} d={6} h={30} ramp="pl" rim={false} />
  <polygon class="pl3" points={[P(-28, 38, 42), P(-6, 38, 34), P(-6, 64, 34), P(-28, 64, 42)].map((p) => p.join(',')).join(' ')} />
  <polygon class="pl1" points={[P(-28, 38, 44), P(-6, 38, 36), P(-6, 64, 36), P(-28, 64, 44)].map((p) => p.join(',')).join(' ')} />
  <polygon class="ppr" points={[P(-25, 43, 43.4), P(-9, 43, 37.6), P(-9, 59, 37.6), P(-25, 59, 43.4)].map((p) => p.join(',')).join(' ')} />
  <Person k="rev" {...cast.reviewer} mood2="smile" x={P(-54, 66)[0]} y={P(-54, 66)[1]} scale={0.6} dir={1}
    armN={[4, -90, 24, -98]} armF={[16, -90, 26, -96]}>
    {#snippet hold()}
      <g transform="rotate(-12 26 -100)">
        <rect class="pl3" x="16" y="-112" width="22" height="16" rx="2" />
        <rect class="ppr" x="18" y="-114" width="18" height="14" rx="1" transform="rotate(-6 27 -107)" />
        <rect class="pl2" x="16" y="-108" width="22" height="12" rx="2" />
        <circle class="sa2" cx="27" cy="-102" r="3" />
      </g>
    {/snippet}
  </Person>
{/if}
