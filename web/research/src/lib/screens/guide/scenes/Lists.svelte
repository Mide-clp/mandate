<!--
  Scene: your lists. A watch board stands on the floor with nine cards on it, mixed: coins, protocols and stocks, each
  with its coloured tab. Group by: the cards slide into three piles by their tab and each pile gets its header. Then
  Select to research: three cards in one pile are ticked, and the Research button under the board lights. Beside the
  board, leaning on its stand, the asset's Identity card: its picture, the full address, links.
  Moving parts (data-k): ls-card1-9, ls-head1-3, ls-tick1-3, ls-go.
  Still (reduced motion): grouped, three ticked, the button lit.
-->
<script module lang="ts">
  import { Timeline } from '../film/motion';
  export const COLS = ['pl', 'sg', 'sl'];
  // Card i has tab COLS[tone[i]]; it starts in slot i of a 3 by 3 grid and ends in its tone's column.
  export const tone = [0, 1, 2, 2, 0, 1, 1, 2, 0];
  const slot = (k: number) => ({ u: 12 + (k % 3) * 64, v: 24 + Math.floor(k / 3) * 28 });
  const order = tone.map((t, i) => tone.slice(0, i).filter((x) => x === t).length);
  export const START = tone.map((_, i) => slot(i));
  const END = tone.map((t, i) => ({ u: 12 + t * 64, v: 24 + order[i] * 28 }));
  const L = 9;
  const tl = new Timeline(L);
  tone.forEach((_, i) => {
    const d = { x: END[i].u - START[i].u, y: END[i].v - START[i].v }, t = 0.8 + i * 0.12;
    tl.keys(`ls-card${i + 1}`, [[0, { x: 0, y: 0 }], [t, { x: 0, y: 0 }, 'io'], [t + 0.9, d], [8.2, d, 'io'], [8.8, { x: 0, y: 0 }]]);
  });
  for (let c = 1; c <= 3; c++) tl.keys(`ls-head${c}`, [[0, { o: 0 }], [2.4 + c * 0.1, { o: 0 }, 'out'], [2.8 + c * 0.1, { o: 1 }], [8.2, { o: 1 }, 'io'], [8.5, { o: 0 }]]);
  for (let j = 1; j <= 3; j++) tl.keys(`ls-tick${j}`, [[0, { s: 0 }], [3.6 + j * 0.35, { s: 0 }, 'back'], [3.9 + j * 0.35, { s: 1 }], [8.2, { s: 1 }, 'io'], [8.5, { s: 0 }]]);
  tl.keys('ls-go', [[0, { o: 0.25 }], [5.3, { o: 0.25 }, 'out'], [5.6, { o: 1 }], [8.2, { o: 1 }, 'io'], [8.5, { o: 0.25 }]]);
  export const MOTION = { length: L, tracks: tl.tracks(), still: 7 };
  /** The ticked cards: the sage pile's three. */
  export const TICKED = tone.map((t, i) => (t === 1 ? i : -1)).filter((i) => i >= 0);
  export const ENDS = END;
</script>

<script lang="ts">
  import Frame from '../kit/Frame.svelte';
  import Prism from '../kit/Prism.svelte';
  import Box from '../kit/Box.svelte';
  import Coin from '../kit/Coin.svelte';
  import Person from '../kit/Person.svelte';
  import { cast } from '../kit/cast';
  import { P, at, rect, LEFT } from '../kit/iso';
  const kinds = ['coin', 'proto', 'stock'];
</script>

