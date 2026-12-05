<!--
  Stage: the film's picture, one inline SVG. A 1600 x 900 view (a phone crops it to the middle square) in which the
  camera (two moving groups, cam-z the zoom and cam-c the centre) frames the workshop (kit/World.svelte) and its coins,
  and over it the close-up card, a framed front-on scene that opens out of the spot the camera has closed in on.
  Every moving part carries data-k; the film's timeline (timeline.ts) animates them. With still set, the stage draws
  the film's frame at that moment instead (sampled from the same timeline, written as inline styles) and nothing
  moves. Decorative: the captions and the transcript say everything the picture shows.
  Props: still (seconds, for a storyboard frame), only (stations to draw, for a light still), onready (the root svg).
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import '../kit/palette.css';
  import World from '../kit/World.svelte';
  import Coin from '../kit/Coin.svelte';
  import Frame from '../kit/Frame.svelte';
  import Objection from '../kit/close/Objection.svelte';
  import Review from '../kit/close/Review.svelte';
  import Decide from '../kit/close/Decide.svelte';
  import { sparkle } from '../kit/shapes';
  import { COIN_R, type StationId } from '../kit/world';
  import { TRACKS, VIEW, CARD } from './timeline';
  import { paint } from './motion';
  let { still, only, onready }: { still?: number; only?: StationId[]; onready?: (svg: SVGSVGElement) => void } = $props();
  let svg = $state<SVGSVGElement>();
  const uid = $props.id();
  onMount(() => {
    if (!svg) return;
    if (still !== undefined) for (const tr of TRACKS) { const el = svg.querySelector<SVGElement>(`[data-k="${tr.k}"]`); if (el) paint(el, tr, still); }
    onready?.(svg);
  });
</script>

{#snippet coins()}
  {#each ['n1', 'n2', 'n3'] as k (k)}<g data-k={k} style="opacity: 0"><Coin r={10} tone="pale" /></g>{/each}
  <g data-k="bad" style="opacity: 0"><Coin r={COIN_R} tone="bad" /></g>
  <g data-k="hero" style="transform-box: view-box; transform-origin: 0px 0px">
    <Coin r={COIN_R} />
    <g data-k="hero-spark">
      <path class="sa2" d={sparkle(6)} transform="translate(-17 -16)" />
      <path class="lit" d={sparkle(4.4)} transform="translate(17 -20)" />
      <path class="sa1" d={sparkle(3.4)} transform="translate(20 -3)" />
    </g>
  </g>
{/snippet}

<svg bind:this={svg} class="stage" data-illo data-stage viewBox="0 0 {VIEW.w} {VIEW.h}" preserveAspectRatio="xMidYMid slice" aria-hidden="true" focusable="false">
  <rect class="sky" width={VIEW.w} height={VIEW.h} />
  <g transform="translate({VIEW.w / 2} {VIEW.h / 2})">
    <g data-k="cam-z" style="transform-box: view-box; transform-origin: 0px 0px">
      <g data-k="cam-c">
        <World {only} coin={coins} />
      </g>
    </g>
  </g>
  <rect data-k="night" class="night" width={VIEW.w} height={VIEW.h} style="opacity: 0" />
  <rect data-k="vdim" class="dim" width={VIEW.w} height={VIEW.h} style="opacity: 0" />
  <g transform="translate({VIEW.w / 2} {VIEW.h / 2})">
    <g data-k="vig" style="transform-box: view-box; transform-origin: 0px 0px; opacity: 0">
      <rect class="shd" opacity="0.18" x={-CARD.w / 2 + 12} y={-CARD.h / 2 + 16} width={CARD.w} height={CARD.h} rx="20" />
      <rect class="card" x={-CARD.w / 2} y={-CARD.h / 2} width={CARD.w} height={CARD.h} rx="20" />
      <clipPath id="{uid}-card"><rect x={-CARD.w / 2 + 6} y={-CARD.h / 2 + 6} width={CARD.w - 12} height={CARD.h - 12} rx="15" /></clipPath>
      <g clip-path="url(#{uid}-card)">
        <g data-k="v1"><Frame view={[0, 0, 480, 320]} x={-CARD.w / 2} y={-CARD.h / 2} width={CARD.w} height={CARD.h}><Objection /></Frame></g>
        <g data-k="v2" style="opacity: 0"><Frame view={[0, 0, 480, 320]} x={-CARD.w / 2} y={-CARD.h / 2} width={CARD.w} height={CARD.h}><Review /></Frame></g>
        <g data-k="v3" style="opacity: 0"><Frame view={[0, 0, 480, 320]} x={-CARD.w / 2} y={-CARD.h / 2} width={CARD.w} height={CARD.h}><Decide /></Frame></g>
      </g>
    </g>
  </g>
</svg>

<style>
  .stage { display: block; width: 100%; height: 100%; }
  .sky { fill: var(--bg-app); }
  .dim { fill: var(--illo-ground); fill-opacity: 0.62; }
  .night { fill: var(--illo-slate-3); mix-blend-mode: multiply; }
  .card { fill: var(--illo-ground); stroke: var(--illo-ink); stroke-width: 3; }
  :global(:root[data-theme="night"]) .card { stroke: var(--illo-slate-1); }
</style>
