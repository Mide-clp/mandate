<!--
  Scene: themes. Its switch starts off; it is turned on. The detector's light sweeps the board of coins (no AI, only
  prices and volumes): the leading coin breaks out, and a red string ties it to the coins moving with it. A proposal
  card rises on the desk; Adopt goes down and the card gets its tick. Then the theme's coins roll off along the belt
  to the sign-off post, where they stop at the barrier: they wait for your yes like any find.
  Moving parts (data-k): tb-sw, tb-on, tb-scan, tb-lead, tb-string, tb-card, tb-tick, tb-adopt, tb-c1, tb-c2,
  tb-belt-run.
  Still (reduced motion): the theme adopted, its string drawn, its coins waiting at sign-off.
-->
<script module lang="ts">
  import { Timeline } from '../film/motion';
  const L = 10;
  const tl = new Timeline(L);
  tl.keys('tb-sw', [[0, { y: 10 }], [0.3, { y: 10 }, 'back'], [0.6, { y: 0 }], [9.2, { y: 0 }, 'io'], [9.6, { y: 10 }]]);
  tl.keys('tb-on', [[0, { o: 0 }], [0.5, { o: 0 }, 'out'], [0.7, { o: 1 }], [9.2, { o: 1 }, 'io'], [9.5, { o: 0 }]]);
  tl.keys('tb-scan', [[0, { x: -20, o: 0 }], [0.9, { x: -20, o: 0 }, 'out'], [1.1, { o: 0.8 }], [1.0, { x: -20 }, 'io'], [2.2, { x: 150 }], [2.3, { o: 0 }], [L, { x: -20, o: 0 }]]);
  tl.keys('tb-lead', [[0, { y: 0 }], [1.8, { y: 0 }, 'back'], [2.2, { y: -12 }], [9.0, { y: -12 }, 'io'], [9.6, { y: 0 }]]);
  tl.keys('tb-string', [[0, { dash: 200 }], [2.3, { dash: 200 }, 'io'], [3.4, { dash: 0 }], [9.0, { dash: 0 }, 'io'], [9.6, { dash: 200 }]]);
  tl.keys('tb-card', [[0, { y: 16, o: 0 }], [3.5, { y: 16, o: 0 }, 'out'], [3.7, { o: 1 }], [3.6, { y: 16 }, 'back'], [4.2, { y: 0 }], [9.0, { y: 0, o: 1 }, 'io'], [9.4, { o: 0 }]]);
  tl.keys('tb-adopt', [[0, { y: 0 }], [4.6, { y: 0 }, 'in'], [4.75, { y: 4 }, 'out'], [5.1, { y: 0 }]]);
  tl.keys('tb-tick', [[0, { s: 0 }], [4.8, { s: 0 }, 'back'], [5.1, { s: 1 }], [9.0, { s: 1 }, 'io'], [9.4, { s: 0 }]]);
  // Two coins roll along the belt (down-right on screen) and stop at the barrier.
  const along = (u: number) => ({ x: u, y: u / 2 });
  tl.keys('tb-c1', [[0, { ...along(0), o: 0 }], [5.3, { ...along(0), o: 0 }, 'out'], [5.5, { o: 1 }], [5.4, along(0), 'io'], [6.9, along(124), 'out'], [9.0, { ...along(124), o: 1 }, 'io'], [9.4, { o: 0 }], [L, { ...along(0), o: 0 }]]);
  tl.keys('tb-c2', [[0, { ...along(0), o: 0 }], [5.9, { ...along(0), o: 0 }, 'out'], [6.1, { o: 1 }], [6.0, along(0), 'io'], [7.4, along(98), 'out'], [9.0, { ...along(98), o: 1 }, 'io'], [9.4, { o: 0 }], [L, { ...along(0), o: 0 }]]);
  tl.keys('tb-belt-run', [[0, { x: 0, y: 0 }], [5.4, { x: 0, y: 0 }, 'io'], [7.4, { x: 120, y: 60 }]]);
  export const MOTION = { length: L, tracks: tl.tracks(), still: 8 };
</script>

<script lang="ts">
  import Frame from '../kit/Frame.svelte';
  import Prism from '../kit/Prism.svelte';
  import Box from '../kit/Box.svelte';
  import Belt from '../kit/Belt.svelte';
  import Coin from '../kit/Coin.svelte';
  import Person from '../kit/Person.svelte';
  import SignoffGate from '../kit/things/SignoffGate.svelte';
  import { cast } from '../kit/cast';
  import { P, at, rect } from '../kit/iso';
  const belt = { id: 'tb-belt', a: [-20, 44, 10] as [number, number, number], b: [160, 44, 10] as [number, number, number], w: 22 };
  const c0 = P(-10, 44, 10 + 11);
</script>

