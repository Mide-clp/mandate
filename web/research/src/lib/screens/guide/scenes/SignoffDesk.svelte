<!--
  Scene: sign-off, a Storybook close-up at your desk (the same room and the same you as the film's last close-up).
  Find cards come in through the hatch on the left, each with its coin, its lines and its label chips. The first stops
  in front of you; your hand presses Research this (the sage button): the card gets its tick and rides the belt out to
  deep research on the right, under a green lamp. The second stops; you press Not worth it: it is pinned on the board
  behind you beside the earlier ones, still listed, nothing spent. Then the desk clears and it begins again.
  Drawn in a 480 x 320 space, decorative. Moving parts (data-k): sd-a, sd-b (the cards), sd-ta, sd-tb (their marks),
  sd-yes, sd-no (the buttons), sd-up, sd-fore (your arm), sd-lamp, sd-run (the belt's slats), sdy-head.
  Still (reduced motion): both answers shown, one card on the belt out with its tick, one pinned on the board.
-->
<script module lang="ts">
  import { Timeline } from '../film/motion';
  import { ik, type Rig } from '../kit/close/rig';
  export const ARM: Rig = { sx: 228, sy: 214, l1: 44, l2: 42, bend: 1 };
  export const BTN = { yes: [190, 290] as [number, number], no: [282, 290] as [number, number] };
  const REST: [number, number] = [206, 254];
  const IN: [number, number] = [70, 0], LOOK: [number, number] = [146, 0], OUT: [number, number] = [404, 0], PIN: [number, number] = [384, -92];
  const L = 9.6;
  const tl = new Timeline(L);
  const arm = (t: number, p: [number, number], e: 'io' | 'out' | 'in' | 'back' = 'io') => {
    const [a1, a2] = ik(ARM, p[0], p[1]);
    tl.key('sd-up', t, { r: a1 }, e).key('sd-fore', t, { r: a2 }, e);
  };
  const press = (k: string, t: number) => tl.keys(k, [[0, { y: 0 }], [t, { y: 0 }, 'in'], [t + 0.12, { y: 5 }, 'out'], [t + 0.4, { y: 0 }]]);
  // Card A: in, looked at, Research this, out on the belt; card B: in, looked at, Not worth it, pinned up.
  tl.keys('sd-a', [[0, { x: IN[0], y: 0, o: 0, r: 0 }], [0.2, { x: IN[0], o: 0 }, 'out'], [0.5, { o: 1 }], [0.4, { x: IN[0] }, 'io'], [1.2, { x: LOOK[0] }, 'io'],
    [2.5, { x: LOOK[0] }, 'io'], [3.5, { x: OUT[0] }, 'io'], [8.7, { x: OUT[0], o: 1 }, 'io'], [9.0, { o: 0 }], [9.6, { x: IN[0], o: 0 }]]);
  tl.keys('sd-ta', [[0, { s: 0, o: 0 }], [2.2, { s: 0, o: 0 }, 'back'], [2.45, { s: 1, o: 1 }], [8.7, { s: 1, o: 1 }], [9.0, { o: 0 }], [9.6, { s: 0, o: 0 }]]);
  tl.keys('sd-b', [[0, { x: IN[0], y: 0, o: 0, r: 0 }], [3.4, { x: IN[0], y: 0, o: 0 }, 'out'], [3.7, { o: 1 }], [3.6, { x: IN[0] }, 'io'], [4.4, { x: LOOK[0] }, 'io'],
    [5.7, { x: LOOK[0], y: 0, r: 0 }, 'io'], [6.7, { x: PIN[0], y: PIN[1], r: -5 }, 'back'], [8.7, { o: 1 }, 'io'], [9.0, { o: 0 }], [9.6, { x: IN[0], y: 0, r: 0, o: 0 }]]);
  tl.keys('sd-tb', [[0, { s: 0, o: 0 }], [5.4, { s: 0, o: 0 }, 'back'], [5.65, { s: 1, o: 1 }], [8.7, { s: 1, o: 1 }], [9.0, { o: 0 }], [9.6, { s: 0, o: 0 }]]);
  arm(0, REST); arm(1.3, REST, 'io'); arm(1.75, [BTN.yes[0], BTN.yes[1] - 30], 'io'); arm(2.0, [BTN.yes[0], BTN.yes[1] - 22], 'in'); arm(2.15, [BTN.yes[0], BTN.yes[1] - 30], 'out');
  arm(2.8, REST, 'io'); arm(4.6, REST, 'io'); arm(5.0, [BTN.no[0], BTN.no[1] - 30], 'io'); arm(5.25, [BTN.no[0], BTN.no[1] - 22], 'in'); arm(5.4, [BTN.no[0], BTN.no[1] - 30], 'out'); arm(6.0, REST, 'io');
  press('sd-yes', 1.95); press('sd-no', 5.2);
  tl.keys('sd-lamp', [[0, { o: 0.15 }], [3.1, { o: 0.15 }, 'out'], [3.4, { o: 1 }], [4.4, { o: 1 }, 'io'], [5.0, { o: 0.15 }]]);
  tl.keys('sd-run', [[0, { x: 0, y: 0 }], [2.5, { x: 0, y: 0 }, 'io'], [3.5, { x: 24, y: 0 }]]);
  tl.keys('sdy-head', [[0, { r: 0 }], [1.1, { r: 0 }, 'io'], [1.4, { r: -6 }, 'io'], [2.4, { r: -6 }, 'io'], [2.8, { r: 0 }, 'io'], [4.3, { r: 0 }, 'io'], [4.6, { r: -6 }, 'io'], [5.6, { r: -6 }, 'io'], [6.0, { r: 0 }]]);
  export const MOTION = { length: L, tracks: tl.tracks(), still: 7.4 };
  export const ARM_REST = ik(ARM, ...REST);
</script>

<script lang="ts">
  import Frame from '../kit/Frame.svelte';
  import Person from '../kit/Person.svelte';
  import Arm from '../kit/Arm.svelte';
  import Coin from '../kit/Coin.svelte';
  import { cast } from '../kit/cast';
  const [a1, a2] = ARM_REST;
</script>

{#snippet card(tone: 'gold' | 'pale', chips: string[])}
  <rect class="shd" opacity="0.16" x="-26" y="-44" width="58" height="46" rx="3" />
  <rect class="ppr" x="-29" y="-47" width="58" height="46" rx="3" />
  <rect class="sl1" opacity="0.5" x="-29" y="-47" width="58" height="9" rx="3" />
  <g transform="translate(-17 -27)"><Coin r={8} view="face" {tone} /></g>
  <path class="sl2 ln" stroke-width="2" d="M-5 -30 h24 M-5 -24 h17" />
  {#each chips as c, i (i)}<rect class={c} x={-23 + i * 17} y="-14" width="14" height="6" rx="3" />{/each}
  <!-- the little stand it rides in -->
  <path class="sl3" d="M-24 -1 h48 l-3 4 h-42z" />
{/snippet}

<Frame view={[0, 0, 480, 320]} grain={false} name="scene-signoff">
  {#snippet children(uid)}
    <defs>
      <radialGradient id="{uid}-go"><stop offset="0.3" class="sg1" stop-opacity="0.95" /><stop offset="1" class="sg1" stop-opacity="0" /></radialGradient>
      <linearGradient id="{uid}-sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sl1" /><stop offset="1" class="sa1" /></linearGradient>
    </defs>
    <path class="gnd" d="M18 162 C14 72 108 20 238 20 C366 20 462 72 462 160 C462 250 382 308 240 308 C100 308 22 250 18 162Z" />
    <!-- the board behind you: earlier Not worth it cards, still listed -->
    <rect class="shd" opacity="0.14" x="324" y="46" width="132" height="100" rx="8" />
    <rect class="sa3" x="318" y="40" width="132" height="100" rx="8" />
    <rect class="sa1" x="324" y="46" width="120" height="88" rx="5" />
    {#each [[344, 62, -4], [424, 64, 5]] as [px, py, rot] (px)}
      <g transform="translate({px} {py}) rotate({rot})" opacity="0.75">
        <rect class="ppr" x="-16" y="-12" width="32" height="26" rx="2" /><path class="sl2 ln" stroke-width="1.6" d="M-10 -4 h16 M-10 2 h11" />
        <circle class="pl2" cx="10" cy="9" r="3.4" />
      </g>
      <circle class="rd2" cx={px} cy={py - 13} r="2.4" />
    {/each}
    <!-- the window, and a plant on its sill -->
    <rect class="ppr" x="70" y="40" width="96" height="82" rx="8" />
    <rect x="77" y="47" width="82" height="68" rx="4" fill="url(#{uid}-sky)" />
    <circle class="sa2" cx="138" cy="70" r="9" />
    <path class="ppr" opacity="0.9" d="M84 104 c4 -9 16 -11 22 -4 c4 -6 14 -4 14 5z" />
    <rect class="ppr" x="116" y="47" width="4" height="68" />
    <rect class="sa2" x="64" y="120" width="108" height="8" rx="4" />
    <path class="sg2" d="M90 120 c-8 -14 -4 -26 4 -30 c2 10 0 20 -4 30z" /><path class="sg3" d="M92 120 c6 -12 14 -16 20 -14 c-4 8 -10 12 -20 14z" />
    <path class="sa3" d="M84 120 h18 l-2 -10 h-14z" transform="translate(0 0)" />
    <!-- the hatch the finds come in by, on the left -->
    <rect class="sl3" x="16" y="160" width="34" height="66" rx="5" />
    <rect class="ink" x="22" y="166" width="22" height="58" rx="3" />
    <path class="sa2 ln" stroke-width="3" d="M24 152 h18" />
    <!-- you, the chair behind you -->
    <rect class="pl3" x="184" y="98" width="90" height="128" rx="20" />
    <rect class="pl2" x="191" y="105" width="76" height="116" rx="16" />
    <Person k="sdy" {...cast.you} mood="calm" x={236} y={376} scale={1.5} dir={1} hideN armF={[22, -90, 34, -84]} />
    <!-- the desk top, the belt out on the right, its hatch and lamp -->
    <rect class="sa2" x="12" y="224" width="456" height="16" rx="5" />
    <rect class="sa1" x="16" y="224" width="448" height="4" rx="2" opacity="0.85" />
    <clipPath id="{uid}-belt"><rect x="330" y="216" width="128" height="9" rx="2" /></clipPath>
    <rect class="ink" x="330" y="216" width="128" height="9" rx="2" />
    <g clip-path="url(#{uid}-belt)">
      <g data-k="sd-run">
        {#each Array.from({ length: 8 }, (_, i) => 306 + i * 24) as sx (sx)}<rect class="sl3" x={sx} y="217" width="10" height="7" rx="1" />{/each}
      </g>
    </g>
    <rect class="sl3" x="448" y="150" width="26" height="76" rx="5" />
    <rect class="ink" x="452" y="160" width="18" height="64" rx="3" />
    <circle cx="461" cy="138" r="22" fill="url(#{uid}-go)" data-k="sd-lamp" opacity="0.15" />
    <circle class="sg2" cx="461" cy="138" r="5" /><circle class="lit" cx="459.6" cy="136.4" r="1.6" />
    <!-- the find cards -->
    <g data-k="sd-b" style="transform-box: view-box; transform-origin: 0px 224px; opacity: 0">
      <g transform="translate(0 224)">
        {@render card('pale', ['pl1', 'sl1'])}
        <g data-k="sd-tb" style="transform-box: view-box; transform-origin: 19px -38px">
          <circle class="pl2" cx="19" cy="-38" r="8" /><path class="ppr ln" stroke-width="2.2" d="M16 -41 l6 6 M22 -41 l-6 6" />
        </g>
      </g>
    </g>
    <g data-k="sd-a" style="transform-box: view-box; transform-origin: 0px 224px; opacity: 0">
      <g transform="translate(0 224)">
        {@render card('gold', ['sg1', 'sa1', 'sl1'])}
        <g data-k="sd-ta" style="transform-box: view-box; transform-origin: 19px -38px">
          <circle class="sg2" cx="19" cy="-38" r="8" /><path class="ppr ln" stroke-width="2.2" d="M15 -38 l3 3 l5 -6" />
        </g>
      </g>
    </g>
    <!-- the desk's front and the two answers -->
    <rect class="sa3" x="22" y="240" width="436" height="96" />
    <rect class="shd" opacity="0.16" x="22" y="240" width="436" height="6" />
    <rect class="sa2" opacity="0.55" x="150" y="268" width="172" height="40" rx="20" />
    {#each [{ k: 'sd-yes', at: BTN.yes, r: 'sg' }, { k: 'sd-no', at: BTN.no, r: 'pl' }] as b (b.k)}
      <g transform="translate({b.at[0]} {b.at[1]})">
        <ellipse class="shd" opacity="0.22" cx="2" cy="1" rx="25" ry="6" />
        <rect class="{b.r}3" x="-23" y="-8" width="46" height="9" rx="4" />
        <g data-k={b.k} style="transform-box: view-box; transform-origin: 0px 0px">
          <path class="{b.r}3" d="M-19 -6 a19 17 0 0 1 38 0z" />
          <path class="{b.r}2" d="M-17 -7 a17 15 0 0 1 34 0z" />
          <path class="lit" opacity="0.45" d="M-12 -14 a14 10 0 0 1 12 -6 a15 12 0 0 0 -12 6z" />
          {#if b.r === 'sg'}
            <circle class="ppr ln" cx="-2" cy="-14" r="4.6" stroke-width="2.4" /><path class="ppr ln" stroke-width="2.6" d="M1.4 -10.6 l4 4" />
          {:else}
            <path class="ppr ln" stroke-width="3" d="M-4.6 -17.6 l9.2 9.2 M4.6 -17.6 l-9.2 9.2" />
          {/if}
        </g>
      </g>
    {/each}
    <Arm k="sd" x={ARM.sx} y={ARM.sy} {a1} {a2} l1={ARM.l1} l2={ARM.l2} w={13} tone="sa" skin="sk2" />
  {/snippet}
</Frame>
