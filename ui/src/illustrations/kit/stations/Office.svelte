<!--
  Station 5, your desk (Waiting on you): a corner office on its own floor.
  The pneumatic tube drops the finished case into the tray on your desk. The desk lamp comes on, and you lean in to read.
  The desk front shows the three answers as big buttons: Watch (an eye), Reject (a cross, the one red) and Not now (a clock).
  A window, a wall clock, a shelf of binders, a rug and a plant make it a real room.
  Moving parts (data-k): lampOn (the light of the lamp), b-watch, b-reject, b-later (the press of each button), and
  the you-* hooks of the operator.
  Props: layer ('back' draws everything; this station has no front layer).
-->
<script lang="ts">
  import OfficeDesk from '../things/OfficeDesk.svelte';
  import Prism from '../Prism.svelte';
  import Box from '../Box.svelte';
  import Person from '../Person.svelte';
  import { cast } from '../cast';
  import { P, pts, at, rect, LEFT, RIGHT, TOP } from '../iso';
  let { layer = 'back' }: { layer?: 'back' | 'front' } = $props();
  const uid = $props.id();
  const F = 110, H = 96;
</script>

{#if layer === 'back'}
  <defs>
    <linearGradient id="{uid}-glass" x1="0" y1="0" x2="1" y2="1"><stop offset="0" class="sl1" /><stop offset="1" class="sl2" /></linearGradient>
    <radialGradient id="{uid}-pot" cx="0.3" cy="0.3" r="0.9"><stop offset="0" class="pl1" /><stop offset="1" class="pl3" /></radialGradient>
  </defs>
  <Prism shape={rect(-F, -F, 2 * F, 2 * F)} z={-14} h={14} ramp="sl" top="flr" band={6} bandClass="sl1" />
  <!-- Two walls, with their cut tops. -->
  <polygon class="sl1" points={pts(P(-F, -F, 0), P(-F, F, 0), P(-F, F, H), P(-F, -F, H))} />
  <polygon class="sa1" points={pts(P(-F, -F, 0), P(F, -F, 0), P(F, -F, H), P(-F, -F, H))} />
  <polygon class="sl2" points={pts(P(-F - 8, -F - 8, H), P(-F - 8, F, H), P(-F, F, H), P(-F, -F, H))} />
  <polygon class="sa2" points={pts(P(-F - 8, -F - 8, H), P(F, -F - 8, H), P(F, -F, H), P(-F, -F, H))} />
  <polygon class="sl3" points={pts(P(-F, F, H), P(-F - 8, F, H), P(-F - 8, F, -14), P(-F, F, -14))} />
  <polygon class="sa3" points={pts(P(F, -F, H), P(F, -F - 8, H), P(F, -F - 8, -14), P(F, -F, -14))} />
  <polygon class="sl2" points={pts(P(-F, -F, 0), P(-F, F, 0), P(-F, F, 5), P(-F, -F, 5))} />
  <polygon class="sa2" points={pts(P(-F, -F, 0), P(F, -F, 0), P(F, -F, 5), P(-F, -F, 5))} />
  <polyline class="ks" stroke-width="1" opacity="0.12" points={pts(P(-F, -F, 0), P(-F, -F, H))} />

  <!-- The left wall: a window and a shelf of binders. -->
  <g transform={RIGHT(-F, F, 78)}>
    <rect class="ppr" x="118" y="4" width="62" height="46" rx="2" />
    <rect x="122" y="8" width="54" height="38" fill="url(#{uid}-glass)" />
    <path class="ppr ln" stroke-width="3" d="M149 8 V46 M122 27 H176" />
    <path class="lit ln" stroke-width="2" opacity="0.7" d="M126 22 l8 -8 M128 38 l18 -18" />
    <rect class="sl3" x="24" y="40" width="64" height="4" rx="1" />
    {#each [[28, 'pl2', 22], [35, 'sg2', 20], [42, 'sa2', 25], [49, 'sl3', 18], [56, 'pl3', 23]] as [u, c, hh] (u)}
      <rect class={c as string} x={u as number} y={40 - (hh as number)} width="6" height={hh as number} rx="1" />
    {/each}
    <path class="sa3" d="M66 40 l10 -15 l4 2 l-9 13z" />
  </g>

  <!-- The back wall: a framed chart and a clock. -->
  <g transform={LEFT(-F, -F, 80)}>
    <rect class="ppr" x="22" y="8" width="44" height="32" rx="2" />
    <rect class="sl1" x="26" y="12" width="36" height="24" />
    <path class="sg2 ln" stroke-width="2" d="M29 31 l7 -7 l6 4 l8 -10 l8 5" />
    <circle class="sa3" cx="122" cy="22" r="13" />
    <circle class="ppr" cx="122" cy="22" r="10.6" />
    <path class="ink ln" stroke-width="1.8" d="M122 22 V14 M122 22 l5 3" />
    <circle class="ink" cx="122" cy="22" r="1.4" />
  </g>

  <!-- A plant near the back wall. -->
  <g transform="translate({at(84, -86, 0)})">
    <ellipse class="shd" opacity="0.15" cx="9" cy="2" rx="15" ry="5" />
    <path d="M-12 0 v-20 h24 v20 a12 6 0 0 1 -24 0z" fill="url(#{uid}-pot)" />
    <ellipse class="pl3" cx="0" cy="-20" rx="12" ry="6" />
    <path class="sg3" d="M0 -22 c-17 -6 -22 -26 -13 -37 c9 9 13 22 13 37z" />
    <path class="sg2" d="M1 -22 c2 -20 13 -32 26 -34 c0 17 -11 30 -26 34z" />
    <path class="sg2" d="M-1 -22 c-4 -22 0 -41 9 -50 c4 15 2 37 -9 50z" />
  </g>

  <!-- The rug. -->
  <g transform={TOP(-80, -70, 0)}><rect class="pl1" width="150" height="140" rx="16" /><rect class="pl2 ln" x="9" y="9" width="132" height="122" rx="11" stroke-width="1.4" stroke-dasharray="3 4" opacity="0.7" /></g>

  <!-- The chair and you, behind the desk. -->
  <Box x={-62} y={-80} z={12} w={34} d={7} h={40} ramp="pl" shadow={0} />
  <Person k="you" {...cast.you} mood2="wonder" x={P(-46, -50)[0]} y={P(-46, -50)[1] + 22} scale={0.6} dir={-1}
    armN={[6, -86, 26, -80]} armF={[16, -88, 34, -84]} />

<g transform="translate({at(-26, -1, 0)})"><OfficeDesk /></g>
  
{/if}
