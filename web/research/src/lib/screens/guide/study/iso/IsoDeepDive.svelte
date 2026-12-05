<!--
  Isometric, scene b: the deep dive. The coin sits on a turntable in the middle of a ring; four researchers work it
  from four stations (the market reader with a magnifier at the chart easel, the social listener at the telescope
  with chatter floating up, the on-chain tracer stacking linked blocks, the project reader at a laptop and a paper
  stack) while the devil's advocate argues from a red soapbox at the edge.
  live: the motion sample. Mechanical idle loops in step: the turntable ticks, the lens sweeps, chatter pops up in
  turn, the cursor blinks, the block is lifted and set down, the flag waves; all off under reduced motion.
-->
<script lang="ts">
  import Illo from '../Illo.svelte';
  import IsoBox from './IsoBox.svelte';
  import IsoPerson from './IsoPerson.svelte';
  import Coin from './Coin.svelte';
  import { P, pts, TOP, LEFT, RIGHT } from './iso';
  let { live = false }: { live?: boolean } = $props();
  const at = (x: number, y: number, z = 0) => P(x, y, z).join(' ');
</script>

<Illo kind="iso" {live}>
  {#snippet children(uid)}
    <defs>
      <linearGradient id="{uid}-ped" x1="0" x2="1"><stop offset="0" class="sl1" /><stop offset="0.45" class="sl2" /><stop offset="1" class="sl3" /></linearGradient>
      <radialGradient id="{uid}-glow"><stop offset="0" class="sa1" stop-opacity="0.95" /><stop offset="1" class="sa1" stop-opacity="0" /></radialGradient>
      <linearGradient id="{uid}-scr" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sl2" /><stop offset="1" class="sl3" /></linearGradient>
    </defs>
    <circle class="gnd" cx="240" cy="158" r="150" />
    <ellipse class="shd" opacity="0.14" cx="240" cy="296" rx="200" ry="14" filter="url(#{uid}-blur)" />
    <path class="sl2 ln" stroke-width="1.6" d="M58 70 h8 M62 66 v8 M446 260 h8 M450 256 v8" />

    <!-- the stage -->
    <IsoBox x={-140} y={-90} z={-12} w={280} d={180} h={12} ramp="sl" top="flr" />
    <ellipse class="ppr ln" cx="240" cy="170" rx="99" ry="49.5" stroke-width="1.4" stroke-dasharray="2 6" opacity="0.95" />
    <ellipse class="ppr ln" cx="240" cy="170" rx="52" ry="26" stroke-width="1.2" opacity="0.7" />

    <!-- back: the social listener at the telescope, chatter rising -->
    <g class="chatter">
      <g class="pop p1" transform="translate(372 58)">
        <path class="sl1" d="M-16 -11 h32 a6 6 0 0 1 6 6 v10 a6 6 0 0 1 -6 6 h-20 l-7 6 v-6 h-5 a6 6 0 0 1 -6 -6 v-10 a6 6 0 0 1 6 -6z" />
        <path class="sl3 ln" stroke-width="2" d="M-10 -3 h18 M-10 3 h11" />
      </g>
      <g class="pop p2" transform="translate(424 84)">
        <path class="sg1" d="M-14 -10 h28 a6 6 0 0 1 6 6 v8 a6 6 0 0 1 -6 6 h-5 v6 l-7 -6 h-16 a6 6 0 0 1 -6 -6 v-8 a6 6 0 0 1 6 -6z" />
        <path class="sg3" d="M0 4.4 c-5 -3.4 -7 -5.4 -7 -7.6 c0 -2 1.6 -3.2 3.4 -3.2 c1.4 0 2.6 0.8 3.6 2 c1 -1.2 2.2 -2 3.6 -2 c1.8 0 3.4 1.2 3.4 3.2 c0 2.2 -2 4.2 -7 7.6z" />
      </g>
      <g class="pop p3" transform="translate(404 32)">
        <path class="ppr" d="M-11 -9 h22 a5 5 0 0 1 5 5 v7 a5 5 0 0 1 -5 5 h-13 l-6 5 v-5 h-3 a5 5 0 0 1 -5 -5 v-7 a5 5 0 0 1 5 -5z" />
        <path class="sa3 ln" stroke-width="2" d="M-5 2 l4 -5 l3 3 l5 -5" />
      </g>
    </g>
    <ellipse class="shd" opacity="0.16" cx="340" cy="140" rx="16" ry="5" />
    <path class="ink ln" stroke-width="2" d="M326 104 L314 140 M326 104 L338 142 M326 104 L330 146" />
    <g transform="rotate(-24 326 100)">
      <rect class="sl2" x="300" y="94" width="50" height="12" rx="3" />
      <rect class="sl3" x="300" y="100" width="50" height="6" rx="2" />
      <rect class="sl3" x="346" y="91" width="10" height="18" rx="2.4" />
      <rect class="sl1" x="347" y="92.5" width="3" height="15" rx="1.4" />
      <rect class="ink" x="294" y="96" width="8" height="8" rx="2" />
      <rect class="sl1" x="304" y="96" width="38" height="2" rx="1" opacity="0.9" />
    </g>
    <IsoPerson x={298} y={140} shirt="pl" pants="sl" skin="sk3" hair="ink" near={[-2, -44, 3, -48]} far={[10, -40, 12, -46]} />

    <!-- left: the market reader with a magnifier at the chart easel -->
    <path class="ink ln" stroke-width="2" d="M146 96 L140 150 M170 108 L176 154 M158 102 L160 148" />
    <g transform={LEFT(-118, -16, 40)}>
      <rect class="sa3" x="-2" y="-2" width="40" height="32" rx="2" />
      <rect class="ppr" x="1" y="1" width="34" height="26" rx="1" />
      <path class="sl1" d="M4 22 L10 17 L15 19 L21 11 L26 13 L32 5 V24 H4Z" />
      <path class="sl3 ln" stroke-width="1.6" d="M4 22 L10 17 L15 19 L21 11 L26 13 L32 5" />
      <circle class="sg2" cx="32" cy="5" r="2" />
    </g>
    <IsoPerson x={186} y={152} dir={-1} shirt="sa" pants="sl" skin="sk1" hair="sa3" hairStyle="long" near={[4, -48, 12, -52]} far={[8, -32, 7, -24]}>
      {#snippet hold()}
        <g class="lens">
          <path class="ink ln" stroke-width="3" d="M12 -52 L17 -58" />
          <circle class="sl1" cx="21.5" cy="-63" r="7" opacity="0.65" />
          <circle class="sl3 ln" cx="21.5" cy="-63" r="7" stroke-width="2.6" />
          <path class="lit ln" stroke-width="1.4" d="M17.6 -64.6 a4.2 4.2 0 0 1 3 -3" />
        </g>
      {/snippet}
    </IsoPerson>

    <!-- centre: the coin on its turntable -->
    <g transform="translate(240 170)">
      <ellipse class="shd" opacity="0.18" cx="6" cy="3" rx="30" ry="12" />
      <path d="M-22.6 0 v-16 h45.2 v16 a22.6 11.3 0 0 1 -45.2 0z" fill="url(#{uid}-ped)" />
      <ellipse class="sl1" cx="0" cy="-16" rx="22.6" ry="11.3" />
      <ellipse class="sl2" cx="0" cy="-16" rx="14" ry="7" />
      <circle cx="0" cy="-48" r="34" fill="url(#{uid}-glow)" />
    </g>
    <g class="spin"><Coin x={240} y={130} r={21} /></g>

    <!-- front: the project reader at a laptop and a paper stack -->
    <IsoBox x={-26} y={50} w={34} d={26} h={20} ramp="sa" shadow={18} />
    <g transform={TOP(-24, 54, 20)}>
      <rect class="ppr" x="2" y="2" width="12" height="15" rx="1" transform="rotate(6 8 9)" />
      <rect class="ppr" x="1" y="1" width="12" height="15" rx="1" />
      <path class="sl2 ln" stroke-width="1" d="M3 5 h8 M3 8 h8 M3 11 h5" />
    </g>
    <IsoBox x={-4} y={56} z={20} w={12} d={16} h={1.6} ramp="sl" rim={false} />
    <g transform={RIGHT(8, 72, 34)}>
      <rect class="ink" x="-1" y="0" width="18" height="13" rx="1.6" />
      <rect x="1" y="1.6" width="14" height="9.8" rx="0.8" fill="url(#{uid}-scr)" />
      <path class="sl1 ln" stroke-width="1.2" d="M3 4.4 h7 M3 7 h4" />
      <rect class="sg1 cursor" x="8" y="6.2" width="1.6" height="2" />
    </g>
    <IsoPerson x={212} y={226} dir={-1} shirt="sl" pants="pl" skin="sk2" hair="pl3" hairStyle="short" near={[2, -30, 12, -30]} far={[8, -31, 15, -32]} />

    <!-- right: the on-chain tracer and the linked blocks -->
    <IsoBox x={40} y={-10} w={12} d={12} h={12} ramp="sg" shadow={8} />
    <IsoBox x={60} y={-10} w={12} d={12} h={12} ramp="sg" shadow={8} />
    <IsoBox x={80} y={-10} w={12} d={12} h={12} ramp="sg" shadow={8} />
    {#each [52, 72] as bx (bx)}
      <g transform={LEFT(bx, 2, 7)}><rect class="sg3 ln" x="-2" y="-1.6" width="12" height="3.2" rx="1.6" stroke-width="1.6" /></g>
    {/each}
    <IsoPerson x={348} y={224} dir={-1} shirt="sg" pants="sl" skin="sk1" hair="ink" hairStyle="cap" near={[-2, -50, 5, -60]} far={[10, -50, 12, -60]} />
    <g class="lift">
      <polygon class="sa1" points={pts([338, 150], [346, 154], [338, 158], [330, 154])} />
      <polygon class="sa2" points={pts([330, 154], [338, 158], [338, 167], [330, 163])} />
      <polygon class="sa3" points={pts([338, 158], [346, 154], [346, 163], [338, 167])} />
    </g>

    <!-- the devil's advocate on a red soapbox -->
    <IsoBox x={112} y={-62} w={22} d={22} h={10} ramp="rd" shadow={10} />
    <g transform="translate({at(123, -51, 10)})">
      <g class="flag" transform="translate(-22 -50)">
        <path class="ink ln" stroke-width="1.6" d="M0 0 V26" />
        <path class="rd2" d="M0 0 h16 l-4 6 l4 6 h-16z" />
        <path class="ppr ln" stroke-width="1.6" d="M4.6 3.4 c0 -2 3.6 -2 3.6 0 c0 1.6 -1.8 1.6 -1.8 3.2 M6.4 9 v0.1" />
      </g>
    </g>
    <IsoPerson x={P(123, -51, 10)[0]} y={P(123, -51, 10)[1]} dir={-1} shirt="rd" pants="pl" skin="sk2" hair="ink" horns near={[6, -42, 13, -50]} far={[8, -30, 8, -22]} />
    <g transform="translate(446 134)" filter="url(#{uid}-lift)">
      <path class="rd1" d="M-14 -11 h28 a6 6 0 0 1 6 6 v10 a6 6 0 0 1 -6 6 h-8 l2 7 l-10 -7 h-12 a6 6 0 0 1 -6 -6 v-10 a6 6 0 0 1 6 -6z" />
      <path class="rd3 ln" stroke-width="2.4" d="M-6 -3.4 c0 -3.4 6 -3.4 6 0 c0 2.6 -3 2.6 -3 5.4 M-3 6 v0.1 M6 -5 v6 M6 6 v0.1" />
    </g>
  {/snippet}
</Illo>

<style>
  @media (prefers-reduced-motion: no-preference) {
    :global([data-live]) :global(.spin) { animation: study-iso-tick 4800ms steps(1, end) infinite; transform-box: fill-box; transform-origin: center; }
    :global([data-live]) :global(.lens) { animation: study-iso-sweep 3200ms cubic-bezier(0.65, 0, 0.35, 1) infinite; transform-box: view-box; transform-origin: 12px -52px; }
    :global([data-live]) :global(.pop) { animation: study-iso-pop 4800ms cubic-bezier(0.34, 1.56, 0.64, 1) infinite both; transform-box: fill-box; transform-origin: 30% 100%; }
    :global([data-live]) :global(.pop.p2) { animation-delay: 1600ms; }
    :global([data-live]) :global(.pop.p3) { animation-delay: 3200ms; }
    :global([data-live]) :global(.cursor) { animation: study-iso-blink 1000ms steps(1, end) infinite; }
    :global([data-live]) :global(.lift) { animation: study-iso-lift 2400ms cubic-bezier(0.65, 0, 0.35, 1) infinite; }
    :global([data-live]) :global(.flag) { animation: study-iso-wave 1600ms cubic-bezier(0.37, 0, 0.63, 1) infinite alternate; transform-box: fill-box; transform-origin: 0 100%; }
  }
  @keyframes -global-study-iso-tick { 0% { scale: 1 1; } 25% { scale: 0.55 1; } 50% { scale: -1 1; } 75% { scale: -0.55 1; } }
  @keyframes -global-study-iso-sweep { 0%, 100% { rotate: 0deg; } 30% { rotate: -14deg; } 60% { rotate: 8deg; } }
  @keyframes -global-study-iso-pop { 0% { opacity: 0; scale: 0.4; } 8%, 70% { opacity: 1; scale: 1; } 80%, 100% { opacity: 0; scale: 0.9; } }
  @keyframes -global-study-iso-blink { 0%, 49% { opacity: 1; } 50%, 100% { opacity: 0; } }
  @keyframes -global-study-iso-lift { 0%, 100% { translate: 0 0; } 45%, 55% { translate: 0 -8px; } }
  @keyframes -global-study-iso-wave { from { rotate: -6deg; } to { rotate: 5deg; } }
</style>