<Frame view={[-250, -228, 500, 333]} grain={false} name="scene-themes">
  {#snippet children(uid)}
    <defs>
      <radialGradient id="{uid}-on"><stop offset="0" class="sg1" stop-opacity="1" /><stop offset="1" class="sg1" stop-opacity="0" /></radialGradient>
      <linearGradient id="{uid}-scan" x1="0" x2="1"><stop offset="0" class="sa1" stop-opacity="0" /><stop offset="0.5" class="sa1" stop-opacity="0.9" /><stop offset="1" class="sa1" stop-opacity="0" /></linearGradient>
    </defs>
    <ellipse class="shd" opacity="0.1" cx="0" cy="66" rx="220" ry="58" />
    <Prism shape={rect(-176, -96, 344, 170)} z={-14} h={14} ramp="pl" top="flr" band={8} bandClass="pl1" />
    <!-- the board of coins, on two legs -->
    {#each [-140, -14] as lx (lx)}<Box x={lx} y={-70} w={7} d={6} h={20} ramp="sl" rim={false} />{/each}
    <Box x={-148} y={-76} z={20} w={150} d={9} h={104} ramp="sa" shadow={22}>
      {#snippet onLeft()}
        <clipPath id="{uid}-face"><rect x="5" y="5" width="140" height="94" rx="4" /></clipPath>
        <rect class="sa1" x="5" y="5" width="140" height="94" rx="4" />
        <g clip-path="url(#{uid}-face)">
          <path data-k="tb-string" class="rd2 ln" stroke-width="2" stroke-dasharray="200" d="M110 30 L40 46 L72 74 L118 74 L110 30" />
          {#each [[40, 46], [72, 74], [118, 74]] as [x, y] (x)}
            <g transform="translate({x} {y})"><Coin r={8} view="face" tone="pale" /></g><circle class="rd2" cx={x} cy={y - 10} r="2.2" />
          {/each}
          <g data-k="tb-lead" style="transform-box: view-box; transform-origin: 0px 0px">
            <g transform="translate(110 30)"><Coin r={11} view="face" /></g><circle class="rd2" cx="110" cy="17" r="2.4" />
            <path class="sg2" d="M126 34 l6 -9 l6 9 h-4 v8 h-4 v-8z" />
          </g>
          <rect data-k="tb-scan" x="0" y="5" width="24" height="94" fill="url(#{uid}-scan)" opacity="0" style="transform-box: view-box; transform-origin: 0px 0px" />
        </g>
      {/snippet}
    </Box>
    <!-- the Themes switch: off until you turn it on -->
    <g transform="translate({at(-150, 30, 0)})">
      <Box x={-12} y={-8} w={24} d={16} h={30} ramp="ppr" shadow={12}>
        {#snippet onLeft()}
          <rect class="sl1" x="3" y="4" width="18" height="22" rx="2" />
          <circle class="sl2" cx="12" cy="9" r="3" />
          <g data-k="tb-on" opacity="0"><circle cx="12" cy="9" r="8" fill="url(#{uid}-on)" /><circle class="sg2" cx="12" cy="9" r="3" /></g>
          <rect class="sl3" x="9" y="13" width="6" height="12" rx="3" />
          <g data-k="tb-sw" style="transform-box: view-box; transform-origin: 0px 0px; translate: 0 10px"><circle class="ppr" cx="12" cy="14" r="3.4" /><circle class="lit" cx="11" cy="13" r="1" /></g>
        {/snippet}
      </Box>
    </g>
    <!-- you at the desk -->
    <Person {...cast.you} x={P(-70, 0)[0]} y={P(-70, 0)[1]} scale={0.56} dir={1} armN={[8, -90, 20, -84]} armF={[14, -88, 22, -84]} />
    <!-- the desk with the proposal card and its two answers -->
    <Box x={-60} y={-10} w={56} d={34} h={26} ramp="sa" shadow={18}>
      {#snippet onLeft()}
        <g data-k="tb-adopt" style="transform-box: view-box; transform-origin: 0px 0px"><rect class="sg2" x="8" y="8" width="16" height="8" rx="3" /></g>
        <rect class="pl2" x="30" y="8" width="16" height="8" rx="3" />
      {/snippet}
    </Box>
    <g data-k="tb-card" style="transform-box: view-box; transform-origin: 0px 0px; opacity: 0">
      <g transform="translate({at(-46, 2, 26)})">
        <path class="shd" opacity="0.14" d="M2 3 L30 -11 L48 -2 L20 12z" />
        <path class="ppr" d="M0 0 L28 -14 L46 -5 L18 9z" />
        <path class="sl2 ln" stroke-width="1.4" d="M10 -2 L26 -10 M14 0 L30 -8" />
        <g data-k="tb-tick" style="transform-box: fill-box; transform-origin: center; scale: 0"><ellipse class="sg2" cx="32" cy="-1" rx="6" ry="3.6" /><path class="ppr ln" stroke-width="1.4" d="M29.6 -1 l1.6 1 l3 -2" /></g>
      </g>
    </g>
    <!-- the belt to the sign-off post, and the theme's coins on it -->
    <Belt {belt} />
    <g transform="translate({at(132, 14, 0)})"><SignoffGate axis="y" /></g>
    <g data-k="tb-c2" style="transform-box: view-box; transform-origin: 0px 0px; opacity: 0"><Coin x={c0[0]} y={c0[1]} r={11} tone="pale" /></g>
    <g data-k="tb-c1" style="transform-box: view-box; transform-origin: 0px 0px; opacity: 0"><Coin x={c0[0]} y={c0[1]} r={11} /></g>
  {/snippet}
</Frame>
