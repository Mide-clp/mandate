<!--
  Station 6, the watch deck and the paper portfolio (Watching and the paper portfolio): an L-shaped deck.
  Watch wing: the coin is pinned to the watch board, with the other coins that you follow.
  At night, the sky sign changes to the moon and the deck becomes dim.
  The binoculars sweep the board, and each card gets its nightly check.
  Portfolio wing: a small printer prints a practice trade as a paper certificate, next to a tray of paper coins.
  No real money moves.
  Moving parts (data-k): sun, moon, stars, bino, nchk1-5, cert, pcoin, and the you6-* hooks of the operator.
  Props: layer ('back' draws everything; the film draws the night over the full stage).
-->
<script lang="ts">
  import PrintTable from '../things/PrintTable.svelte';
  import Cabinet from '../things/Cabinet.svelte';
  import Binoculars from '../things/Binoculars.svelte';
  import SkySign from '../things/SkySign.svelte';
  import WatchBoard from '../things/WatchBoard.svelte';
  import Prism from '../Prism.svelte';
  import Box from '../Box.svelte';
  import Person from '../Person.svelte';
  import Coin from '../Coin.svelte';
  import { cast } from '../cast';
  import { P, at } from '../iso';
  let { layer = 'back' }: { layer?: 'back' | 'front' } = $props();
  const L: [number, number][] = [[-120, -110], [20, -110], [20, -20], [124, -20], [124, 100], [-120, 100]];
</script>

{#if layer === 'back'}
  {#each [[-114, -104], [12, -104], [116, -14], [-114, 92], [116, 92]] as [lx, ly] (`${lx}${ly}`)}
    <Box x={lx} y={ly} z={-56} w={8} d={8} h={42} ramp="sl" rim={false} />
  {/each}
  <Prism shape={L} z={-14} h={14} ramp="sg" top="flr" band={8} bandClass="sg1" />

<g transform="translate({at(-57, -100, 0)})"><WatchBoard /></g>
  <g transform="translate({at(-112, 26, 0)})"><SkySign /></g>
  <g transform="translate({at(-46, -26, 0)})"><Binoculars /></g>
  <g transform="translate({at(101, -1, 0)})"><Cabinet /></g>
  <g transform="translate({at(56, 56, 0)})"><PrintTable /></g>
    <Person k="you6" {...cast.you} mood="focus" mood2="smile" x={P(46, 14)[0]} y={P(46, 14)[1]} scale={0.6} dir={-1}
    armN={[6, -88, 22, -80]} armF={[16, -90, 28, -86]}>
    {#snippet hold()}<g data-k="pcoin"><Coin x={26} y={-82} r={5} view="face" tone="paper" /></g>{/snippet}
  </Person>
{/if}
