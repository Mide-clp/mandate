<!--
  Close-up 2, the final review (The deep dive): front-on at the reviewer's desk, framed close. The final reviewer has
  the four researchers' claims stacked beside the open report and the coin on its stand; she brings the stamp down
  on the report, it squashes as it lands, and lifts away to leave the seal. Drawn in a 480 x 320 space, decorative.
  Moving parts (data-k): v2r-up, v2r-fore, v2r-wrist (the stamp arm), v2-squash (the stamp's body), v2-seal, and the
  reviewer's v2r-* hooks.
-->
<script lang="ts">
  import Person from '../Person.svelte';
  import Arm from '../Arm.svelte';
  import Coin from '../Coin.svelte';
  import { cast } from '../cast';
  import { REVIEWER, STAMP, ik } from './rig';
  const [a1, a2] = ik(REVIEWER, ...STAMP.up);
  const uid = $props.id();
  const SX = 246; // the report's fold; the seal lands under the stamp, on the right-hand page
  const seal = [STAMP.down[0], STAMP.down[1] + 28];
</script>

<defs>
  <linearGradient id="{uid}-beam" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sa1" stop-opacity="0.85" /><stop offset="1" class="sa1" stop-opacity="0" /></linearGradient>
</defs>
<path class="gnd" d="M24 160 C20 74 110 22 236 22 C362 22 458 70 458 158 C458 246 380 306 240 306 C102 306 28 248 24 160Z" />
<!-- a shelf of binders and a framed chart behind -->
<rect class="sa2" x="318" y="92" width="122" height="8" rx="3" />
{#each [[324, 'pl2', 44], [337, 'sg2', 40], [350, 'sl2', 48], [363, 'sa3', 38], [376, 'pl3', 44]] as [x, c, h] (x)}
  <rect class={c as string} x={x as number} y={92 - (h as number)} width="11" height={h as number} rx="2" />
{/each}
<path class="sa3" d="M394 92 l15 -28 l6 3 l-13 25z" />
<rect class="ppr" x="44" y="54" width="70" height="52" rx="4" />
<rect class="sl1" x="50" y="60" width="58" height="40" rx="2" />
<path class="sg2 ln" stroke-width="2.4" d="M54 92 l12 -12 l9 7 l14 -16 l14 9" />
<!-- the reviewer -->
<Person k="v2r" {...cast.reviewer} mood2="smile" x={196} y={372} scale={1.55} dir={1} hideN
  armF={[22, -92, 34, -84]} />
<!-- the lamp, at the right -->
<path d="M404 138 L452 228 L362 228Z" fill="url(#{uid}-beam)" opacity="0.6" />
<path class="ink ln" stroke-width="4.4" d="M438 230 L446 182 L414 150" />
<path class="pl2" d="M392 146 l26 -8 l8 24 l-34 10z" transform="rotate(14 406 150)" />
<ellipse class="sa1" cx="402" cy="166" rx="16" ry="4.4" transform="rotate(18 402 166)" />
<!-- the desk -->
<rect class="sa2" x="14" y="226" width="452" height="18" rx="5" />
<rect class="sa1" x="18" y="226" width="444" height="4" rx="2" opacity="0.85" />
<rect class="sa3" x="26" y="244" width="428" height="90" />
<rect class="shd" opacity="0.16" x="26" y="244" width="428" height="6" />
<path class="sa2 ln" stroke-width="2" opacity="0.6" d="M56 284 H424" />
<!-- on the desk: the coin on its stand, the stacked claims, the open report -->
<path class="sl2" d="M50 228 l5 -14 h28 l5 14z" />
<path class="sl3" d="M69 214 h14 l5 14 h-19z" />
<g transform="translate(69 190)"><Coin r={22} view="face" /></g>
{#each [['sl1', -6], ['sg1', -3], ['sa1', 0], ['ppr', 3]] as [c, r], i (c)}
  <rect class={c as string} x={106 + i * 2} y={208 - i * 4} width="50" height="22" rx="2" transform="rotate({r} 130 218)" />
{/each}
<path class="sg3 ln" stroke-width="2.2" d="M116 202 l3 3 l6 -6" />
<path class="pl3" d="M{SX - 64} 228 l12 -26 h104 l12 26z" />
<path class="ppr" d="M{SX - 50} 225 l9 -20 h40 l-2 20z" />
<path class="ppr" d="M{SX + 3} 225 l2 -20 h40 l9 20z" />
<path class="sl2 ln" stroke-width="1.8" d="M{SX - 40} 211 h30 M{SX - 42} 217 h24 M{SX + 10} 211 h28 M{SX + 12} 217 h20" />
<g data-k="v2-seal" style="transform-box: fill-box; transform-origin: center">
  <ellipse class="sa3" cx={seal[0]} cy={seal[1]} rx="12" ry="7" opacity="0.92" />
  <ellipse class="sa1 ln" cx={seal[0]} cy={seal[1]} rx="8.4" ry="4.6" stroke-width="1.3" />
  <path class="ppr ln" stroke-width="2.2" d="M{seal[0] - 4} {seal[1]} l2.6 2 l5 -4" />
</g>
<!-- the stamp arm -->
<Arm k="v2r" x={REVIEWER.sx} y={REVIEWER.sy} {a1} {a2} wrist={-(a1 + a2)} l1={REVIEWER.l1} l2={REVIEWER.l2} w={13.6} tone="sl" skin="sk3">
  {#snippet hold()}
    <g data-k="v2-squash" style="transform-box: view-box; transform-origin: 0px 32px">
      <rect class="sa3" x="-5" y="-2" width="10" height="16" rx="2" />
      <circle class="sa3" cx="0" cy="-7" r="9" /><circle class="sa2" cx="-3" cy="-10" r="3.6" />
      <rect class="pl2" x="-18" y="14" width="36" height="12" rx="3" />
      <rect class="pl3" x="-18" y="24" width="36" height="8" rx="2" />
    </g>
  {/snippet}
</Arm>
