<!--
  Scene: the controls, on the workshop floor. A paper control desk with one lever per step under its lamp (Find new,
  Safety check, Scouting, Deep research, Verdict, Portfolio jobs, Themes; a gold dot under the ones that use AI, a
  ring under the ones that do not; Themes starts off, its lever down and its lamp dark). Beside it, Pause everything
  (the big sand button) and, behind its hazard stripe, Stop everything under its guard.
  The story: a coin is riding the belt in front, work in progress. Pause everything goes down; the lamps turn amber
  one by one and the levers drop, but the coin already on the belt rides on and drops into the finished tray: running
  work finishes. The next coin waits at the feeder; nothing new starts. Pause lifts, the lamps go green again, and the
  waiting coin sets off.
  Moving parts (data-k): cb-lev1-7, cb-on1-6, cb-amb1-6, cb-pause, cb-a, cb-b, cb-belt-run.
  Still (reduced motion): everything paused, the first coin finished in the tray, the next one waiting.
-->
<script module lang="ts">
  import { Timeline } from '../film/motion';
  const L = 10;
  const tl = new Timeline(L);
  export const LEVERS = 7;
  for (let i = 1; i <= 6; i++) {
    const t0 = 1.9 + (i - 1) * 0.14, t1 = 6.3 + (i - 1) * 0.12;
    tl.keys(`cb-lev${i}`, [[0, { y: 0 }], [t0, { y: 0 }, 'back'], [t0 + 0.3, { y: 11 }], [t1, { y: 11 }, 'back'], [t1 + 0.3, { y: 0 }]]);
    tl.keys(`cb-on${i}`, [[0, { o: 1 }], [t0, { o: 1 }, 'out'], [t0 + 0.2, { o: 0 }], [t1 + 0.1, { o: 0 }, 'out'], [t1 + 0.35, { o: 1 }]]);
    tl.keys(`cb-amb${i}`, [[0, { o: 0 }], [t0 + 0.05, { o: 0 }, 'out'], [t0 + 0.3, { o: 1 }], [t1, { o: 1 }, 'out'], [t1 + 0.2, { o: 0 }]]);
  }
  tl.keys('cb-pause', [[0, { y: 0 }], [1.5, { y: 0 }, 'in'], [1.65, { y: 6 }, 'out'], [6.0, { y: 6 }, 'back'], [6.3, { y: 0 }]]);
  // Coin a rides the belt the whole time (it was already running) and drops into the tray; coin b waits, then goes.
  const at = (u: number) => ({ x: u, y: u / 2 });
  tl.keys('cb-a', [[0, { ...at(0), o: 0 }], [0.1, { o: 1 }, 'lin'], [0.3, { ...at(0) }, 'io'], [3.6, { ...at(150) }, 'in'], [3.9, { x: 176, y: 101 }, 'back'],
    [4.1, { x: 176, y: 98 }, 'io'], [8.8, { o: 1 }, 'io'], [9.2, { o: 0 }], [9.3, { ...at(0) }], [9.6, { o: 0 }, 'out'], [10, { o: 1 }]]);
  tl.keys('cb-b', [[0, { ...at(-30), o: 1 }], [6.9, { ...at(-30) }, 'io'], [9.5, { ...at(118) }, 'io'], [9.7, { o: 0 }], [9.75, { ...at(-30) }], [10, { o: 1 }]]);
  tl.keys('cb-belt-run', [[0, { x: 0, y: 0 }], [0.3, { x: 0, y: 0 }, 'io'], [3.6, { x: 144, y: 72 }], [6.9, { x: 144, y: 72 }, 'io'], [9.5, { x: 288, y: 144 }]]);
  export const MOTION = { length: L, tracks: tl.tracks(), still: 4.8 };
</script>

<script lang="ts">
  import Frame from '../kit/Frame.svelte';
  import Prism from '../kit/Prism.svelte';
  import Box from '../kit/Box.svelte';
  import Belt from '../kit/Belt.svelte';
  import Coin from '../kit/Coin.svelte';
  import StopButton from '../kit/things/StopButton.svelte';
  import Person from '../kit/Person.svelte';
  import { cast } from '../kit/cast';
  import { P, pts, at as A, rect, ngon } from '../kit/iso';
  const AI = [false, false, true, true, false, true, true];
  const belt = { id: 'cb-belt', a: [-150, 92, 10] as [number, number, number], b: [40, 92, 10] as [number, number, number], w: 24 };
  const coin0 = P(-110, 92, 10 + 13);
</script>

