<!--
  Scene: the asset page, as a stack of sheets lifted apart so you can see its order. On top, the market: the price
  line and its figures. Under it, why it was found: the feed's tag and the Scout's slip. Then what the checks said:
  the safety lamps and the Scout's rating. Then the research: the report beside its dial. At the bottom, what you can
  do: Watch, Reject, Research this. The stack rises apart sheet by sheet, holds, and settles.
  Moving parts (data-k): al-1..al-5 (the sheets, bottom to top), al-line (the price line drawing on).
  Still (reduced motion): the sheets apart, every layer readable.
-->
<script module lang="ts">
  import { Timeline } from '../film/motion';
  export const GAP = 44; // how far apart the sheets lift, on screen
  const L = 8;
  const tl = new Timeline(L);
  for (let i = 1; i <= 5; i++) {
    const t = 0.5 + (5 - i) * 0.18;
    tl.keys(`al-${i}`, [[0, { y: 0 }], [t, { y: 0 }, 'back'], [t + 0.8, { y: -(i - 1) * GAP }], [6.6, { y: -(i - 1) * GAP }, 'io'], [7.5, { y: 0 }]]);
  }
  tl.keys('al-line', [[0, { dash: 220 }], [1.6, { dash: 220 }, 'io'], [3.0, { dash: 0 }], [6.6, { dash: 0 }, 'io'], [7.4, { dash: 220 }]]);
  export const MOTION = { length: L, tracks: tl.tracks(), still: 5 };
</script>

<script lang="ts">
  import Frame from '../kit/Frame.svelte';
  import Prism from '../kit/Prism.svelte';
  import Coin from '../kit/Coin.svelte';
  import { TOP, rect } from '../kit/iso';
  const W = 150, D = 104, X = -75, Y = -52;
  // Bottom (1) to top (5): actions, research, checks, found, market. Each sheet rests 6 units above the one below.
  // A lifted sheet shows its front edge under the one above, so each lower sheet keeps its drawing in its front part
  // (high u + v), where it stays in view.
  const sheets = [
    { k: 1, ramp: 'pl' }, { k: 2, ramp: 'sl' }, { k: 3, ramp: 'sg' }, { k: 4, ramp: 'sa' }, { k: 5, ramp: 'sl' },
  ];
</script>

<Frame view={[-244, -290, 488, 325]} grain={false} name="scene-asset">
    <ellipse class="shd" opacity="0.14" cx="4" cy="24" rx="140" ry="48" />
    {#each sheets as s (s.k)}
      {@const z = (s.k - 1) * 6}
      <g data-k="al-{s.k}" style="transform-box: view-box; transform-origin: 0px 0px">
        <Prism shape={rect(X, Y, W, D)} z={z} h={4} ramp={s.ramp} top="ppr" band={4} bandClass="{s.ramp}1" />
        <g transform={TOP(X, Y, z + 4)}>
          {#if s.k === 5}
            <!-- the market: price, the line, the figures -->
            <rect class="sl1" x="10" y="10" width="40" height="11" rx="2" />
            <path class="sl1" d="M10 88 L32 72 L52 78 L76 56 L96 62 L118 38 L138 44 V96 H10z" opacity="0.6" />
            <path data-k="al-line" class="sl3 ln" stroke-width="3" stroke-dasharray="220" d="M10 88 L32 72 L52 78 L76 56 L96 62 L118 38 L138 44" />
            <path class="sl2 ln" stroke-width="2" d="M60 13 h30 M60 19 h20 M100 13 h38 M100 19 h26" />
          {:else if s.k === 4}
            <!-- why it was found: the feed's tag, the Scout's slip and the coin -->
            <g transform="translate(18 80)"><Coin r={12} view="face" /></g>
            <path class="pl2" d="M40 70 h40 l10 10 l-10 10 h-40z" /><circle class="ppr" cx="48" cy="80" r="3" />
            <rect class="sg1" x="96" y="54" width="46" height="40" rx="3" /><path class="sg3 ln" stroke-width="2" d="M102 64 h34 M102 72 h26 M102 80 h30" />
          {:else if s.k === 3}
            <!-- what the checks said: the safety lamps and the Scout's rating -->
            {#each [0, 1, 2, 3] as i (i)}<circle class="sg2" cx={20 + i * 18} cy="84" r="6" /><path class="ppr ln" stroke-width="1.8" d="M{17 + i * 18} 84 l2 2 l4 -4.4" />{/each}
            {#each [0, 1, 2] as i (i)}<rect class={i < 2 ? 'sa2' : 'sl1'} x={98 + i * 16} y="56" width="12" height="36" rx="3" />{/each}
          {:else if s.k === 2}
            <!-- the research: the report and its dial -->
            <rect class="ppr" x="14" y="50" width="70" height="48" rx="3" /><rect class="sl1" x="14" y="50" width="70" height="10" rx="3" />
            <path class="sl2 ln" stroke-width="2" d="M22 68 h52 M22 76 h46 M22 84 h50" />
            <circle class="sl1" cx="116" cy="74" r="24" /><path class="sa2" d="M116 74 L116 50 A24 24 0 0 1 139 67z" />
            <path class="ink ln" stroke-width="3" d="M116 74 L133 60" /><circle class="ink" cx="116" cy="74" r="3.4" />
          {:else}
            <!-- what you can do: Watch, Reject, Research this -->
            {#each [['sl', 14], ['rd', 58], ['sg', 102]] as [r, x] (x)}
              <rect class="{r}2" x={x as number} y="58" width="36" height="34" rx="6" />
              <rect class="{r}1" x={x as number} y="58" width="36" height="8" rx="4" opacity="0.7" />
            {/each}
          {/if}
        </g>
      </g>
    {/each}
</Frame>