<Frame view={[-236, -250, 470, 313]} grain={false} name="scene-lists">
    <ellipse class="shd" opacity="0.1" cx="0" cy="56" rx="200" ry="50" />
    <Prism shape={rect(-176, -86, 286, 140)} z={-14} h={14} ramp="sg" top="flr" band={8} bandClass="sg1" />
    <!-- the board's legs and the board: cards on its front face -->
    {#each [-120, 70] as lx (lx)}<Box x={lx} y={-58} w={8} d={6} h={16} ramp="sl" rim={false} />{/each}
    <Box x={-128} y={-64} z={16} w={210} d={10} h={128} ramp="sa" shadow={28}>
      {#snippet onLeft()}
        <rect class="ppr" x="6" y="6" width="198" height="116" rx="4" />
        {#each COLS as c, k (c)}
          <rect data-k="ls-head{k + 1}" class="{c}2" x={12 + k * 64} y="12" width="56" height="7" rx="3.5" opacity="0" />
        {/each}
        {#each tone as t, i (i)}
          <g data-k="ls-card{i + 1}" style="transform-box: view-box; transform-origin: 0px 0px">
            <g transform="translate({START[i].u} {START[i].v})">
              <rect class="shd" opacity="0.14" x="1.4" y="1.8" width="56" height="24" rx="2" />
              <rect class="gnd" x="0" y="0" width="56" height="24" rx="2" />
              <rect class="{COLS[t]}2" x="0" y="0" width="5" height="24" rx="2" />
              {#if kinds[t] === 'coin'}<g transform="translate(15 12)"><Coin r={6} view="face" tone={i % 2 ? 'gold' : 'pale'} /></g>
              {:else if kinds[t] === 'proto'}<path class="sg3" d="M10 18 l5 -8 l5 8z" /><circle class="sg2" cx="15" cy="16" r="2" />
              {:else}<rect class="sl2" x="9" y="13" width="3" height="7" /><rect class="sl2" x="13.5" y="10" width="3" height="10" /><rect class="sl3" x="18" y="7" width="3" height="13" />{/if}
              <path class="sl2 ln" stroke-width="1.6" d="M26 10 h22 M26 16 h15" />
              {#if TICKED.includes(i)}
                {@const j = TICKED.indexOf(i)}
                <g data-k="ls-tick{j + 1}" style="transform-box: fill-box; transform-origin: center; scale: 0">
                  <circle class="sg2" cx="50" cy="18" r="5" /><path class="ppr ln" stroke-width="1.6" d="M47.6 18 l1.8 1.8 l3 -3.4" />
                </g>
              {/if}
            </g>
          </g>
        {/each}
        <!-- Research the ticked ones -->
        <g data-k="ls-go" opacity="0.25"><rect class="sg2" x="72" y="108" width="68" height="11" rx="5.5" /><circle class="ppr ln" cx="84" cy="113.5" r="2.6" stroke-width="1.4" /><path class="ppr ln" stroke-width="1.4" d="M86 115.5 l2 2 M94 113.5 h36" /></g>
      {/snippet}
    </Box>
    <!-- you, choosing -->
    <Person {...cast.you} x={P(-150, 6)[0]} y={P(-150, 6)[1]} scale={0.58} dir={1} armN={[10, -92, 22, -108]} armF={[16, -88, 20, -80]} />
    <!-- the Identity card on its stand -->
    <g transform="translate({at(70, 26, 0)})">
      <Box x={-10} y={-6} w={20} d={12} h={8} ramp="sl" shadow={10} />
      <g transform="{LEFT(-30, 6, 8)} translate(0 -50)">
        <rect class="shd" opacity="0.16" x="2" y="3" width="64" height="44" rx="4" />
        <rect class="ppr" x="0" y="0" width="64" height="44" rx="4" />
        <rect class="sl1" x="0" y="0" width="64" height="9" rx="4" />
        <rect class="sa1" x="5" y="14" width="18" height="20" rx="2" />
        <g transform="translate(14 24)"><Coin r={7} view="face" /></g>
        <path class="sl2 ln" stroke-width="1.6" d="M28 16 h30 M28 22 h22" />
        <rect class="ink" x="28" y="27" width="30" height="5" rx="1" opacity="0.8" />
        <path class="sl3 ln" stroke-width="1.6" d="M6 40 a3 3 0 0 1 0 -4 l3 -3 a3 3 0 0 1 4 4 M14 37 a3 3 0 0 1 0 4 l-3 3" transform="translate(0 -2)" />
        <circle class="sg2" cx="56" cy="39" r="3" />
      </g>
    </g>
</Frame>
