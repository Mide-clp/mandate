<!--
  Station 3, the research hub (The deep dive): a wide octagonal floor with the coin on a turntable in the middle and
  four researchers round it, each at their own tool: the market story researcher with a magnifier at the chart easel,
  the social media researcher with a phone and the chatter rising from it, the wallet data researcher stacking linked
  blocks (the chain), the project researcher at a laptop beside a blueprint. Every claim they find goes up on the
  evidence board at the back as a card; the devil's advocate argues from a red soapbox at the front.
  Moving parts (data-k): card1-4 (fly from a station to the board), bub1-3, blk (the lifted block), lensm (the
  magnifier), tap (the laptop's cursor), meter (the deep dive's spend filling its cup), and the people's hooks
  mkt-*, soc-*, wal-*, prj-*, dev-*; in front, the sign-off post's so-bar and so-lamp (SignoffGate).
  Props: layer ('back', or 'front': the devil's advocate, who stands in front of the outgoing belt).
-->
<script lang="ts">
  import Cup from '../things/Cup.svelte';
  import SignoffGate from '../things/SignoffGate.svelte';
  import Turntable from '../things/Turntable.svelte';
  import LaptopDesk from '../things/LaptopDesk.svelte';
  import BlockTable from '../things/BlockTable.svelte';
  import Easel from '../things/Easel.svelte';
  import EvidenceBoard from '../things/EvidenceBoard.svelte';
  import Prism from '../Prism.svelte';
  import Box from '../Box.svelte';
  import Person from '../Person.svelte';
  import { cast } from '../cast';
  import { P, pts, at, octo, ngon } from '../iso';
  import { bubble } from '../shapes';
  let { layer = 'back' }: { layer?: 'back' | 'front' } = $props();
</script>

{#if layer === 'back'}
  <Prism shape={octo(-150, -150, 300, 300, 62)} z={-18} h={18} ramp="pl" top="flr" band={9} bandClass="pl1" />
  <polygon class="ppr ln" stroke-width="1.2" stroke-dasharray="2 6" opacity="0.9" points={pts(...ngon(0, 0, 96, 48).map(([x, y]) => P(x, y, 0)))} />

<g transform="translate({at(-70, -126, 0)})"><EvidenceBoard /></g>
    <!-- the social media researcher, phone up, the chatter rising -->
  <Person k="soc" {...cast.social} x={P(-78, -64)[0]} y={P(-78, -64)[1]} scale={0.6} dir={1}
    armN={[10, -92, 16, -112]} armF={[18, -94, 22, -88]}>
    {#snippet hold()}<g transform="rotate(14 18 -118)"><rect class="ink" x="13" y="-126" width="9" height="15" rx="2" /><rect class="sl1" x="14.4" y="-124" width="6.2" height="10" rx="1" /></g>{/snippet}
  </Person>
  {#each [[-110, -150, 'sl1', 'sl3', -1], [-62, -168, 'sg1', 'sg3', 1], [-90, -192, 'ppr', 'sa3', -1]] as [bx, by, c1, c2, tl], i (i)}
    <g transform="translate({P(-78, -64)[0] + (bx as number) + 78} {(by as number) - 4})">
      <g data-k="bub{i + 1}" style="transform-box: fill-box; transform-origin: 30% 100%">
        <path class={c1 as string} d={bubble(30, 20, tl as number)} />
        {#if i === 1}<path class={c2 as string} d="M0 5 c-5 -3.4 -7 -5.4 -7 -7.6 c0 -2 1.6 -3.2 3.4 -3.2 c1.4 0 2.6 0.8 3.6 2 c1 -1.2 2.2 -2 3.6 -2 c1.8 0 3.4 1.2 3.4 3.2 c0 2.2 -2 4.2 -7 7.6z" />
        {:else if i === 2}<path class="{c2} ln" stroke-width="2" d="M-8 3 l5 -5 l3 3 l6 -6" />
        {:else}<path class="{c2} ln" stroke-width="2" d="M-8 -2 h16 M-8 3 h10" />{/if}
      </g>
    </g>
  {/each}

<g transform="translate({at(-114, -10, 0)})"><Easel /></g>
    <Person k="mkt" {...cast.market} x={P(-96, 30)[0]} y={P(-96, 30)[1]} scale={0.6} dir={1}
    armN={[6, -94, 22, -106]} armF={[16, -88, 18, -80]}>
    {#snippet hold()}
      <g data-k="lensm" style="transform-box: view-box; transform-origin: 22px -106px">
        <path class="ink ln" stroke-width="4" d="M22 -106 L30 -114" />
        <circle class="sl1" cx="37" cy="-121" r="10" opacity="0.6" />
        <circle class="sl3 ln" cx="37" cy="-121" r="10" stroke-width="3.6" />
        <path class="lit ln" stroke-width="2" d="M31 -124 a6 6 0 0 1 4 -4.4" />
      </g>
    {/snippet}
  </Person>

<g transform="translate({at(72, -108, 0)})"><BlockTable /></g>
    <Person k="wal" {...cast.wallet} x={P(86, -64)[0]} y={P(86, -64)[1]} scale={0.6} dir={-1}
    armN={[8, -100, 20, -116]} armF={[18, -98, 26, -112]}>
    {#snippet hold()}
      <g data-k="blk">
        <polygon class="sg1" points={pts([23, -128], [31, -124], [23, -120], [15, -124])} />
        <polygon class="sg2" points={pts([15, -124], [23, -120], [23, -110], [15, -114])} />
        <polygon class="sg3" points={pts([23, -120], [31, -124], [31, -114], [23, -110])} />
      </g>
    {/snippet}
  </Person>

<g transform="translate({at(-90, 77, 0)})"><LaptopDesk /></g>
    <Person k="prj" {...cast.project} x={P(-66, 112)[0]} y={P(-66, 112)[1]} scale={0.6} dir={-1}
    armN={[2, -90, 14, -88]} armF={[10, -92, 22, -92]} />

<g transform="translate({at(0, 0, 0)})"><Turntable /></g>
  <g transform="translate({at(43, 115, 0)})"><Cup /></g>
  {:else}
  <!-- the sign-off post on the belt in from the checkpoint: the find waits at its barrier for your yes -->
  <g transform="translate({at(39, 205, 0)})"><SignoffGate axis="-x" /></g>
  <!-- the devil's advocate on a red soapbox -->
  <Box x={96} y={58} w={26} d={26} h={14} ramp="rd" shadow={14} />
  <Person k="dev" {...cast.devil} mood2="grin" x={P(109, 71, 14)[0]} y={P(109, 71, 14)[1]} scale={0.6} dir={-1}
    armN={[4, -94, 8, -124]} armF={[16, -90, 20, -84]}>
    {#snippet hold()}<g transform="rotate(-20 9 -128)"><rect class="rd3" x="6.4" y="-142" width="5" height="18" rx="1.6" /><path class="rd1" d="M6.4 -142 l2.5 -5 l2.5 5z" /></g>{/snippet}
  </Person>
{/if}
