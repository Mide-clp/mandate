<!--
  Layered 2.5D, scene b: the deep dive as a lamplit study. The archive shelves sit hazy at the back; under the
  pendant lamp the coin hangs over the round table in its pool of light; the social listener (binoculars, chatter
  drifting up) and the project reader (laptop) work the far side, the market reader (magnifier, chart) and the
  on-chain tracer (linked blocks) the near side, and the devil's advocate leans into the frame from the front,
  finger up, to object.
  live: the motion sample. Depth motion: the planes drift at their own rates (the nearer, the further), the lamp
  light breathes, motes rise through the beam, the coin turns slowly; all still under reduced motion.
-->
<script lang="ts">
  import Illo from '../Illo.svelte';
  import LayerDefs from './LayerDefs.svelte';
  import LayerFigure from './LayerFigure.svelte';
  let { live = false }: { live?: boolean } = $props();
</script>

<Illo kind="layer" {live}>
  {#snippet children(uid)}
    <LayerDefs {uid} />
    <defs>
      <linearGradient id="{uid}-wall" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sl1" /><stop offset="1" class="gnd" /></linearGradient>
    </defs>
    <rect width="480" height="320" fill="url(#{uid}-wall)" />
    <g class="breathe"><circle class="sun" cx="240" cy="96" r="150" fill="url(#{uid}-warm)" /></g>

    <!-- far: archive shelves -->
    <g class="far" filter="url(#{uid}-soft)">
      {#each [[-8, 40], [384, 40]] as [sx, sy] (sx)}
        <rect class="sl1" x={sx} y={sy} width="104" height="200" rx="8" />
        {#each [0, 1, 2, 3] as row (row)}
          <rect class="sl2" opacity="0.35" x={sx + 8} y={sy + 46 + row * 44} width="88" height="4" rx="2" />
          {#each [0, 1, 2, 3, 4, 5, 6] as b (b)}
            <rect class={['pl1', 'sa1', 'sg1', 'sl2', 'ppr', 'pl1', 'sa1'][(b + row) % 7]} opacity="0.85" x={sx + 12 + b * 12} y={sy + 16 + row * 44 + (b % 3) * 3} width="9" height={30 - (b % 3) * 3} rx="1.6" />
          {/each}
        {/each}
      {/each}
    </g>

    <!-- chatter drifting up from the social listener -->
    <g class="far">
      <g transform="translate(132 58)" filter="url(#{uid}-lift)"><path class="sl1" d="M-16 -11 h32 a7 7 0 0 1 7 7 v9 a7 7 0 0 1 -7 7 h-20 l-8 7 v-7 h-4 a7 7 0 0 1 -7 -7 v-9 a7 7 0 0 1 7 -7z" /><path class="sl3 ln" stroke-width="2.2" d="M-9 -3 h18 M-9 3 h10" /></g>
      <g transform="translate(176 30)" filter="url(#{uid}-lift)"><path class="sg1" d="M-13 -10 h26 a6 6 0 0 1 6 6 v8 a6 6 0 0 1 -6 6 h-5 v6 l-7 -6 h-14 a6 6 0 0 1 -6 -6 v-8 a6 6 0 0 1 6 -6z" /><path class="sg3" d="M0 4.4 c-5 -3.4 -7 -5.4 -7 -7.6 c0 -2 1.6 -3.2 3.4 -3.2 c1.4 0 2.6 0.8 3.6 2 c1 -1.2 2.2 -2 3.6 -2 c1.8 0 3.4 1.2 3.4 3.2 c0 2.2 -2 4.2 -7 7.6z" /></g>
    </g>

    <!-- the pendant lamp and its light -->
    <path class="ink ln" stroke-width="1.6" d="M240 -4 V30" />
    <g class="breathe"><path class="beam" d="M222 44 L258 44 L352 230 L128 230Z" fill="url(#{uid}-beam)" /></g>
    <g filter="url(#{uid}-lift)">
      <path fill="url(#{uid}-d-sa)" d="M216 48 C216 34 226 28 240 28 C254 28 264 34 264 48Z" />
      <ellipse class="lit" cx="240" cy="48" rx="20" ry="3.4" />
    </g>

    <!-- mid: the far side of the table -->
    <g class="mid1" filter="url(#{uid}-soft)">
      <LayerFigure {uid} x={172} y={214} scale={0.86} body="pl" skin="sk3" hair="ink" cut="curly" armN={[-2, -66, 8, -84]} armF={[16, -64, 18, -86]}>
        {#snippet hold()}
          <g transform="rotate(-28 14 -88)"><rect class="ink" x="6" y="-96" width="12" height="8" rx="3" /><rect class="ink" x="6" y="-87" width="12" height="8" rx="3" /><rect class="sl3" x="16" y="-97" width="6" height="10" rx="2" /><rect class="sl3" x="16" y="-87" width="6" height="10" rx="2" /></g>
        {/snippet}
      </LayerFigure>
      <LayerFigure {uid} x={310} y={214} dir={-1} scale={0.86} body="sl" skin="sk1" hair="pl3" cut="bun" armN={[8, -40, 20, -30]} armF={[18, -42, 28, -32]} />
    </g>
    <g class="mid1" filter="url(#{uid}-soft)">
      <path fill="url(#{uid}-d-sa)" d="M100 214 a140 26 0 0 0 280 0 v14 a140 26 0 0 1 -280 0z" />
      <ellipse fill="url(#{uid}-g-sa)" cx="240" cy="214" rx="140" ry="26" />
      <ellipse class="sa1" cx="240" cy="210" rx="96" ry="14" opacity="0.6" />
      <path fill="url(#{uid}-g-sl)" d="M282 210 l4 -30 h40 l-2 30z" />
      <circle class="sa2" cx="304" cy="196" r="5" />
      <rect class="sl3" x="276" y="208" width="54" height="4" rx="2" />
      <g transform="translate(150 214) rotate(-8)"><rect class="ppr" x="-16" y="-6" width="32" height="13" rx="1.4" /><path class="sl3 ln" stroke-width="1.4" d="M-12 3 l6 -4 l5 2 l7 -6 l6 3" /></g>
    </g>

    <!-- the coin, hanging in the light -->
    <g class="mid2 coin">
      <ellipse class="shd" opacity="0.18" cx="242" cy="212" rx="26" ry="5" />
      <g class="turn">
        <circle class="sa3" cx="244" cy="152" r="30" />
        <circle fill="url(#{uid}-g-sa)" cx="240" cy="151" r="30" />
        <circle class="sa3 ln" cx="240" cy="151" r="21" stroke-width="2.2" opacity="0.5" />
        <path class="sa3" d="M240 138 L249 151 L240 164 L231 151Z" />
        <path class="lit ln" stroke-width="2.6" opacity="0.9" d="M216 144 A25 25 0 0 1 233 127" />
      </g>
    </g>

    <!-- near side of the table -->
    <g class="mid2" filter="url(#{uid}-soft)">
      <LayerFigure {uid} x={92} y={306} scale={1.16} body="sa" skin="sk1" hair="sa3" cut="long" armN={[6, -60, 22, -74]} armF={[16, -48, 30, -50]}>
        {#snippet hold()}
          <g class="lens">
            <path class="ink ln" stroke-width="4" d="M22 -74 L30 -84" />
            <circle class="sl1" cx="37" cy="-92" r="11" opacity="0.7" />
            <circle class="sl3 ln" cx="37" cy="-92" r="11" stroke-width="3.6" />
            <path class="lit ln" stroke-width="2" d="M31 -95 a7 7 0 0 1 5 -5" />
          </g>
        {/snippet}
      </LayerFigure>
      <LayerFigure {uid} x={372} y={306} dir={-1} scale={1.16} body="sg" skin="sk2" hair="ink" cut="cap" armN={[14, -62, 26, -78]} armF={[22, -60, 32, -78]} />
      <g transform="translate(336 214)">
        {#each [[0, 0, 'sg'], [18, 0, 'sg'], [9, -17, 'sa']] as [bx, by, t] (`${bx}${by}`)}
          <rect fill="url(#{uid}-g-{t})" x={(bx as number) - 8} y={(by as number) - 16} width="16" height="16" rx="2" />
          <path class="{t}3" d="M{(bx as number) + 8} {(by as number) - 16} l4 -4 v16 l-4 4z" />
          <path class="{t}1" d="M{(bx as number) - 8} {(by as number) - 16} l4 -4 h16 l-4 4z" />
        {/each}
        <rect class="sg3 ln" x="5" y="-10" width="8" height="5" rx="2.5" stroke-width="1.6" />
      </g>
    </g>

    <g class="mid2" filter="url(#{uid}-soft)">
      <path fill="url(#{uid}-d-sl)" d="M-10 296 C110 284 360 284 490 296 V330 H-10Z" />
      <path class="sl1 ln" stroke-width="2" opacity="0.7" d="M-10 296 C110 284 360 284 490 296" />
    </g>
    <!-- near: the devil's advocate leans in -->
    <g class="near" filter="url(#{uid}-soft)">
      <LayerFigure {uid} x={452} y={340} dir={-1} scale={1.5} body="rd" skin="sk2" hair="ink" cut="crop" horns armF={[26, -70, 28, -96]} />
      <rect class="sk2" x="406" y="186" width="5" height="12" rx="2.5" />
      <g transform="translate(396 136)">
        <path class="rd1" d="M-20 -16 h40 a9 9 0 0 1 9 9 v14 a9 9 0 0 1 -9 9 h-12 l4 11 l-16 -11 h-16 a9 9 0 0 1 -9 -9 v-14 a9 9 0 0 1 9 -9z" />
        <path class="rd3 ln" stroke-width="3.2" d="M-9 -5 c0 -5 9 -5 9 0 c0 3.8 -4.5 3.8 -4.5 7.8 M-4.5 11 v0.1 M9 -7 v9 M9 11 v0.1" />
      </g>
    </g>
    <g class="motes">
      {#each [[200, 120, 2], [226, 176, 1.6], [262, 104, 2.2], [286, 160, 1.4], [246, 196, 1.8], [214, 84, 1.4]] as [cx, cy, r], i (`${cx}`)}<circle class="lit mote m{i % 3}" {cx} {cy} {r} opacity="0.9" />{/each}
    </g>
  {/snippet}
</Illo>

<style>
  @media (prefers-reduced-motion: no-preference) {
    :global([data-live] .far) { animation: study-layer-drift 7000ms cubic-bezier(0.45, 0, 0.55, 1) infinite alternate; --d: 3px; }
    :global([data-live] .mid1) { animation: study-layer-drift 7000ms cubic-bezier(0.45, 0, 0.55, 1) infinite alternate; --d: 6px; }
    :global([data-live] .mid2) { animation: study-layer-drift 7000ms cubic-bezier(0.45, 0, 0.55, 1) infinite alternate; --d: 10px; }
    :global([data-live] .near) { animation: study-layer-drift 7000ms cubic-bezier(0.45, 0, 0.55, 1) infinite alternate; --d: 16px; }
    :global([data-live] .breathe) { animation: study-layer-breathe 5000ms cubic-bezier(0.45, 0, 0.55, 1) infinite alternate; }
    :global([data-live] .turn) { animation: study-layer-turn 7000ms cubic-bezier(0.45, 0, 0.55, 1) infinite; transform-box: fill-box; transform-origin: center; }
    :global([data-live] .mote) { animation: study-layer-rise 6000ms linear infinite; }
    :global([data-live] .mote.m1) { animation-delay: -2000ms; }
    :global([data-live] .mote.m2) { animation-delay: -4000ms; }
  }
  @keyframes -global-study-layer-drift { from { translate: calc(var(--d) * -1) 0; } to { translate: var(--d) 0; } }
  @keyframes -global-study-layer-breathe { from { opacity: 0.55; } to { opacity: 1; } }
  @keyframes -global-study-layer-turn { 0%, 30% { scale: 1 1; } 45% { scale: 0.08 1; } 60%, 100% { scale: 1 1; } }
  @keyframes -global-study-layer-rise { 0% { translate: 0 10px; opacity: 0; } 20% { opacity: 0.9; } 80% { opacity: 0.9; } 100% { translate: 4px -40px; opacity: 0; } }
</style>
