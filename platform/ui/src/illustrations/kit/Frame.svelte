<!--
  Frame: one drawing in the isometric kit of the Guide. It is an inline SVG that scales to its box.
  It is decorative, because the words next to it say the same.
  The illustration palette (palette.css) paints it. Thus night is the same drawing with different light.
  It has the shared filters, named from the unique id of the frame:
    grain: a fine speckle, clipped to the painted shapes and weighted by how dark each shape is. Pale paper stays clean.
    soft: a blurred cast shadow, with light from the top left.
    lift: a near shadow.
    blur.
  Props: view ([x, y, w, h] of the drawing), grain (default true), fit (preserveAspectRatio), name (the data-pic hook),
  x, y, width, height (to nest the frame inside another drawing), children (gets the uid for its own gradient ids).
  The viewBox always starts at 0 0, and the drawing moves into it.
  Thus the transform-origin of a moving part (resolved against the view box) is the same point in each frame.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import './palette.css';
  let { view, grain = true, fit = 'xMidYMid meet', name, x, y, width, height, children }: {
    view: [number, number, number, number]; grain?: boolean; fit?: string; name?: string; x?: number; y?: number; width?: number; height?: number;
    children: Snippet<[string]>;
  } = $props();
  const uid = $props.id();
</script>

<svg class="frame" class:nested={width !== undefined} data-illo data-pic={name} viewBox="0 0 {view[2]} {view[3]}" preserveAspectRatio={fit} {x} {y} {width} {height} aria-hidden="true" focusable="false">
  <defs>
    <filter id="{uid}-grain" x="0" y="0" width="100%" height="100%" color-interpolation-filters="sRGB">
      <feTurbulence type="fractalNoise" baseFrequency="0.95" numOctaves="2" seed="7" stitchTiles="stitch" result="noise" />
      <feColorMatrix in="noise" type="matrix" values="0 0 0 0 0  0 0 0 0 0  0 0 0 0 0  3 0 0 0 -1.4" result="speck" />
      <feColorMatrix in="SourceGraphic" type="luminanceToAlpha" result="lum" />
      <feComponentTransfer in="lum" result="dark"><feFuncA type="linear" slope="-1.15" intercept="1.05" /></feComponentTransfer>
      <feComposite in="speck" in2="dark" operator="arithmetic" k1="1" result="weighted" />
      <feComposite in="weighted" in2="SourceGraphic" operator="in" result="clip" />
      <feComponentTransfer in="clip" result="soft"><feFuncA type="linear" slope="0.3" /></feComponentTransfer>
      <feMerge><feMergeNode in="SourceGraphic" /><feMergeNode in="soft" /></feMerge>
    </filter>
    <filter id="{uid}-soft" x="-30%" y="-30%" width="160%" height="170%"><feDropShadow class="drop" dx="4" dy="7" stdDeviation="6" /></filter>
    <filter id="{uid}-lift" x="-30%" y="-30%" width="160%" height="170%"><feDropShadow class="drop near" dx="2" dy="3" stdDeviation="2.5" /></filter>
    <filter id="{uid}-blur" x="-50%" y="-50%" width="200%" height="200%"><feGaussianBlur stdDeviation="8" /></filter>
  </defs>
  <g transform="translate({-view[0]} {-view[1]})">
    {#if grain}<g filter="url(#{uid}-grain)">{@render children(uid)}</g>{:else}{@render children(uid)}{/if}
  </g>
</svg>

<style>
  .frame:not(.nested) { display: block; width: 100%; height: 100%; max-width: 100%; overflow: hidden; }
</style>
