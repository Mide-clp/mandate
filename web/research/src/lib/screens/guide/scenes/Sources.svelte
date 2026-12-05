<!--
  Scene: where finds come from. Along the back of the dock stand the data sources as small kiosks, each with its own
  sign: paid listings (a price tag), trending searches (a magnifier), trending pools (a flame), fees rising (a bar
  chart going up), new exchange listings (a pillared exchange). Each lamp lights in turn as its source sends to the
  listing machine. Out of its chute come new finds onto the belt, and each is tagged as it
  lands: a coloured label (Meme, DeFi, AI) and a paper slip, the Found line saying why it was listed.
  Moving parts (data-k): sr-lamp1-5, sr-c1-3 (the coins), sr-tag1-3 (their tags), sr-belt-run, hatch (the machine's).
  Still (reduced motion): three finds on the belt, each with its label and its slip.
-->
<script module lang="ts">
  import { Timeline } from '../film/motion';
  const L = 9;
  const tl = new Timeline(L);
  for (let i = 1; i <= 5; i++) {
    const t = 0.3 + (i - 1) * 0.55;
    tl.keys(`sr-lamp${i}`, [[0, { o: 0.2 }], [t, { o: 0.2 }, 'out'], [t + 0.15, { o: 1 }], [t + 0.9, { o: 1 }, 'io'], [t + 1.4, { o: 0.2 }]]);
  }
  // A coin travels u world units along the belt: on screen (u, u / 2).
  const along = (u: number) => ({ x: u, y: u / 2 });
  [0, 1, 2].forEach((i) => {
    const t0 = 1.2 + i * 1.6, end = 112 - i * 44;
    tl.keys(`sr-c${i + 1}`, [[0, { ...along(0), y: -10, o: 0 }], [t0, { ...along(0), y: -10, o: 0 }, 'out'], [t0 + 0.25, { ...along(0), o: 1 }, 'io'], [t0 + 0.3, along(0), 'io'], [t0 + 1.5, along(end), 'out'],
      [8.3, { ...along(end), o: 1 }, 'io'], [8.7, { o: 0 }], [L, { ...along(0), y: -10, o: 0 }]]);
    tl.keys(`sr-tag${i + 1}`, [[0, { s: 0, r: 0 }], [t0 + 1.4, { s: 0, r: 0 }, 'back'], [t0 + 1.7, { s: 1, r: -18 }, 'io'], [t0 + 2.1, { r: 10 }, 'io'], [t0 + 2.5, { r: -4 }, 'io'], [t0 + 2.8, { r: 0 }], [8.3, { s: 1 }, 'io'], [8.7, { s: 0 }]]);
  });
  tl.keys('sr-belt-run', [[0, { x: 0, y: 0 }], [1.5, { x: 0, y: 0 }, 'io'], [2.7, { x: 72, y: 36 }], [3.1, { x: 72, y: 36 }, 'io'], [4.3, { x: 144, y: 72 }], [4.7, { x: 144, y: 72 }, 'io'], [5.9, { x: 216, y: 108 }]]);
  tl.keys('hatch', [[0, { sy: 1 }], [1.1, { sy: 1 }, 'out'], [1.3, { sy: 0.2 }], [1.6, { sy: 1 }], [2.7, { sy: 1 }, 'out'], [2.9, { sy: 0.2 }], [3.2, { sy: 1 }], [4.3, { sy: 1 }, 'out'], [4.5, { sy: 0.2 }], [4.8, { sy: 1 }]]);
  export const MOTION = { length: L, tracks: tl.tracks(), still: 7.6 };
</script>

<script lang="ts">
  import Frame from '../kit/Frame.svelte';
  import Prism from '../kit/Prism.svelte';
  import Box from '../kit/Box.svelte';
  import Belt from '../kit/Belt.svelte';
  import Coin from '../kit/Coin.svelte';
  import Hopper from '../kit/things/Hopper.svelte';
  import { P, at, rect } from '../kit/iso';
  const kiosks = [
    { x: -150, ramp: 'pl', sign: 'tag' }, { x: -110, ramp: 'sl', sign: 'lens' }, { x: -70, ramp: 'sa', sign: 'flame' },
    { x: -30, ramp: 'sg', sign: 'bars' }, { x: 10, ramp: 'sl', sign: 'bank' },
  ];
  const KY = -96; // the kiosks' row
  const HX = -60, HY = -10; // where the listing machine stands
  const belt = { id: 'sr-belt', a: [HX + 62, HY + 4, 10] as [number, number, number], b: [HX + 230, HY + 4, 10] as [number, number, number], w: 26 };
  const c0 = P(HX + 74, HY + 4, 10 + 12);
  const labels = ['pl2', 'sg2', 'sl2'];
</script>

<Frame view={[-250, -226, 530, 353]} grain={false} name="scene-sources">
  {#snippet children(uid)}
    <defs>
      <radialGradient id="{uid}-glow"><stop offset="0" class="sa1" stop-opacity="1" /><stop offset="1" class="sa1" stop-opacity="0" /></radialGradient>
    </defs>
    <ellipse class="shd" opacity="0.1" cx="10" cy="74" rx="220" ry="60" />
    <Prism shape={rect(-176, -118, 330, 168)} z={-14} h={14} ramp="sl" top="flr" band={8} bandClass="sl1" />
    {#each kiosks as k, i (i)}
      <Box x={k.x - 13} y={KY - 9} w={26} d={18} h={44} ramp={k.ramp} shadow={14}>
        {#snippet onLeft()}
          <rect class="ppr" x="4" y="6" width="18" height="16" rx="2" />
          {#if k.sign === 'tag'}<path class="pl2" d="M8 11 h7 l4 3 l-4 3 h-7z" /><circle class="ppr" cx="10.4" cy="14" r="1.2" />
          {:else if k.sign === 'lens'}<circle class="sl3 ln" cx="12" cy="13" r="3.6" stroke-width="1.8" /><path class="sl3 ln" stroke-width="2" d="M14.6 15.6 l3.4 3.4" />
          {:else if k.sign === 'flame'}<path class="rd2" d="M13 20 c-4 0 -6 -3 -5 -6 c1 -2 2 -2 2 -5 c3 2 3 4 3 5 c1 -1 1 -2 1 -3 c2 2 3 4 3 5 c0 2 -1 4 -4 4z" />
          {:else if k.sign === 'bars'}<rect class="sg2" x="7" y="15" width="3" height="5" /><rect class="sg2" x="11.5" y="12" width="3" height="8" /><rect class="sg3" x="16" y="9" width="3" height="11" />
          {:else}<path class="sl3" d="M7 11 l6 -3 l6 3z" /><rect class="sl3" x="8" y="12" width="2" height="6" /><rect class="sl3" x="12" y="12" width="2" height="6" /><rect class="sl3" x="16" y="12" width="2" height="6" /><rect class="sl3" x="7" y="18" width="12" height="2" />{/if}
        {/snippet}
      </Box>
      {@const lp = P(k.x, KY, 54)}
      <path class="sl3 ln" stroke-width="2" d="M{at(k.x, KY, 44)} L{at(k.x, KY, 51)}" />
      <circle class="sl2" cx={lp[0]} cy={lp[1]} r="3.6" />
      <g data-k="sr-lamp{i + 1}" opacity="0.2"><circle cx={lp[0]} cy={lp[1]} r="10" fill="url(#{uid}-glow)" /><circle class="sa2" cx={lp[0]} cy={lp[1]} r="3.6" /></g>
    {/each}
    <!-- the listing machine -->
    <g transform="translate({at(HX, HY, 0)})"><Hopper /></g>
    <Belt {belt} />
    <!-- the new finds, each tagged as it lands: a label in its colour and the paper slip that says why it was found -->
    {#each [2, 1, 0] as i (i)}
      <g data-k="sr-c{i + 1}" style="transform-box: view-box; transform-origin: 0px 0px; opacity: 0">
        <Coin x={c0[0]} y={c0[1]} r={12} tone={i === 1 ? 'gold' : 'pale'} />
        <g transform="translate({c0[0] + 4} {c0[1] - 14})">
          <g data-k="sr-tag{i + 1}" style="transform-box: view-box; transform-origin: 0px 0px; scale: 0">
            <path class="ink ln" stroke-width="1" d="M0 0 L8 -12" />
            <g transform="translate(8 -12) rotate(-14)">
              <path class={labels[i]} d="M0 -5 h14 l4 5 l-4 5 h-14z" /><circle class="ppr" cx="3.4" cy="0" r="1.4" />
            </g>
            <g transform="translate(-14 -20) rotate(8)">
              <rect class="ppr" x="0" y="-6" width="16" height="12" rx="1.4" /><path class="sl2 ln" stroke-width="1.2" d="M3 -2 h10 M3 2 h7" />
            </g>
          </g>
        </g>
      </g>
    {/each}
  {/snippet}
</Frame>
