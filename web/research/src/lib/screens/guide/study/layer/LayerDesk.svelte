<!--
  Layered 2.5D, scene c: waiting on you. A window wall at the back, the desk in the middle plane, a big leaf in the
  near plane. The case drops out of the tube through a shaft of light, its fall shown as fading echoes, and settles
  on the desk in front of you. The desk front holds the three answers as stacked paper discs: Watch (an eye),
  Reject (a cross, the one red), Not now (a clock).
-->
<script lang="ts">
  import Illo from '../Illo.svelte';
  import LayerDefs from './LayerDefs.svelte';
  import LayerFigure from './LayerFigure.svelte';
</script>

{#snippet folder(uid: string)}
  <path class="pl3" d="M-34 -14 a4 4 0 0 1 4 -4 h14 l5 5 h41 a4 4 0 0 1 4 4 v30 a4 4 0 0 1 -4 4 h-60 a4 4 0 0 1 -4 -4z" />
  <rect class="ppr" x="-28" y="-14" width="54" height="26" rx="2" transform="rotate(-4)" />
  <path fill="url(#{uid}-g-pl)" d="M-34 -6 a4 4 0 0 1 4 -4 h60 a4 4 0 0 1 4 4 v25 a4 4 0 0 1 -4 4 h-60 a4 4 0 0 1 -4 -4z" />
  <circle class="sa2" cx="0" cy="6" r="8" /><circle class="sa1 ln" cx="0" cy="6" r="5.4" stroke-width="1.4" />
{/snippet}

<Illo kind="layer">
  {#snippet children(uid)}
    <LayerDefs {uid} />
    <defs>
      <linearGradient id="{uid}-wall" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="gnd" /><stop offset="1" class="sa1" /></linearGradient>
    </defs>
    <rect width="480" height="320" fill="url(#{uid}-wall)" />

    <!-- far: the window -->
    <g class="far" filter="url(#{uid}-soft)">
      <rect class="ppr" x="44" y="30" width="176" height="132" rx="10" />
      <rect x="54" y="40" width="156" height="112" rx="6" fill="url(#{uid}-sky)" />
      <circle class="sun" cx="96" cy="78" r="60" fill="url(#{uid}-sun)" />
      <path class="ppr" opacity="0.85" d="M120 110 c4 -14 24 -16 30 -4 c6 -8 22 -4 22 8 c8 0 10 12 0 12 h-52 c-8 0 -8 -16 0 -16z" />
      <path class="sg1" d="M54 152 C90 130 130 132 160 140 C184 146 200 140 210 136 V152Z" />
      <rect class="ppr" x="130" y="40" width="5" height="112" />
      <rect class="sa2" x="36" y="158" width="192" height="10" rx="5" />
    </g>

    <!-- the tube and the falling case -->
    <g class="mid1" filter="url(#{uid}-soft)">
      <path fill="url(#{uid}-g-sl)" d="M300 -10 h40 v46 a10 10 0 0 1 -10 10 h-20 a10 10 0 0 1 -10 -10z" />
      <rect class="sl3" x="296" y="40" width="48" height="12" rx="6" />
      <ellipse class="ink" cx="320" cy="52" rx="20" ry="4" />
    </g>
    <path class="beam" d="M302 54 L338 54 L372 206 L252 206Z" fill="url(#{uid}-beam)" />
    <g transform="translate(318 92) rotate(-12)" opacity="0.18">{@render folder(uid)}</g>
    <g transform="translate(316 128) rotate(-9)" opacity="0.35">{@render folder(uid)}</g>

    <!-- you, behind the desk -->
    <g class="mid1" filter="url(#{uid}-soft)">
      <rect fill="url(#{uid}-d-pl)" x="128" y="124" width="84" height="100" rx="20" />
      <LayerFigure {uid} x={170} y={250} scale={1.12} body="sg" skin="sk2" hair="ink" cut="crop" armN={[18, -48, 12, -72]} armF={[24, -44, 40, -34]} />
    </g>

    <!-- the desk -->
    <g class="mid2" filter="url(#{uid}-soft)">
      <rect fill="url(#{uid}-d-sa)" x="40" y="224" width="400" height="110" />
      <rect fill="url(#{uid}-g-sa)" x="28" y="208" width="424" height="20" rx="6" />
      <rect class="lit" x="34" y="209" width="412" height="3" rx="1.5" opacity="0.7" />
      <ellipse class="shd" opacity="0.16" cx="312" cy="212" rx="40" ry="4" />
      <path class="ppr" d="M398 208 v-20 h20 v20z" /><path class="ppr ln" stroke-width="3" d="M418 192 c8 0 8 10 0 10" />
    </g>
    <g class="mid2" transform="translate(312 186) rotate(-4)" filter="url(#{uid}-soft)">{@render folder(uid)}</g>
    <g class="mid2">
      {#each [[160, 'sl'], [240, 'rd'], [320, 'sa']] as [bx, r] (bx)}
        <g transform="translate({bx} 272)" filter="url(#{uid}-lift)">
          <circle class="{r}3" r="26" />
          <circle fill="url(#{uid}-g-{r})" cy="-3" r="22" />
          <circle class="lit" cx="-7" cy="-11" r="6" opacity="0.4" />
          {#if r === 'sl'}<path class="ppr" d="M-12 -3 c6 -9 18 -9 24 0 c-6 9 -18 9 -24 0z" /><circle class="sl3" cy="-3" r="5" /><circle class="ppr" cx="1.6" cy="-4.6" r="1.4" />
          {:else if r === 'rd'}<path class="ppr ln" stroke-width="4.6" d="M-7 -10 l14 14 M7 -10 l-14 14" />
          {:else}<circle class="sa3 ln" cy="-3" r="10.5" stroke-width="3" /><path class="sa3 ln" stroke-width="3" d="M0 -9 V-3 l5 3.4" />{/if}
        </g>
      {/each}
    </g>

    <!-- near: a big leaf -->
    <g class="near" filter="url(#{uid}-soft)">
      <path fill="url(#{uid}-d-sg)" d="M-20 340 C-10 270 30 230 92 214 C80 268 40 316 -20 340Z" />
      <path class="sg1 ln" stroke-width="2" opacity="0.6" d="M-8 330 C20 290 50 252 86 220" />
      <path class="sg3" d="M500 330 C470 300 430 296 400 306 C428 330 466 338 500 330Z" />
    </g>
  {/snippet}
</Illo>
