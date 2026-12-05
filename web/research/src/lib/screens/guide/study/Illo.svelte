<!--
  Illo: the frame every style-study scene draws into (guide/study, /guide/styles only). A 480 x 320 drawing that scales
  to its column, the illustration palette as fill classes (every colour a token from tokens/illustration.tokens.json,
  so night is the same drawing re-lit), and the shared filters: grain (speckle clipped to the painted shapes) and soft
  (a blurred cast shadow, light from the top left). Decorative: the caption beside it says the same thing.
  Palette classes, each sets fill, stop-color and color (add ln to stroke in that colour instead): ink ppr gnd flr lit shd, sa1-3 sand, sg1-3 sage, sl1-3 slate,
  pl1-3 plum, rd1-3 red, sk1-3 skin. Line classes: k (ink stroke), kl (light stroke), kp (paper stroke).
  Props: kind (iso, flat, layer), live (the animated sample: CSS idle loops run, only without reduced motion).
  The children snippet receives the frame's unique id, for its own gradient ids.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  let { kind, live = false, children }: { kind: 'iso' | 'flat' | 'layer'; live?: boolean; children: Snippet<[string]> } = $props();
  const uid = $props.id();
</script>

<svg class="illo" data-illo={kind} data-live={live ? '' : undefined} viewBox="0 0 480 320" width="480" height="320" aria-hidden="true" focusable="false">
  <defs>
    <filter id="{uid}-grain" x="0" y="0" width="100%" height="100%" color-interpolation-filters="sRGB">
      <feTurbulence type="fractalNoise" baseFrequency="0.9" numOctaves="2" seed="7" stitchTiles="stitch" result="noise" />
      <feColorMatrix in="noise" type="matrix" values="0 0 0 0 0  0 0 0 0 0  0 0 0 0 0  3 0 0 0 -1.45" result="speck" />
      <feComposite in="speck" in2="SourceGraphic" operator="in" result="clip" />
      <feComponentTransfer in="clip" result="soft"><feFuncA type="linear" slope="0.13" /></feComponentTransfer>
      <feMerge><feMergeNode in="SourceGraphic" /><feMergeNode in="soft" /></feMerge>
    </filter>
    <filter id="{uid}-soft" x="-30%" y="-30%" width="160%" height="170%">
      <feDropShadow class="drop" dx="4" dy="7" stdDeviation="6" />
    </filter>
    <filter id="{uid}-lift" x="-30%" y="-30%" width="160%" height="170%">
      <feDropShadow class="drop near" dx="2" dy="3" stdDeviation="2.5" />
    </filter>
    <filter id="{uid}-blur" x="-50%" y="-50%" width="200%" height="200%"><feGaussianBlur stdDeviation="8" /></filter>
  </defs>
  {@render children(uid)}
</svg>

<style>
  .illo { display: block; width: 100%; height: auto; max-width: 100%; overflow: hidden; --sh-a: 0.22; }
  :global(:root[data-theme="night"]) .illo { --sh-a: 0.55; }
  .illo :global(.drop) { flood-color: var(--illo-shadow); flood-opacity: var(--sh-a); }
  .illo :global(.drop.near) { flood-opacity: calc(var(--sh-a) * 0.9); }
  .illo :global(.ink) { fill: var(--illo-ink); stop-color: var(--illo-ink); color: var(--illo-ink); }
  .illo :global(.ppr) { fill: var(--illo-paper); stop-color: var(--illo-paper); color: var(--illo-paper); }
  .illo :global(.gnd) { fill: var(--illo-ground); stop-color: var(--illo-ground); color: var(--illo-ground); }
  .illo :global(.flr) { fill: var(--illo-floor); stop-color: var(--illo-floor); color: var(--illo-floor); }
  .illo :global(.lit) { fill: var(--illo-light); stop-color: var(--illo-light); color: var(--illo-light); }
  .illo :global(.shd) { fill: var(--illo-shadow); stop-color: var(--illo-shadow); color: var(--illo-shadow); }
  .illo :global(.sa1) { fill: var(--illo-sand-1); stop-color: var(--illo-sand-1); color: var(--illo-sand-1); }
  .illo :global(.sa2) { fill: var(--illo-sand-2); stop-color: var(--illo-sand-2); color: var(--illo-sand-2); }
  .illo :global(.sa3) { fill: var(--illo-sand-3); stop-color: var(--illo-sand-3); color: var(--illo-sand-3); }
  .illo :global(.sg1) { fill: var(--illo-sage-1); stop-color: var(--illo-sage-1); color: var(--illo-sage-1); }
  .illo :global(.sg2) { fill: var(--illo-sage-2); stop-color: var(--illo-sage-2); color: var(--illo-sage-2); }
  .illo :global(.sg3) { fill: var(--illo-sage-3); stop-color: var(--illo-sage-3); color: var(--illo-sage-3); }
  .illo :global(.sl1) { fill: var(--illo-slate-1); stop-color: var(--illo-slate-1); color: var(--illo-slate-1); }
  .illo :global(.sl2) { fill: var(--illo-slate-2); stop-color: var(--illo-slate-2); color: var(--illo-slate-2); }
  .illo :global(.sl3) { fill: var(--illo-slate-3); stop-color: var(--illo-slate-3); color: var(--illo-slate-3); }
  .illo :global(.pl1) { fill: var(--illo-plum-1); stop-color: var(--illo-plum-1); color: var(--illo-plum-1); }
  .illo :global(.pl2) { fill: var(--illo-plum-2); stop-color: var(--illo-plum-2); color: var(--illo-plum-2); }
  .illo :global(.pl3) { fill: var(--illo-plum-3); stop-color: var(--illo-plum-3); color: var(--illo-plum-3); }
  .illo :global(.rd1) { fill: var(--illo-red-1); stop-color: var(--illo-red-1); color: var(--illo-red-1); }
  .illo :global(.rd2) { fill: var(--illo-red-2); stop-color: var(--illo-red-2); color: var(--illo-red-2); }
  .illo :global(.rd3) { fill: var(--illo-red-3); stop-color: var(--illo-red-3); color: var(--illo-red-3); }
  .illo :global(.sk1) { fill: var(--illo-skin-1); stop-color: var(--illo-skin-1); color: var(--illo-skin-1); }
  .illo :global(.sk2) { fill: var(--illo-skin-2); stop-color: var(--illo-skin-2); color: var(--illo-skin-2); }
  .illo :global(.sk3) { fill: var(--illo-skin-3); stop-color: var(--illo-skin-3); color: var(--illo-skin-3); }
  .illo :global(:is(.k, .kl, .kp, .ks)) { fill: none; stroke-linecap: round; stroke-linejoin: round; }
  .illo :global(.k) { stroke: var(--illo-ink); }
  .illo :global(.kl) { stroke: var(--illo-light); }
  .illo :global(.kp) { stroke: var(--illo-paper); }
  .illo :global(.ks) { stroke: var(--illo-shadow); }
  .illo :global(.ln) { fill: none; stroke: currentColor; stroke-linecap: round; stroke-linejoin: round; }
  .illo :global(.beam) { opacity: 0.65; }
  .illo :global(.sun) { opacity: 1; }
  :global(:root[data-theme="night"]) .illo :global(.beam) { opacity: 0.22; }
  :global(:root[data-theme="night"]) .illo :global(.sun) { opacity: 0.45; }
  .illo :global(.mv) { transform-box: fill-box; transform-origin: center; }
</style>
