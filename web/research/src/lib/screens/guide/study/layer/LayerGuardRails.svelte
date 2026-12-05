<!--
  Layered 2.5D, scene d: the guard rails. On the back wall the daily budget is a big dial (today's sun at its hub,
  the needle short of the red), with the day's coins stacked under it; in the middle plane the AI switch board (one
  on, one off) and the stop button glowing on its striped pedestal, the operator beside it; the rail itself runs
  across the near plane, in front of everything.
-->
<script lang="ts">
  import Illo from '../Illo.svelte';
  import LayerDefs from './LayerDefs.svelte';
  import LayerFigure from './LayerFigure.svelte';
  const spark = 'M0 -9 C1 -2 2 -1 9 0 C2 1 1 2 0 9 C-1 2 -2 1 -9 0 C-2 -1 -1 -2 0 -9Z';
  const arc = (r: number, a0: number, a1: number) => {
    const p = (a: number) => `${(150 + r * Math.cos((a * Math.PI) / 180)).toFixed(2)} ${(130 - r * Math.sin((a * Math.PI) / 180)).toFixed(2)}`;
    return `M${p(a0)} A${r} ${r} 0 0 1 ${p(a1)}`;
  };
</script>

<Illo kind="layer">
  {#snippet children(uid)}
    <LayerDefs {uid} />
    <defs>
      <linearGradient id="{uid}-wall" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sl1" /><stop offset="1" class="gnd" /></linearGradient>
      <pattern id="{uid}-hz" width="14" height="14" patternUnits="userSpaceOnUse" patternTransform="rotate(40)"><rect class="sa2" width="14" height="14" /><rect class="ink" width="7" height="14" /></pattern>
      <radialGradient id="{uid}-halo"><stop offset="0" class="rd1" stop-opacity="0.95" /><stop offset="1" class="rd1" stop-opacity="0" /></radialGradient>
    </defs>
    <rect width="480" height="320" fill="url(#{uid}-wall)" />
    <circle class="sun" cx="70" cy="40" r="140" fill="url(#{uid}-sun)" />

    <!-- far: the budget dial -->
    <g class="far" filter="url(#{uid}-soft)">
      <path fill="url(#{uid}-g-ppr)" d="M60 140 a90 90 0 0 1 180 0 v8 a6 6 0 0 1 -6 6 h-168 a6 6 0 0 1 -6 -6z" />
      <path class="sg2 ln" stroke-width="12" d={arc(70, 176, 100)} />
      <path class="sa2 ln" stroke-width="12" d={arc(70, 96, 40)} />
      <path class="rd2 ln" stroke-width="12" d={arc(70, 36, 4)} />
      {#each [170, 140, 110, 80, 50, 20] as a (a)}<path class="sl2 ln" stroke-width="2" d="M{150 + 52 * Math.cos((a * Math.PI) / 180)} {130 - 52 * Math.sin((a * Math.PI) / 180)} L{150 + 58 * Math.cos((a * Math.PI) / 180)} {130 - 58 * Math.sin((a * Math.PI) / 180)}" />{/each}
      <g transform="rotate(-24 150 130)"><path class="ink" d="M146 130 L150 74 L154 130Z" /></g>
      <circle class="sa2" cx="150" cy="130" r="13" /><circle class="sa1" cx="150" cy="130" r="7" />
      <path class="sa3 ln" stroke-width="2" d="M150 112 v3 M150 145 v3 M132 130 h3 M165 130 h3" />
    </g>
    <g class="far" filter="url(#{uid}-soft)"><rect fill="url(#{uid}-g-sa)" x="60" y="222" width="96" height="8" rx="4" /></g>
    <g class="far" filter="url(#{uid}-lift)">
      {#each [0, 1, 2, 3] as k (k)}<ellipse class="sa3" cx="92" cy={218 - k * 7} rx="18" ry="5" /><ellipse fill="url(#{uid}-g-sa)" cx="92" cy={215 - k * 7} rx="18" ry="5" />{/each}
      {#each [0, 1] as k (k)}<ellipse class="sa3" cx="122" cy={218 - k * 7} rx="18" ry="5" /><ellipse fill="url(#{uid}-g-sa)" cx="122" cy={215 - k * 7} rx="18" ry="5" />{/each}
    </g>

    <!-- mid: the AI switch board -->
    <g class="mid1" filter="url(#{uid}-soft)">
      <rect fill="url(#{uid}-g-ppr)" x="186" y="150" width="104" height="100" rx="12" />
      {#each [[212, true], [264, false]] as [cx, on] (cx)}
        <g transform="translate({cx} 0)">
          <circle class={on ? 'sg1' : 'gnd'} cy="172" r="13" />
          <path class={on ? 'sg3' : 'sl2'} d={spark} transform="translate(0 172)" />
          {#if !on}<path class="sl3 ln" stroke-width="2.4" d="M-8 180 L8 164" />{/if}
          <rect fill="url(#{uid}-d-{on ? 'sg' : 'sl'})" x="-14" y="194" width="28" height="46" rx="14" />
          <circle class="shd" opacity="0.25" cx="1.6" cy={on ? 211.6 : 225.6} r="11" />
          <circle fill="url(#{uid}-g-ppr)" cy={on ? 208 : 222} r="11" />
        </g>
      {/each}
    </g>

    <!-- mid: the stop button and the operator -->
    <g class="mid2">
      <circle cx="358" cy="170" r="70" fill="url(#{uid}-halo)" />
    </g>
    <g class="mid2" filter="url(#{uid}-soft)">
      <path fill="url(#{uid}-d-sl)" d="M324 200 h68 v84 a34 9 0 0 1 -68 0z" />
      <rect x="324" y="228" width="68" height="22" fill="url(#{uid}-hz)" />
      <rect class="shd" opacity="0.2" x="362" y="228" width="30" height="22" />
      <ellipse fill="url(#{uid}-g-sl)" cx="358" cy="200" rx="34" ry="9" />
      <ellipse class="ink" cx="358" cy="198" rx="25" ry="6" />
      <path class="sl1" opacity="0.5" d="M336 196 C330 146 386 140 382 196 C376 168 342 168 336 196z" />
      <path class="rd3" d="M337 196 v-10 a21 19 0 0 1 42 0 v10 a21 5 0 0 1 -42 0z" />
      <path fill="url(#{uid}-g-rd)" d="M337 186 a21 19 0 0 1 42 0 a21 5 0 0 1 -42 0z" />
      <ellipse class="lit" cx="349" cy="176" rx="7" ry="3.4" opacity="0.6" transform="rotate(-18 349 176)" />
      <LayerFigure {uid} x={440} y={300} dir={-1} scale={1.2} body="pl" skin="sk3" hair="ink" cut="crop" armN={[22, -76, 44, -84]} />
    </g>

    <!-- near: the rail -->
    <g class="near" filter="url(#{uid}-soft)">
      {#each [30, 140, 250, 360, 450] as px (px)}<rect fill="url(#{uid}-d-sl)" x={px} y="262" width="10" height="70" rx="4" />{/each}
      <rect fill="url(#{uid}-g-sl)" x="-10" y="256" width="500" height="14" rx="7" />
      <rect class="lit" x="0" y="258" width="480" height="3" rx="1.5" opacity="0.7" />
      <rect fill="url(#{uid}-d-sl)" x="-10" y="290" width="500" height="10" rx="5" />
    </g>
  {/snippet}
</Illo>
