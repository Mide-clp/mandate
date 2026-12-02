<!--
  Station 1, the listing dock (A coin is listed): a round platform. At the back a lattice mast carries three dish
  aerials, the data sources, each sending its signal to the hopper; the hopper takes in every new listing, drops the
  noise down a short chute into the bin at the front, and lets the coin worth following out of its side onto the belt,
  where a spotlight on a post picks it out. Moving parts (data-k): dish1-3, wave1-3, lamp, spot, hatch, and the lookout's scout-* hooks.
  Props: layer ('back' draws everything; this station has no front layer).
-->
<script lang="ts">
  import Plant from '../things/Plant.svelte';
  import Bin from '../things/Bin.svelte';
  import Hopper from '../things/Hopper.svelte';
  import Mast from '../things/Mast.svelte';
  import Prism from '../Prism.svelte';
  import Box from '../Box.svelte';
  import Person from '../Person.svelte';
  import { cast } from '../cast';
  import { P, pts, at, ngon } from '../iso';
  let { layer = 'back' }: { layer?: 'back' | 'front' } = $props();
  const uid = $props.id();
</script>

{#if layer === 'back'}
  <defs>
    <linearGradient id="{uid}-beam" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sa1" stop-opacity="0.9" /><stop offset="1" class="sa1" stop-opacity="0.15" /></linearGradient>
    <radialGradient id="{uid}-pool"><stop offset="0" class="sa1" stop-opacity="0.95" /><stop offset="1" class="sa1" stop-opacity="0" /></radialGradient>
  </defs>
  <Prism shape={ngon(0, 0, 104, 40)} z={-18} h={18} ramp="sl" top="flr" band={9} bandClass="sl1" />
  <polygon class="ppr ln" stroke-width="1" stroke-dasharray="2 5" opacity="0.8" points={pts(...ngon(0, 0, 70, 40).map(([x, y]) => P(x, y, 0)))} />

<g transform="translate({at(-65, -65, 0)})"><Mast /></g>
  <g transform="translate({at(-35, -10, 0)})"><Hopper /></g>
  <g transform="translate({at(-38, 47, 0)})"><Bin /></g>
    <!-- the spotlight on its post, aimed at the belt -->
  <Box x={54} y={-66} w={5} d={5} h={92} ramp="sl" shadow={36} />
  <Box x={50} y={-70} w={13} d={13} h={3} ramp="sl" />
  <g transform="translate({P(56, -64, 96)[0]} {P(56, -64, 96)[1]})">
    <g data-k="lamp" style="transform-box: view-box; transform-origin: 0px 0px">
      <path class="sl3" d="M-6 -6 L10 2 L6 12 L-9 3Z" />
      <path class="sl2" d="M-6 -6 L10 2 L8 6 L-8 -1Z" />
      <ellipse class="sa1" cx="9.6" cy="7.6" rx="3.4" ry="6.2" transform="rotate(-62 9.6 7.6)" />
    </g>
  </g>
  <!-- the lookout, beside the spotlight's post, who points out the coin worth following -->
  <Person k="scout" {...cast.scout} mood2="grin" x={P(74, -36)[0]} y={P(74, -36)[1]} scale={0.6} dir={-1}
    armN={[6, -90, 14, -76]} armF={[16, -90, 22, -84]} />
  <g data-k="spot" class="beam">
    <polygon fill="url(#{uid}-beam)" points={pts(P(56, -60, 92), P(64, -66, 96), P(62, 18, 10), P(20, 18, 10))} opacity="0.55" />
    <ellipse cx={P(40, 0, 10)[0]} cy={P(40, 0, 10)[1]} rx="34" ry="15" fill="url(#{uid}-pool)" />
  </g>

<g transform="translate({at(62, 58, 0)})"><Plant /></g>
  {/if}

