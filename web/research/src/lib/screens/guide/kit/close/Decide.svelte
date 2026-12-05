<!--
  Close-up 3, your call (Waiting on you): front-on at your desk, the same room as the office on the floor plan, framed
  close. The case lies open in front of you; three big buttons sit on the desk's front, Watch (an eye), Reject (a
  cross, the one red) and Not now (a clock). Your hand hovers over each in turn, then presses Watch, which lights.
  Drawn in a 480 x 320 space, decorative. Moving parts (data-k): v3y-up, v3y-fore (your arm), v3-watch, v3-reject,
  v3-later (each button's dome), v3-glow, and your v3y-* hooks.
-->
<script lang="ts">
  import Person from '../Person.svelte';
  import Arm from '../Arm.svelte';
  import Coin from '../Coin.svelte';
  import { cast } from '../cast';
  import { YOU, BUTTONS, HOVER, ik } from './rig';
  const [a1, a2] = ik(YOU, BUTTONS.watch[0], BUTTONS.watch[1] - HOVER);
  const uid = $props.id();
  const buttons = [
    { k: 'v3-watch', at: BUTTONS.watch, r: 'sl' },
    { k: 'v3-reject', at: BUTTONS.reject, r: 'rd' },
    { k: 'v3-later', at: BUTTONS.later, r: 'sa' },
  ];
</script>

<defs>
  <linearGradient id="{uid}-sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sl1" /><stop offset="1" class="sa1" /></linearGradient>
  <linearGradient id="{uid}-beam" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sa1" stop-opacity="0.85" /><stop offset="1" class="sa1" stop-opacity="0" /></linearGradient>
  <radialGradient id="{uid}-glow"><stop offset="0.5" class="sl1" stop-opacity="0.95" /><stop offset="1" class="sl1" stop-opacity="0" /></radialGradient>
</defs>
<path class="gnd" d="M24 160 C20 74 110 22 236 22 C362 22 458 70 458 158 C458 246 380 306 240 306 C102 306 28 248 24 160Z" />
<!-- the window and the wall clock -->
<rect class="ppr" x="46" y="40" width="108" height="90" rx="8" />
<rect x="54" y="48" width="92" height="74" rx="4" fill="url(#{uid}-sky)" />
<circle class="sa2" cx="118" cy="74" r="10" />
<path class="ppr" opacity="0.9" d="M60 110 c4 -10 18 -12 24 -4 c4 -6 16 -4 16 6z" />
<rect class="ppr" x="98" y="48" width="4" height="74" />
<rect class="sa2" x="40" y="128" width="120" height="8" rx="4" />
<circle class="sa3" cx="398" cy="66" r="21" /><circle class="ppr" cx="398" cy="66" r="17.4" />
<path class="ink ln" stroke-width="2.4" d="M398 66 V54 M398 66 l7 4" /><circle class="ink" cx="398" cy="66" r="2" />
<!-- the chair, then you -->
<rect class="pl3" x="178" y="104" width="90" height="128" rx="20" />
<rect class="pl2" x="185" y="111" width="76" height="116" rx="16" />
<Person k="v3y" {...cast.you} mood="calm" mood2="smile" x={236} y={376} scale={1.5} dir={1} hideN
  armF={[24, -90, 36, -82]} />
<!-- the lamp -->
<path d="M404 138 L452 232 L362 232Z" fill="url(#{uid}-beam)" opacity="0.6" />
<path class="ink ln" stroke-width="4.4" d="M440 234 L448 184 L416 152" />
<path class="pl2" d="M394 148 l26 -8 l8 24 l-34 10z" transform="rotate(14 408 152)" />
<ellipse class="sa1" cx="404" cy="168" rx="16" ry="4.4" transform="rotate(18 404 168)" />
<!-- the desk -->
<rect class="sa2" x="14" y="230" width="452" height="18" rx="5" />
<rect class="sa1" x="18" y="230" width="444" height="4" rx="2" opacity="0.85" />
<rect class="sa3" x="26" y="248" width="428" height="90" />
<rect class="shd" opacity="0.16" x="26" y="248" width="428" height="6" />
<rect class="sa2" opacity="0.55" x="140" y="262" width="184" height="38" rx="19" />
<!-- the case, open, and a mug -->
<g transform="rotate(-4 92 218)">
  <path class="pl3" d="M44 230 l8 -26 h84 l8 26z" />
  <path class="ppr" d="M56 227 l7 -20 h62 l5 20z" />
  <path class="sl2 ln" stroke-width="1.8" d="M68 213 h32 M66 219 h26" />
  <g transform="translate(116 216)"><Coin r={8} view="face" /></g>
</g>
<path class="ppr" d="M352 230 v-22 h20 v22 a3 3 0 0 1 -3 3 h-14 a3 3 0 0 1 -3 -3z" />
<path class="ppr ln" stroke-width="3" d="M372 214 c8 0 8 10 0 10" />
<path class="sa3 ln" stroke-width="1.6" opacity="0.7" d="M358 202 c-2 -4 2 -6 0 -10 M366 202 c-2 -4 2 -6 0 -10" />
<!-- the three answers -->
<circle data-k="v3-glow" cx={BUTTONS.watch[0]} cy={BUTTONS.watch[1] - 8} r="40" fill="url(#{uid}-glow)" opacity="0" style="transform-box: fill-box; transform-origin: center" />
{#each buttons as b (b.k)}
  <g transform="translate({b.at[0]} {b.at[1]})">
    <ellipse class="shd" opacity="0.22" cx="2" cy="1" rx="25" ry="6" />
    <rect class="{b.r}3" x="-23" y="-8" width="46" height="9" rx="4" />
    <g data-k={b.k} style="transform-box: view-box; transform-origin: 0px 0px">
      <path class="{b.r}3" d="M-19 -6 a19 17 0 0 1 38 0z" />
      <path class="{b.r}{b.r === 'sa' ? 1 : 2}" d="M-17 -7 a17 15 0 0 1 34 0z" />
      <path class="lit" opacity="0.45" d="M-12 -14 a14 10 0 0 1 12 -6 a15 12 0 0 0 -12 6z" />
      {#if b.r === 'sl'}<path class="ppr" d="M-9 -12 c4.6 -6.4 13.4 -6.4 18 0 c-4.6 6.4 -13.4 6.4 -18 0z" /><circle class="sl3" cy="-12" r="3.4" />
      {:else if b.r === 'rd'}<path class="ppr ln" stroke-width="3.4" d="M-5 -17 l10 10 M5 -17 l-10 10" />
      {:else}<circle class="sa3 ln" cy="-12" r="7" stroke-width="2.2" /><path class="sa3 ln" stroke-width="2.2" d="M0 -16 V-12 l3 2" />{/if}
    </g>
  </g>
{/each}
<!-- your arm, reaching over the desk's edge -->
<Arm k="v3y" x={YOU.sx} y={YOU.sy} {a1} {a2} l1={YOU.l1} l2={YOU.l2} w={13} tone="sa" skin="sk2" />
