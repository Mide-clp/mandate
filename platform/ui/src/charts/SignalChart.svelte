<!--
  Signal: wraps figures fed by the event stream (component-effects-studio "Glitch, scanlines, chromatic split").
  While the stream is lost the text carries a faint magenta and cyan split and fine scanlines drift over it; the
  first 260 ms glitch in once (five stepped frames of slice and offset); on reconnect the split resolves in 220 ms and
  the wrapper is plain again. Degraded (a paused AI service when it first renders) glitches in once and keeps a
  fainter split. Data is never held back: the text inside is always the latest value. Reduced motion: no glitch, no
  drift, no resolve; the static split and lines stay, and the words beside them (SignalNote) say what happened.
  Props: state (live, lost, back, offline, degraded), fresh (play the sig-glitch-in), block (display block), children.
Shared by platform/ui (decision D23): named SignalChart so it never collides with the motion signal; its keyframes are its own (sig-sig-glitch-in,
  sig-sig-scan-drift, sig-resolve) so they never redefine the effects layer's.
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