<Frame view={[-334, -180, 546, 364]} grain={false} name="scene-controls">
  {#snippet children(uid)}
    <defs>
      <radialGradient id="{uid}-on"><stop offset="0" class="sg1" stop-opacity="1" /><stop offset="1" class="sg1" stop-opacity="0" /></radialGradient>
      <radialGradient id="{uid}-amb"><stop offset="0" class="sa1" stop-opacity="1" /><stop offset="1" class="sa1" stop-opacity="0" /></radialGradient>
      <linearGradient id="{uid}-dome" x1="0" x2="1"><stop offset="0" class="sa1" /><stop offset="1" class="sa3" /></linearGradient>
        </defs>
    <ellipse class="shd" opacity="0.1" cx="0" cy="70" rx="240" ry="70" />
    <Prism shape={rect(-196, -100, 336, 226)} z={-14} h={14} ramp="sl" top="flr" band={8} bandClass="sl1" />
    <!-- the feeder the next coin waits at, and the finished tray at the belt's end -->
    <Box x={-178} y={78} w={26} d={30} h={24} ramp="sl" shadow={14} />
    <!-- the control desk: a sloped paper console, one lever and lamp per step on its front -->
    <Box x={-140} y={-80} w={200} d={34} h={20} ramp="sl" shadow={20} />
    <Box x={-140} y={-56} w={200} d={10} h={58} ramp="ppr" shadow={0}>
      {#snippet onLeft()}
        <rect class="sl1" x="6" y="5" width="188" height="48" rx="4" />
        {#each Array.from({ length: LEVERS }, (_, i) => i) as i (i)}
          {@const u = 20 + i * 26}
          <g transform="translate({u} 0)">
            <circle class="sl2" cx="0" cy="12" r="4.2" />
            {#if i < 6}
              <g data-k="cb-on{i + 1}"><circle cx="0" cy="12" r="10" fill="url(#{uid}-on)" /><circle class="sg2" cx="0" cy="12" r="4.2" /></g>
              <g data-k="cb-amb{i + 1}" opacity="0"><circle cx="0" cy="12" r="10" fill="url(#{uid}-amb)" /><circle class="sa2" cx="0" cy="12" r="4.2" /></g>
            {/if}
            <rect class="sl3" x="-4" y="20" width="8" height="22" rx="4" />
            <g data-k="cb-lev{i + 1}" style="transform-box: view-box; transform-origin: 0px 0px; translate: 0 {i === 6 ? 11 : 0}px">
              <circle class="shd" opacity="0.25" cx="0.8" cy="25.4" r="4.6" />
              <circle class="ppr" cx="0" cy="24.6" r="4.4" />
              <circle class="lit" cx="-1.4" cy="23.4" r="1.4" />
            </g>
            {#if AI[i]}<circle class="sa2" cx="0" cy="49" r="2.4" />{:else}<circle class="sl3 ln" cx="0" cy="49" r="2" stroke-width="1" />{/if}
          </g>
        {/each}
      {/snippet}
    </Box>
    <!-- Pause everything: a big sand button on a drum -->
    <g transform="translate({A(84, -36, 0)})">
      <Prism shape={ngon(0, 0, 26, 32)} z={0} h={24} ramp="sl" shadow={18} />
      <g transform="translate(0 {-24 - 2})">
        <ellipse class="sa3" cx="0" cy="2" rx="20" ry="10" />
        <g data-k="cb-pause" style="transform-box: view-box; transform-origin: 0px 0px">
          <path d="M-18 0 v-8 a18 9 0 0 0 36 0 v8 a18 9 0 0 1 -36 0z" fill="url(#{uid}-dome)" />
          <ellipse class="sa1" cx="0" cy="-8" rx="18" ry="9" />
          <g transform="matrix(1 0.5 -1 0.5 0 -8)"><rect class="ink" x="-6" y="-5" width="4" height="10" rx="1" /><rect class="ink" x="2" y="-5" width="4" height="10" rx="1" /></g>
        </g>
      </g>
    </g>
    <!-- you, by the Pause button -->
    <Person {...cast.you} x={P(36, -14)[0]} y={P(36, -14)[1]} scale={0.56} dir={1} mood="calm" armN={[10, -98, 26, -108]} armF={[14, -88, 18, -78]} />
    <!-- Stop everything, set apart on its own plate -->
    <Prism shape={rect(64, 16, 64, 52)} z={0} h={3} ramp="rd" top="rd1" rim={false} />
    <g transform="translate({A(84, 28, 3)}) scale(0.9)"><StopButton /></g>
    <!-- the belt in front, the tray at its end, and the two coins -->
    <Belt {belt} />
    <!-- the finished tray: its floor and back walls behind the coins, its front walls in front -->
    <polygon class="shd" opacity="0.13" points={pts(P(44, 80, 0), P(86, 80, 0), P(86, 110, 0), P(44, 110, 0))} />
    <polygon class="sg3" points={pts(P(44, 80, 0), P(74, 80, 0), P(74, 110, 0), P(44, 110, 0))} />
    <polygon class="sg1" points={pts(P(44, 80, 0), P(74, 80, 0), P(74, 80, 12), P(44, 80, 12))} />
    <polygon class="sg2" points={pts(P(44, 80, 0), P(44, 110, 0), P(44, 110, 12), P(44, 80, 12))} />
    <g data-k="cb-b" style="transform-box: view-box; transform-origin: 0px 0px"><Coin x={coin0[0]} y={coin0[1]} r={13} tone="pale" /></g>
    <g data-k="cb-a" style="transform-box: view-box; transform-origin: 0px 0px"><Coin x={coin0[0]} y={coin0[1]} r={13} /></g>
    <polygon class="sg2" points={pts(P(44, 110, 0), P(74, 110, 0), P(74, 110, 12), P(44, 110, 12))} />
    <polygon class="sg3" points={pts(P(74, 80, 0), P(74, 110, 0), P(74, 110, 12), P(74, 80, 12))} />
    <polyline class="kl" stroke-width="1.2" opacity="0.8" points={pts(P(44, 110, 12), P(74, 110, 12), P(74, 80, 12))} />
  {/snippet}
</Frame>
