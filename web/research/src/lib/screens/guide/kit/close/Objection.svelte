<!--
  Close-up 1, the objection (The deep dive): front-on at the evidence board, the same people as on the hub's floor,
  framed close. The devil's advocate reaches in with the red pen and strikes out the third claim, which gets a red
  cross; the wallet data researcher, whose claim it was, is caught by surprise; the first claim, checked against its
  source, holds up and gets its tick, and the market story researcher smiles. A "?!" bubble marks the objection.
  Drawn in a 480 x 320 space, decorative. Moving parts (data-k): v1-strike (dash), v1-x, v1-tick, v1-bub, v1d-up,
  v1d-fore, v1d-wrist (the pen arm), and the people's v1d-*, v1w-*, v1m-* hooks.
-->
<script lang="ts">
  import Person from '../Person.svelte';
  import Arm from '../Arm.svelte';
  import { cast } from '../cast';
  import { bubble } from '../shapes';
  import { DEVIL, STRIKE, ik } from './rig';
  const [a1, a2] = ik(DEVIL, ...STRIKE.rest);
  const pins = [[166, 54], [236, 48], [322, 114]];
</script>

<path class="gnd" d="M24 170 C18 80 108 24 236 24 C364 24 458 76 458 168 C458 252 380 306 240 306 C104 306 30 256 24 170Z" />
<!-- the evidence board -->
<rect class="shd" opacity="0.14" x="124" y="40" width="248" height="160" rx="10" />
<rect class="sa3" x="114" y="28" width="252" height="164" rx="10" />
<rect class="pl1" x="122" y="36" width="236" height="148" rx="6" />
<rect class="pl2" opacity="0.3" x="122" y="168" width="236" height="16" rx="6" />
<!-- claim A: holds up -->
<g transform="rotate(-3 166 78)">
  <rect class="shd" opacity="0.15" x="142" y="56" width="56" height="46" rx="3" />
  <rect class="ppr" x="138" y="52" width="56" height="46" rx="3" />
  <path class="sl1" d="M146 88 l9 -8 l7 4 l10 -12 l8 5 V92 H146z" />
  <path class="sl3 ln" stroke-width="2" d="M146 88 l9 -8 l7 4 l10 -12 l8 5" />
  <rect class="sa1" x="146" y="60" width="22" height="6" rx="3" />
</g>
<!-- claim B -->
<g transform="rotate(2 236 70)">
  <rect class="shd" opacity="0.15" x="212" y="50" width="54" height="46" rx="3" />
  <rect class="sa1" x="208" y="46" width="54" height="46" rx="3" />
  <path class="sa3 ln" stroke-width="2.4" d="M216 60 h36 M216 68 h28 M216 76 h32" />
  <path class="sg3" d="M236 88 c-5 -3.4 -7 -5.4 -7 -7.6 c0 -2 1.6 -3.2 3.4 -3.2 c1.4 0 2.6 0.8 3.6 2 c1 -1.2 2.2 -2 3.6 -2 c1.8 0 3.4 1.2 3.4 3.2 c0 2.2 -2 4.2 -7 7.6z" />
</g>
<!-- claim C: struck out -->
<g transform="rotate(-2 322 136)">
  <rect class="shd" opacity="0.15" x="296" y="116" width="60" height="48" rx="3" />
  <rect class="sl1" x="292" y="112" width="60" height="48" rx="3" />
  {#each [0, 1, 2] as i (i)}<rect class="sg2" x={300 + i * 15} y="134" width="11" height="11" rx="2" />{/each}
  <path class="sg3 ln" stroke-width="2" d="M311 139.5 h4 M326 139.5 h4" />
  <path class="sl3 ln" stroke-width="2" d="M300 122 h26" />
</g>
<!-- a fourth note, half hidden, to fill the board -->
<g transform="rotate(4 192 136)"><rect class="sg1" x="168" y="114" width="50" height="40" rx="3" /><path class="sg3 ln" stroke-width="2.2" d="M176 126 h30 M176 134 h22" /></g>
<path class="rd2 ln" stroke-width="1.4" opacity="0.9" d="M166 54 L236 48 L322 114 M166 54 L192 116" />
{#each [...pins, [192, 116]] as [cx, cy] (cx)}<circle class="rd2" {cx} {cy} r="3.4" /><circle class="rd1" cx={cx - 1} cy={cy - 1} r="1.2" />{/each}
<path data-k="v1-strike" class="rd2 ln" stroke-width="5" pathLength="1" stroke-dasharray="1" style="stroke-dashoffset: 0" d="M{STRIKE.from[0]} {STRIKE.from[1]} L{STRIKE.to[0]} {STRIKE.to[1]}" />
<g data-k="v1-x" style="transform-box: fill-box; transform-origin: center"><circle class="rd2" cx="348" cy="112" r="11" /><path class="ppr ln" stroke-width="3" d="M343.5 107.5 l9 9 M352.5 107.5 l-9 9" /></g>
<g data-k="v1-tick" style="transform-box: fill-box; transform-origin: center"><circle class="sg2" cx="192" cy="52" r="11" /><path class="ppr ln" stroke-width="3" d="M186.5 52.5 l3.6 3.6 l7 -7.4" /></g>

<!-- the wallet data researcher, whose claim it was -->
<Person k="v1w" {...cast.wallet} mood2="surprised" x={74} y={352} scale={1.36} dir={1}
  armN={[-6, -86, 4, -66]} armF={[16, -88, 22, -68]} />
<!-- the market story researcher, whose claim held -->
<Person k="v1m" {...cast.market} mood="calm" mood2="grin" x={186} y={356} scale={1.32} dir={1}
  armN={[2, -86, 20, -96]} armF={[16, -86, 24, -78]}>
  {#snippet hold()}
    <path class="ink ln" stroke-width="4" d="M20 -96 L28 -104" />
    <circle class="sl1" cx="35" cy="-111" r="9" opacity="0.6" />
    <circle class="sl3 ln" cx="35" cy="-111" r="9" stroke-width="3.4" />
    <path class="lit ln" stroke-width="2" d="M30 -114 a5 5 0 0 1 3.6 -4" />
  {/snippet}
</Person>
<!-- the devil's advocate, pen raised to the board -->
<Person k="v1d" {...cast.devil} mood2="grin" x={392} y={352} scale={1.34} dir={-1} hideF
  armN={[-10, -86, -14, -66]} />
<Arm k="v1d" x={DEVIL.sx} y={DEVIL.sy} {a1} {a2} wrist={-(a1 + a2)} l1={DEVIL.l1} l2={DEVIL.l2} w={12} tone="rd" skin="sk2">
  {#snippet hold()}
    <g transform="rotate(-38)"><rect class="rd3" x="-3.4" y="-28" width="7" height="25" rx="2" /><rect class="ink" x="-3.4" y="-32" width="7" height="5" rx="1.5" /><path class="rd1" d="M-3.4 -3 l3.4 8 l3.4 -8z" /></g>
  {/snippet}
</Arm>
<g data-k="v1-bub" style="transform-box: fill-box; transform-origin: 30% 100%">
  <g transform="translate(438 92)">
    <path class="rd1" d={bubble(44, 32, -1)} />
    <path class="rd3 ln" stroke-width="3.2" d="M-12 -6 c0 -5 8 -5 8 0 c0 3.6 -4 3.6 -4 7.4 M-8 8.6 v0.1 M8 -10 v10 M8 8.6 v0.1" />
  </g>
</g>
