<!--
  Layered 2.5D, scene a: a coin is listed and passes the safety checkpoint, told in depth. Cut-paper planes stack
  from the hazy market skyline at the back to leaves at the front, each casting a soft shadow on the one behind. The
  road brings the coin forward through three moments: small and new in the distance (sparkles), inside the
  checkpoint arch under its scanning light, and close up at the front with its green tick.
-->
<script lang="ts">
  import { star } from '../../kit/shapes';
  import Illo from '../Illo.svelte';
  import LayerDefs from './LayerDefs.svelte';
  import LayerFigure from './LayerFigure.svelte';
  const spark = 'M0 -7 C0.8 -1.4 1.4 -0.8 7 0 C1.4 0.8 0.8 1.4 0 7 C-0.8 1.4 -1.4 0.8 -7 0 C-1.4 -0.8 -0.8 -1.4 0 -7Z';
</script>

{#snippet coin(uid: string, x: number, y: number, r: number)}
  <g transform="translate({x} {y})">
    <circle class="sa3" cx={r * 0.14} cy={r * 0.04} {r} />
    <circle fill="url(#{uid}-g-sa)" {r} />
    <circle class="sa3 ln" r={r * 0.72} stroke-width={r * 0.07} opacity="0.5" />
    <path class="sa3" d={star(r * 0.4)} />
    <path class="lit ln" stroke-width={r * 0.08} opacity="0.85" d="M{-r * 0.78} {-r * 0.22} A{r * 0.82} {r * 0.82} 0 0 1 {-r * 0.24} {-r * 0.78}" />
  </g>
{/snippet}

<Illo kind="layer">
  {#snippet children(uid)}
    <LayerDefs {uid} />
    <rect width="480" height="320" fill="url(#{uid}-sky)" />
    <circle class="sun" cx="112" cy="64" r="130" fill="url(#{uid}-sun)" />

    <!-- far: the market skyline, hazy -->
    <g class="far" filter="url(#{uid}-soft)" opacity="0.9">
      <path class="sl1" d="M0 196 V128 h26 v-20 a14 14 0 0 1 28 0 v20 h18 V86 a20 20 0 0 1 40 0 V140 h22 v-30 h34 v40 h30 V100 a26 26 0 0 1 52 0 v40 h26 v-26 h30 v26 h24 V92 a18 18 0 0 1 36 0 v48 h28 v-22 h36 V196Z" />
      <path class="sl2" opacity="0.35" d="M0 200 V168 h20 v-14 a10 10 0 0 1 20 0 v14 h40 v-30 h24 v30 h46 v-18 a14 14 0 0 1 28 0 v18 h52 v-26 h30 v26 h44 v-14 a12 12 0 0 1 24 0 v14 h50 v-22 h26 v22 h56 V200Z" />
    </g>
    <g class="mid1" filter="url(#{uid}-soft)">
      <path fill="url(#{uid}-g-sg)" d="M0 212 C80 180 170 186 250 200 C330 214 400 196 480 186 V320 H0Z" />
    </g>

    <!-- the road, coming forward -->
    <g class="mid2" filter="url(#{uid}-soft)">
      <path class="flr" d="M18 178 C110 168 190 186 246 222 C290 250 316 290 326 320 H470 C450 280 400 236 320 204 C240 172 140 160 40 168Z" />
      <path class="lit ln" stroke-width="2" opacity="0.8" d="M40 168 C140 160 240 172 320 204 C400 236 450 280 470 320" />
      <path class="ppr ln" stroke-width="3" stroke-dasharray="10 12" opacity="0.9" d="M30 173 C126 166 214 180 284 214 C352 248 384 286 398 320" />
    </g>

    <!-- the new coin, far away -->
    <g class="mid2">
      <ellipse class="shd" opacity="0.18" cx="84" cy="172" rx="11" ry="2.6" />
      {@render coin(uid, 82, 160, 11)}
      <path class="sa2" d={spark} transform="translate(64 142) scale(0.8)" />
      <path class="lit" d={spark} transform="translate(102 140) scale(0.6)" />
    </g>

    <!-- the checkpoint arch -->
    <g class="mid3" filter="url(#{uid}-soft)">
      <path class="beam" d="M248 140 L300 140 L318 248 L230 248Z" fill="url(#{uid}-beam)" />
      <path fill="url(#{uid}-g-pl)" fill-rule="evenodd" d="M214 250 V150 a60 60 0 0 1 120 0 V250 H306 V156 a32 32 0 0 0 -64 0 V250Z" />
      <path class="pl3" opacity="0.5" d="M306 250 V156 a32 32 0 0 0 -8 -21 a44 44 0 0 1 14 30 V250Z" />
      <path class="pl1 ln" stroke-width="2" opacity="0.8" d="M220 246 V150 a54 54 0 0 1 60 -53.6" />
      <g transform="translate(274 98)">
        <path class="ppr" d="M0 -14 l13 4 v8 c0 8 -6 12 -13 15 c-7 -3 -13 -7 -13 -15 v-8z" />
        <path class="sg3 ln" stroke-width="2.6" d="M-5 0 l4 4 l7 -8" />
      </g>
      <circle class="sg2" cx="228" cy="186" r="3.4" /><circle class="sg1" cx="228" cy="186" r="7" opacity="0.4" />
    </g>
    <g class="mid3">
      <ellipse class="shd" opacity="0.2" cx="276" cy="246" rx="18" ry="3.6" />
      {@render coin(uid, 274, 226, 19)}
      <path class="sg1 ln" stroke-width="2" opacity="0.9" d="M244 214 H304" />
    </g>

    <!-- the inspector -->
    <g class="mid3" filter="url(#{uid}-soft)">
      <LayerFigure {uid} x={180} y={262} scale={0.92} body="sg" skin="sk2" hair="ink" cut="bun" armN={[0, -44, 12, -50]} armF={[16, -46, 18, -52]}>
        {#snippet hold()}
          <g transform="rotate(8 18 -50)"><rect class="sa3" x="10" y="-64" width="18" height="24" rx="2" /><rect class="ppr" x="12" y="-60" width="14" height="18" rx="1" />
            <path class="sg3 ln" stroke-width="2" d="M15 -50 l3 3 l5 -6" /><rect class="ink" x="15" y="-66" width="8" height="4" rx="1.6" /></g>
        {/snippet}
      </LayerFigure>
    </g>

    <!-- the passed coin, close up -->
    <g class="near" filter="url(#{uid}-soft)">
      {@render coin(uid, 392, 250, 36)}
      <g transform="translate(424 206)">
        <circle class="sg2" r="16" />
        <path class="ppr ln" stroke-width="4" d="M-7 0.6 l4.6 4.6 l9.4 -9.6" />
      </g>
    </g>

    <!-- the front leaves -->
    <g class="front" filter="url(#{uid}-soft)">
      <path class="sg3" d="M-10 330 C0 280 30 252 70 244 C62 282 36 312 -10 330Z" />
      <path fill="url(#{uid}-d-sg)" d="M10 330 C40 300 90 292 130 300 C104 322 64 334 10 330Z" />
      <path class="sg3" d="M490 300 C470 288 446 288 424 300 C446 316 470 316 490 300Z" opacity="0.9" />
    </g>
    <g class="motes">
      {#each [[150, 110, 2], [196, 84, 1.6], [340, 70, 2.2], [380, 120, 1.4], [440, 90, 1.8], [60, 100, 1.4]] as [cx, cy, r] (`${cx}`)}<circle class="lit" {cx} {cy} {r} opacity="0.85" />{/each}
    </g>
  {/snippet}
</Illo>
