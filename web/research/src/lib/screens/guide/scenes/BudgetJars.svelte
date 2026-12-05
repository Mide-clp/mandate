<!--
  Scene: a budget for each AI step. The daily cap is the big tank on the left; a pipe runs from it over a row of
  smaller jars, one per AI step (Scouting, Deep research, Portfolio jobs, Themes when it has one), each with a red
  line at its own budget. When the mandate answers, each jar shows how much of its budget today's spend has used
  (live.stages: spent_usd against budget_usd); a step that reached its budget has its valve shut and a clock on its lid:
  it is waiting for the budget day to reset while the others keep filling. Before the mandate answers, the jars stand
  at even example levels. No figure is drawn: the words beside it carry the numbers.
  Moving parts (data-k): bj-fill{i} (each jar's level), bj-drop{i} (a coin falling into it), bj-tank (the tank's level).
  Props: jars ({ level 0..1, full }[]; one to five).
  Still (reduced motion): every jar at its level, the full one shut.
-->
<script module lang="ts">
  import { Timeline } from '../film/motion';
  export type Jar = { level: number; full: boolean };
  export const H = 66; // a jar's height in world units, so a level is a translate of the fill
  /** The jars' motion: each open jar fills to its level with a coin dropping in, staggered; the tank goes down a little. */
  export function budgetMotion(jars: Jar[]) {
    const L = 8;
    const tl = new Timeline(L);
    jars.forEach((j, i) => {
      const lv = Math.max(0.04, Math.min(1, j.level));
      const t0 = 0.4 + i * 0.5;
      tl.keys(`bj-fill${i}`, [[0, { y: H }], [t0, { y: H }, 'io'], [t0 + 1.6, { y: H * (1 - lv) }], [7.2, { y: H * (1 - lv) }, 'io'], [7.8, { y: H }]]);
      if (!j.full) {
        const d0 = t0 + 2.2;
        tl.keys(`bj-drop${i}`, [[0, { y: 0, o: 0 }], [d0, { y: 0, o: 0 }, 'out'], [d0 + 0.12, { o: 1 }], [d0, { y: 0 }, 'in'], [d0 + 0.6, { y: 60 }], [d0 + 0.62, { o: 0 }], [L, { y: 60, o: 0 }]]);
      }
    });
    tl.keys('bj-tank', [[0, { y: 0 }], [0.4, { y: 0 }, 'io'], [3.6, { y: 14 }], [7.2, { y: 14 }, 'io'], [7.8, { y: 0 }]]);
    return { length: L, tracks: tl.tracks(), still: 6 };
  }
</script>

<script lang="ts">
  import Frame from '../kit/Frame.svelte';
  import Prism from '../kit/Prism.svelte';
  import Coin from '../kit/Coin.svelte';
  import { P, rect } from '../kit/iso';
  let { jars }: { jars: Jar[] } = $props();
  const n = $derived(Math.max(1, Math.min(5, jars.length)));
  const gap = $derived(n > 4 ? 56 : 66);
  const xs = $derived(Array.from({ length: n }, (_, i) => -40 + i * gap));
  const PY = 30; // the jars' row, along y
  const PZ = 128; // the pipe's height
  const TX = -110; // the tank, at the row's left end
  const R = 20;
</script>

