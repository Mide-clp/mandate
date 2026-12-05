<!--
  IsoBox: one lit box in the isometric direction. Three faces from one ramp (top highlight, left base, right shade),
  a warm rim along the two lit top edges, an optional cast shadow falling along +x, and snippets to paint onto the
  left or right face (drawn in face space through iso.ts's LEFT and RIGHT matrices).
  Props: x, y, z, w (along x), d (along y), h (height), ramp (palette prefix: sa, sg, sl, pl, rd, ppr), shadow (length
  of the cast shadow in iso units, 0 for none), rim (draw the lit edge), onLeft and onRight snippets.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { P, pts, LEFT, RIGHT } from './iso';
  let { x, y, z = 0, w, d, h, ramp, shadow = 0, rim = true, top, onLeft, onRight }: {
    x: number; y: number; z?: number; w: number; d: number; h: number; ramp: string; shadow?: number; rim?: boolean;
    top?: string; onLeft?: Snippet; onRight?: Snippet;
  } = $props();
  const one = $derived(ramp === 'ppr' ? ['ppr', 'gnd', 'flr'] : [`${ramp}1`, `${ramp}2`, `${ramp}3`]);
  const z1 = $derived(z + h);
</script>

{#if shadow}
  <polygon class="shd" opacity="0.14" points={pts(P(x, y, z), P(x + w + shadow, y, z), P(x + w + shadow, y + d, z), P(x, y + d, z))} />
{/if}
<polygon class={top ?? one[0]} points={pts(P(x, y, z1), P(x + w, y, z1), P(x + w, y + d, z1), P(x, y + d, z1))} />
<polygon class={one[1]} points={pts(P(x, y + d, z1), P(x + w, y + d, z1), P(x + w, y + d, z), P(x, y + d, z))} />
<polygon class={one[2]} points={pts(P(x + w, y, z1), P(x + w, y + d, z1), P(x + w, y + d, z), P(x + w, y, z))} />
{#if rim}
  <polyline class="kl" stroke-width="1.2" opacity="0.85" points={pts(P(x, y + d, z1), P(x + w, y + d, z1), P(x + w, y, z1))} />
{/if}
{#if onLeft}<g transform={LEFT(x, y + d, z1)}>{@render onLeft()}</g>{/if}
{#if onRight}<g transform={RIGHT(x + w, y + d, z1)}>{@render onRight()}</g>{/if}
