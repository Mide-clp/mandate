<!--
  Station 7, the control deck (The guard rails): a deck with a fence. The fence is the rails.
  The daily budget is a glass jar. Coins drop into it. It has a red limit line that the coins must not pass.
  A receipt on a clip next to it is the bill check.
  The AI services are two levers on a panel. When one fails again and again, it stops and its backup starts.
  The big stop button is on a striped pedestal, below a flip-up guard. You keep a hand near it.
  When you press it, a red ring expands and everything stops.
  Moving parts (data-k): fill (the coins in the jar), drop1-3, billok, ai1, ai1x, lev1, ai2, lev2, cover, btn, ring,
  and the you7-* hooks of the operator.
  Props: layer ('back', or 'front': the front rails).
-->
<script lang="ts">
  import StopButton from '../things/StopButton.svelte';
  import Clipboard from '../things/Clipboard.svelte';
  import Jar from '../things/Jar.svelte';
  import SwitchPanel from '../things/SwitchPanel.svelte';
  import Prism from '../Prism.svelte';
  import Person from '../Person.svelte';
  import { cast } from '../cast';
  import { P, pts, at, rect } from '../iso';
  let { layer = 'back' }: { layer?: 'back' | 'front' } = $props();
  const W = 130, D = 90;
  const backX = [-130, -90, -50, -10, 30, 70, 110], sideY = [-90, -50, -10, 30, 70];
</script>

{#if layer === 'back'}
  <Prism shape={rect(-W, -D, 2 * W, 2 * D)} z={-16} h={16} ramp="sl" top="flr" band={8} bandClass="sl1" />
  <g class="ppr ln" stroke-width="0.9" opacity="0.8">
    {#each [-65, 0, 65] as x (x)}<polyline points={pts(P(x, -D + 8, 0), P(x, D - 8, 0))} />{/each}
    <polyline points={pts(P(-W + 8, 0, 0), P(W - 8, 0, 0))} />
  </g>
  <!-- Back rails. -->
  {#each backX as x (x)}<polyline class="sl3 ln" stroke-width="2.2" points={pts(P(x, -D, 0), P(x, -D, 24))} />{/each}
  {#each sideY as y (y)}<polyline class="sl3 ln" stroke-width="2.2" points={pts(P(-W, y, 0), P(-W, y, 24))} />{/each}
  <polyline class="sl2 ln" stroke-width="2.8" points={pts(P(-W, D, 24), P(-W, -D, 24), P(W, -D, 24))} />
  <polyline class="sl2 ln" stroke-width="1.6" points={pts(P(-W, D, 12), P(-W, -D, 12), P(W, -D, 12))} />

<g transform="translate({at(52, -75, 0)})"><SwitchPanel /></g>
  <g transform="translate({at(-72, -26, 0)})"><Jar /></g>
  <g transform="translate({at(-20, -48, 0)})"><Clipboard /></g>
  <g transform="translate({at(40, 34, 0)})"><StopButton /></g>
    <Person k="you7" {...cast.you} mood="focus" mood2="calm" x={P(94, 50)[0]} y={P(94, 50)[1]} scale={0.6} dir={-1}
    armN={[6, -90, 18, -80]} armF={[16, -90, 22, -82]} />
{:else}
  <!-- Front rails, with a gap for the walkway. -->
  {#each backX.filter((x) => x < -40 || x > 0) as x (x)}<polyline class="sl3 ln" stroke-width="2.4" points={pts(P(x, D, 0), P(x, D, 24))} />{/each}
  {#each sideY as y (y)}<polyline class="sl3 ln" stroke-width="2.4" points={pts(P(W, y, 0), P(W, y, 24))} />{/each}
  <polyline class="sl3 ln" stroke-width="2.4" points={pts(P(W, D, 0), P(W, D, 24))} />
  <polyline class="sl2 ln" stroke-width="3" points={pts(P(-W, D, 24), P(-46, D, 24))} />
  <polyline class="sl2 ln" stroke-width="3" points={pts(P(6, D, 24), P(W, D, 24), P(W, -D, 24))} />
  <polyline class="lit ln" stroke-width="1" opacity="0.8" points={pts(P(6, D, 25.4), P(W, D, 25.4), P(W, -D, 25.4))} />
  <polyline class="sl2 ln" stroke-width="1.8" points={pts(P(6, D, 12), P(W, D, 12), P(W, -D, 12))} />
  <polyline class="sl2 ln" stroke-width="1.8" points={pts(P(-W, D, 12), P(-46, D, 12))} />
{/if}
