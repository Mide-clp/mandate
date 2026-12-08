<!--
  SignalChart: wraps figures that the event stream feeds.
  While the stream is lost, the text has a faint magenta and cyan split, and fine scanlines move over it.
  The first 260 ms glitch in one time (five stepped frames of slice and offset).
  On reconnect, the split resolves in 220 ms, and the wrapper is plain again.
  Degraded (a paused AI service at first render): it glitches in one time and keeps a fainter split.
  It never holds back data. The text inside is always the latest value.
  Reduced motion: no glitch, no drift and no resolve. The static split and lines stay.
  The words next to them (SignalNote) say what occurred.
  The name SignalChart prevents a conflict with the motion signal.
  Its keyframes are its own (sig-sig-glitch-in, sig-sig-scan-drift, sig-resolve). Thus they do not redefine the keyframes of the effects layer.
  Props: state (live, lost, back, offline, degraded), fresh (play the sig-glitch-in), block (display block), children.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  let { state, fresh = false, block = true, children }: { state: string; fresh?: boolean; block?: boolean; children: Snippet } = $props();
</script>

<div class="sig" class:inline={!block} data-signal={state} data-fresh={fresh ? '' : undefined} data-component="SignalChart">{@render children()}</div>

<style>
  .sig { position: relative; isolation: isolate; min-width: 0; }
  .sig.inline { display: inline-block; }
  .sig[data-signal="degraded"] { text-shadow: -0.5px 0 color-mix(in oklch, var(--color-danger-9) 55%, transparent), 0.5px 0 color-mix(in oklch, var(--color-info-9) 55%, transparent); }
  .sig[data-signal="lost"] { text-shadow: -0.5px 0 color-mix(in oklch, var(--color-danger-9) 45%, transparent), 0.5px 0 color-mix(in oklch, var(--color-info-9) 45%, transparent); }
  .sig[data-signal="lost"]::after {
    content: ""; position: absolute; inset: -2px -4px; z-index: 2; pointer-events: none;
    background-image: repeating-linear-gradient(0deg, transparent 0 2px, color-mix(in oklch, var(--fg) 7%, transparent) 2px 3px);
  }
  @media (prefers-reduced-motion: no-preference) {
    .sig[data-signal="lost"][data-fresh], .sig[data-signal="degraded"][data-fresh] { animation: sig-glitch-in 260ms steps(1, end) both; }
    .sig { --motion-scan: 1800ms; }
    .sig[data-signal="lost"]::after { animation: sig-scan-drift var(--motion-scan) linear infinite; }
    .sig[data-signal="back"] { animation: sig-resolve 220ms var(--ease-enter) both; }
  }
  @keyframes -global-sig-glitch-in {
    0% { translate: -2px 0; clip-path: inset(0 0 62% 0); text-shadow: -3px 0 color-mix(in oklch, var(--color-danger-9) 60%, transparent), 3px 0 color-mix(in oklch, var(--color-info-9) 60%, transparent); }
    18% { translate: 3px 0; clip-path: inset(40% 0 20% 0); }
    36% { translate: -1px 0; clip-path: inset(10% 0 55% 0); text-shadow: 2px 0 color-mix(in oklch, var(--color-danger-9) 60%, transparent), -2px 0 color-mix(in oklch, var(--color-info-9) 60%, transparent); }
    54% { translate: 1px 0; clip-path: inset(70% 0 0 0); }
    72% { translate: 0 0; clip-path: none; text-shadow: -1.5px 0 color-mix(in oklch, var(--color-danger-9) 60%, transparent), 1.5px 0 color-mix(in oklch, var(--color-info-9) 60%, transparent); }
    100% { translate: 0 0; clip-path: none; }
  }
  @keyframes -global-sig-scan-drift { to { background-position: 0 6px; } }
  @keyframes -global-sig-resolve {
    from { text-shadow: -2px 0 color-mix(in oklch, var(--color-danger-9) 60%, transparent), 2px 0 color-mix(in oklch, var(--color-info-9) 60%, transparent); filter: blur(0.6px); }
    to { text-shadow: none; filter: none; }
  }
</style>
