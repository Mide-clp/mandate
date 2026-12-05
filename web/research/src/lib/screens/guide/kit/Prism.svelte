<!--
  Prism: a platform, plinth or drum in the isometric kit, from any footprint polygon in world units (a rectangle, an
  octagon, a circle drawn as a 40-gon, an L). The top takes the ramp's highlight (or `top`), each visible side is
  shaded by where it faces (a +y face the ramp's base, a +x face its shade, blended between, so a drum reads round),
  the lit top edges carry a warm rim, an optional band draws a border round the top, and an optional cast shadow
  falls along +x on the ground below.
  Props: shape (footprint), z (base height), h (height), ramp (sa, sg, sl, pl, rd), top (fill class for the top),
  band (border width) and bandClass, rim, shadow (length, 0 for none), children (drawn on the top, in screen space).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { P, pts } from './iso';
  import { inset, hull } from './shapes';
  type V = [number, number];
  let { shape, z = 0, h, ramp, top, band = 0, bandClass, rim = true, shadow = 0, children }: {
    shape: V[]; z?: number; h: number; ramp: string; top?: string; band?: number; bandClass?: string; rim?: boolean; shadow?: number; children?: Snippet;
  } = $props();
  const z1 = $derived(z + h);
  const signed = $derived(shape.reduce((s, [x, y], i) => { const [x2, y2] = shape[(i + 1) % shape.length]; return s + x * y2 - x2 * y; }, 0));
  const sides = $derived.by(() => {
    const out: { p: string; k: number; d: number; lit: boolean; a: V; b: V }[] = [];
    shape.forEach((a, i) => {
      const b = shape[(i + 1) % shape.length];
      const ex = b[0] - a[0], ey = b[1] - a[1], l = Math.hypot(ex, ey) || 1;
      let nx = ey / l, ny = -ex / l; // outward for a clockwise-on-screen polygon
      if (signed < 0) { nx = -nx; ny = -ny; }
      if (nx + ny <= 0.001) return;
      const k = Math.min(1, Math.max(0, ((nx - ny) / (Math.abs(nx) + Math.abs(ny))) * 0.5 + 0.5));
      out.push({ p: pts(P(a[0], a[1], z1), P(b[0], b[1], z1), P(b[0], b[1], z), P(a[0], a[1], z)), k, d: a[0] + a[1] + b[0] + b[1], lit: k < 0.75, a, b });
    });
    return out.sort((m, n) => m.d - n.d);
  });
  const topPts = $derived(pts(...shape.map(([x, y]) => P(x, y, z1))));
  const inner = $derived(band ? pts(...inset(shape, band).map(([x, y]) => P(x, y, z1))) : '');
  const shadowPts = $derived(shadow ? pts(...hull([...shape, ...shape.map(([x, y]) => [x + shadow, y] as V)]).map(([x, y]) => P(x, y, z))) : '');
</script>

{#if shadow}<polygon class="shd" opacity="0.13" points={shadowPts} />{/if}
{#each sides as s, i (i)}
  <polygon class="{ramp}2" points={s.p} />
  {#if s.k > 0.02}<polygon class="{ramp}3" opacity={s.k.toFixed(2)} points={s.p} />{/if}
{/each}
<polygon class={band ? (bandClass ?? `${ramp}1`) : (top ?? `${ramp}1`)} points={topPts} />
{#if band}<polygon class={top ?? `${ramp}1`} points={inner} />{/if}
{#if rim}
  {#each sides.filter((s) => s.lit) as s, i (i)}
    <polyline class="kl" stroke-width="1.2" opacity="0.8" points={pts(P(s.a[0], s.a[1], z1), P(s.b[0], s.b[1], z1))} />
  {/each}
{/if}
{#if children}{@render children()}{/if}
