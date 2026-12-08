<!--
  Box: one lit box in the isometric kit. Three faces come from one ramp: top highlight, left base, right shade.
  A warm rim is along the two lit top edges. An optional cast shadow goes along +x.
  Snippets paint onto the left (+y) face, the right (+x) face or the top.
  Each snippet uses the flat space of its face: u right, v down, from the top-left corner of the face.
  Props: x, y, z, w (along x), d (along y), h, ramp (sa, sg, sl, pl, rd, or ppr for paper), top (fill class),
  shadow (length, 0 for none), rim, onLeft, onRight, onTop.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { P, pts, LEFT, RIGHT, TOP } from './iso';
  let { x, y, z = 0, w, d, h, ramp, top, shadow = 0, rim = true, onLeft, onRight, onTop }: {
    x: number; y: number; z?: number; w: number; d: number; h: number; ramp: string; top?: string; shadow?: number; rim?: boolean;
    onLeft?: Snippet; onRight?: Snippet; onTop?: Snippet;
  } = $props();
  const c = $derived(ramp === 'ppr' ? ['ppr', 'gnd', 'flr'] : ramp === 'ink' ? ['sl3', 'ink', 'ink'] : [`${ramp}1`, `${ramp}2`, `${ramp}3`]);
  const z1 = $derived(z + h);
</script>

{#if shadow}<polygon class="shd" opacity="0.13" points={pts(P(x, y, z), P(x + w + shadow, y, z), P(x + w + shadow, y + d, z), P(x, y + d, z))} />{/if}
<polygon class={top ?? c[0]} points={pts(P(x, y, z1), P(x + w, y, z1), P(x + w, y + d, z1), P(x, y + d, z1))} />
<polygon class={c[1]} points={pts(P(x, y + d, z1), P(x + w, y + d, z1), P(x + w, y + d, z), P(x, y + d, z))} />
<polygon class={c[2]} points={pts(P(x + w, y, z1), P(x + w, y + d, z1), P(x + w, y + d, z), P(x + w, y, z))} />
{#if rim}<polyline class="kl" stroke-width="1.2" opacity="0.8" points={pts(P(x, y + d, z1), P(x + w, y + d, z1), P(x + w, y, z1))} />{/if}
{#if onTop}<g transform={TOP(x, y, z1)}>{@render onTop()}</g>{/if}
{#if onLeft}<g transform={LEFT(x, y + d, z1)}>{@render onLeft()}</g>{/if}
{#if onRight}<g transform={RIGHT(x + w, y + d, z1)}>{@render onRight()}</g>{/if}
