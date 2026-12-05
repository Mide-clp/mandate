<!--
  Station 2, the checkpoint (Safety checks and a quick screen): a square deck raised on legs, reached by the belt's
  ramp. The coin rides through a security arch whose scanning curtain sweeps it while three lamps on the lintel light
  one by one (money in its pools, holders, the contract); a coin that fails is shoved off the belt by the reject arm
  into the red-banded bin; the inspector keeps the clipboard. Past the arch the quick-screen kiosk swings its big lens
  over the coin and lights one of its three grades. Moving parts (data-k): scan, chk1-3 (-g green, -r red), push,
  lens, grade1-3, and the inspector's insp-* hooks.
  Props: layer ('back' or 'front': the arch's front pillar, lintel and curtain, and the lens, which the coin passes behind).
-->
<script lang="ts">
  import Kiosk from '../things/Kiosk.svelte';
  import Arch from '../things/Arch.svelte';
  import Lens from '../things/Lens.svelte';
  import Prism from '../Prism.svelte';
  import Box from '../Box.svelte';
  import Person from '../Person.svelte';
  import { cast } from '../cast';
  import { P, pts, at, rect } from '../iso';
  let { layer = 'back' }: { layer?: 'back' | 'front' } = $props();
  const AX = -40; // the arch's x
</script>

{#if layer === 'back'}
  <!-- legs, then the deck -->
  {#each [[-112, -78], [104, -78], [-112, 70], [104, 70]] as [lx, ly] (`${lx}${ly}`)}
    <Box x={lx} y={ly} z={-58} w={8} d={8} h={44} ramp="sl" rim={false} />
  {/each}
  <Prism shape={rect(-120, -85, 240, 170)} z={-14} h={14} ramp="sg" top="flr" band={8} bandClass="sg1" />
  <g transform="translate({at(-120, -85, 0)})" class="ppr ln" opacity="0.7" stroke-width="1">
    {#each [60, 120, 180] as u (u)}<polyline points={pts(P(u, 8, 0), P(u, 162, 0))} />{/each}
  </g>

  <!-- the arch's back pillar -->
  <g transform="translate({at(AX, 0, 0)})"><Arch part="back" /></g>

  <!-- the reject arm behind the belt, and the bin in front of it -->
  <Box x={-8} y={-44} w={22} d={18} h={20} ramp="sl" shadow={12}>
    {#snippet onLeft()}<rect class="sl3" x="4" y="6" width="14" height="8" rx="2" /><circle class="rd2" cx="18" cy="4" r="1.6" />{/snippet}
  </Box>
  <g data-k="push" style="transform-box: view-box; transform-origin: 0px 0px">
    <polygon class="sl1" points={pts(P(-2, -26, 14), P(8, -26, 14), P(8, -16, 14), P(-2, -16, 14))} />
    <polygon class="sl2" points={pts(P(-2, -16, 14), P(8, -16, 14), P(8, -16, 10), P(-2, -16, 10))} />
    <polygon class="sa2" points={pts(P(-6, -18, 22), P(12, -18, 22), P(12, -16, 22), P(-6, -16, 22))} />
    <polygon class="sa3" points={pts(P(-6, -16, 22), P(12, -16, 22), P(12, -16, 10), P(-6, -16, 10))} />
  </g>
  <Box x={-16} y={26} w={34} d={30} h={22} ramp="sl" top="ink" shadow={14}>
    {#snippet onLeft()}<rect class="rd2" x="0" y="3" width="34" height="5" /><path class="ppr ln" stroke-width="2" d="M14 13 l6 6 M20 13 l-6 6" />{/snippet}
    {#snippet onRight()}<rect class="rd3" x="0" y="3" width="30" height="5" />{/snippet}
  </Box>

  <!-- the inspector, with clipboard and pen -->
  <Person k="insp" {...cast.inspector} mood2="worried" x={P(-98, -40)[0]} y={P(-98, -40)[1]} scale={0.62} dir={1}
    armN={[-4, -84, 18, -88]} armF={[18, -88, 26, -92]}>
    {#snippet hold()}
      <g transform="rotate(-8 22 -96)">
        <rect class="sa3" x="14" y="-108" width="18" height="24" rx="2" />
        <rect class="ppr" x="16" y="-105" width="14" height="19" rx="1" />
        <rect class="ink" x="19" y="-110" width="8" height="4" rx="1.4" />
        <path class="sl2 ln" stroke-width="1.2" d="M18.4 -100 h9 M18.4 -96 h9 M18.4 -92 h6" />
        <path class="sg3 ln" stroke-width="1.6" d="M18 -101 l1.4 1.4 l2.6 -2.8" />
      </g>
    {/snippet}
  </Person>
{:else}
  <!-- the arch's curtain, front pillar and lintel, which the coin passes behind -->
  <g transform="translate({at(AX, 0, 0)})"><Arch part="front" /></g>
  <g transform="translate({at(94, -51, 0)})"><Kiosk /></g>
  <!-- the lens on its arm, hanging over the belt's corner -->
  <g transform="translate({at(84, -40, 96)})"><Lens /></g>
{/if}
