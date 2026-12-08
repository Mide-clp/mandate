<!--
  World: the workshop of the Guide. It shows each station on its platform, the belts between them and the coin that
  we follow. It is drawn in world space (world.ts), so a camera can frame any part of it.
  The paint order is from back to front: the ground shadows, the back layers of the stations in depth order with the
  belts, the coin layer, then the front layers of the stations (the parts that the coin goes behind).
  To render only some stations (only) keeps one framed still image light.
  Props: only (station ids to draw; all by default), coin (snippet for the coin layer: the hero coin and extras of the film).
  Hooks: [data-world], [data-station={id}], [data-cull={id}] on each group of a station (its shadow, its back layer
  with its belts, its front layer). Thus the film can stop the paint of stations that its camera cannot see.
-->
<script lang="ts">
  import type { Component, Snippet } from 'svelte';
  import Belt from './Belt.svelte';
  import Dock from './stations/Dock.svelte';
  import Checkpoint from './stations/Checkpoint.svelte';
  import Hub from './stations/Hub.svelte';
  import Rating from './stations/Rating.svelte';
  import Office from './stations/Office.svelte';
  import Watch from './stations/Watch.svelte';
  import Deck from './stations/Deck.svelte';
  import Tube from './Tube.svelte';
  import { ST, BELTS, TUBE, WALK, centre, type StationId } from './world';
  let { only, coin }: { only?: StationId[]; coin?: Snippet } = $props();
  const uid = $props.id();
  const DRAW: Partial<Record<StationId, Component<{ layer?: 'back' | 'front' }>>> = { dock: Dock, check: Checkpoint, hub: Hub, rating: Rating, office: Office, watch: Watch, deck: Deck };
  // Back to front: a station farther from the viewer (smaller x + y) is painted first.
  const order = (Object.keys(ST) as StationId[]).sort((a, b) => ST[a][0] + ST[a][1] - (ST[b][0] + ST[b][1]));
  const shown = $derived(order.filter((s) => (!only || only.includes(s)) && DRAW[s]));
  // A belt is drawn with the station where it starts, immediately before the back layer of that station.
  const beltsOf = (s: StationId) => BELTS.filter((b) => nearest(b.a) === s);
  function nearest(p: number[]): StationId {
    let best: StationId = 'dock', d = Infinity;
    for (const s of Object.keys(ST) as StationId[]) { const q = ST[s]; const e = Math.hypot(q[0] - p[0], q[1] - p[1]); if (e < d) { d = e; best = s; } }
    return best;
  }
</script>

<g data-world>
  <defs>
    <radialGradient id="{uid}-ground"><stop offset="0" class="shd" stop-opacity="0.16" /><stop offset="0.6" class="shd" stop-opacity="0.07" /><stop offset="1" class="shd" stop-opacity="0" /></radialGradient>
  </defs>
  {#each shown as s (s)}
    {@const c = centre(s)}
    <ellipse data-cull={s} fill="url(#{uid}-ground)" cx={c[0] + 30} cy={c[1] + 84 + ST[s][2]} rx="220" ry="70" />
  {/each}
  {#each shown as s (s)}
    {@const c = centre(s)}
    {@const D = DRAW[s]!}
    <g data-cull={s}>
      <g data-station={s} transform="translate({c[0]} {c[1]})"><D layer="back" /></g>
      {#each beltsOf(s) as b (b.id)}<Belt belt={b} />{/each}
      {#if s === 'deck' && (!only || only.includes('watch'))}<Belt belt={WALK} walk />{/if}
    </g>
  {/each}
  {#if coin}<g data-coins>{@render coin()}</g>{/if}
  {#each shown as s (s)}
    {@const c = centre(s)}
    {@const D = DRAW[s]!}
    <g data-cull={s} transform="translate({c[0]} {c[1]})"><D layer="front" /></g>
  {/each}
  {#if !only || only.includes('rating') || only.includes('office')}<Tube path={TUBE} />{/if}
</g>