<Frame view={[-262, -214, 510, 340]} grain={false} name="scene-budgets">
  {#snippet children(uid)}
    <defs>
      <linearGradient id="{uid}-glass" x1="0" x2="1"><stop offset="0" class="sl1" stop-opacity="0.7" /><stop offset="0.3" class="lit" stop-opacity="0.45" /><stop offset="1" class="sl2" stop-opacity="0.45" /></linearGradient>
      <linearGradient id="{uid}-pipe" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sl1" /><stop offset="1" class="sl3" /></linearGradient>
    </defs>
    <ellipse class="shd" opacity="0.1" cx="-20" cy="84" rx="230" ry="56" />
    <Prism shape={rect(-164, -16, 344, 94)} z={-14} h={14} ramp="sg" top="flr" band={8} bandClass="sg1" />
    <!-- the daily cap: the big tank -->
    {@const tc = P(TX, PY, 0)}
    <g transform="translate({tc[0]} {tc[1]})">
      <ellipse class="shd" opacity="0.16" cx="18" cy="6" rx="46" ry="18" />
      <clipPath id="{uid}-tank"><path d="M-38 0 V-96 a38 19 0 0 0 76 0 V0 a38 19 0 0 1 -76 0z" /></clipPath>
      <g clip-path="url(#{uid}-tank)">
        <g data-k="bj-tank" style="transform-box: view-box; transform-origin: 0px 0px">
          {#each [0, 8, 16, 24, 32, 40, 48, 56, 64] as k (k)}
            <path class="sa3" d="M-36 {-k} v-5 a36 18 0 0 0 72 0 v5 a36 18 0 0 1 -72 0z" />
            <ellipse class="sa2" cx="0" cy={-k - 5} rx="36" ry="18" />
          {/each}
          <ellipse class="sa1 ln" cx="0" cy="-69" rx="26" ry="13" stroke-width="1.4" />
        </g>
      </g>
      <path d="M-38 0 V-96 a38 19 0 0 0 76 0 V0 a38 19 0 0 1 -76 0z" fill="url(#{uid}-glass)" />
      <path class="rd2 ln" stroke-width="2.4" stroke-dasharray="6 4" d="M-38 -84 a38 19 0 0 0 76 0" />
      <ellipse class="sl1 ln" cx="0" cy="-96" rx="38" ry="19" stroke-width="2.6" />
      <path class="lit ln" stroke-width="3.4" opacity="0.8" d="M-28 -10 V-78" />
      <!-- its tap, up into the pipe -->
      <rect class="sl3" x="-5" y="-120" width="10" height="26" rx="3" />
    </g>
    <!-- the pipe over the jars -->
    {@const pa = P(TX, PY, PZ)}
    {@const pb = P(xs[n - 1] + 10, PY, PZ)}
    <path class="sl3 ln" stroke-width="9" d="M{tc[0]} {tc[1] - 110} V{pa[1]} L{pb[0]} {pb[1]}" />
    <path class="sl1 ln" stroke-width="3" opacity="0.8" d="M{pa[0]} {pa[1] - 2.5} L{pb[0]} {pb[1] - 2.5}" />
    {#each xs as x, i (i)}
      {@const j = jars[i]}
      {@const c = P(x, PY, 0)}
      {@const top = P(x, PY, PZ)}
      <!-- the drop pipe and its valve -->
      <path class="sl3 ln" stroke-width="6" d="M{top[0]} {top[1]} V{c[1] - H - 10}" />
      <g transform="translate({top[0]} {top[1] + 14})">
        <rect class={j?.full ? 'rd2' : 'sg2'} x="-8" y="-4" width="16" height="8" rx="3" />
        <rect class={j?.full ? 'rd3' : 'sg3'} x="-2" y="-10" width="4" height="6" rx="1.4" transform={j?.full ? 'rotate(90 0 -4)' : ''} />
      </g>
      <g data-k="bj-drop{i}" style="transform-box: view-box; transform-origin: 0px 0px" opacity="0">
        <Coin x={c[0]} y={top[1] + 30} r={7} view="face" />
      </g>
      <!-- the jar: glass, its fill clipped to it, the red line at its budget -->
      <g transform="translate({c[0]} {c[1]})">
        <ellipse class="shd" opacity="0.16" cx="10" cy="4" rx={R + 8} ry="10" />
        <clipPath id="{uid}-jar{i}"><path d="M{-R} 0 V{-H} a{R} {R / 2} 0 0 0 {R * 2} 0 V0 a{R} {R / 2} 0 0 1 {-R * 2} 0z" /></clipPath>
        <g clip-path="url(#{uid}-jar{i})">
          <g data-k="bj-fill{i}" style="transform-box: view-box; transform-origin: 0px 0px; translate: 0 {H * (1 - Math.max(0.04, Math.min(1, j?.level ?? 0.5)))}px">
            {#each Array.from({ length: 12 }, (_, k) => k * 6) as k (k)}
              <path class="sa3" d="M{-R + 2} {-k} v-4 a{R - 2} {(R - 2) / 2} 0 0 0 {(R - 2) * 2} 0 v4 a{R - 2} {(R - 2) / 2} 0 0 1 {-(R - 2) * 2} 0z" />
              <ellipse class="sa2" cx="0" cy={-k - 4} rx={R - 2} ry={(R - 2) / 2} />
            {/each}
          </g>
        </g>
        <path d="M{-R} 0 V{-H} a{R} {R / 2} 0 0 0 {R * 2} 0 V0 a{R} {R / 2} 0 0 1 {-R * 2} 0z" fill="url(#{uid}-glass)" />
        <path class="rd2 ln" stroke-width="2" stroke-dasharray="4 3" d="M{-R} {-H + 8} a{R} {R / 2} 0 0 0 {R * 2} 0" />
        <ellipse class="sl1 ln" cx="0" cy={-H} rx={R} ry={R / 2} stroke-width="2.2" />
        <path class="lit ln" stroke-width="2.6" opacity="0.8" d="M{-R + 6} -6 V{-H + 12}" />
        {#if j?.full}
          <!-- shut for today: a lid and a clock -->
          <ellipse class="sl3" cx="0" cy={-H - 2} rx={R + 2} ry={R / 2 + 1} />
          <ellipse class="sl2" cx="0" cy={-H - 5} rx={R + 1} ry={R / 2} />
          <g transform="translate({R + 4} {-H - 8})">
            <circle class="ppr" r="9" /><circle class="sa3 ln" r="9" stroke-width="1.6" />
            <path class="ink ln" stroke-width="1.8" d="M0 0 V-5 M0 0 l4 2" />
          </g>
        {/if}
      </g>
    {/each}
  {/snippet}
</Frame>
