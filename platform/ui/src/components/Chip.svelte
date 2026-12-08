<!--
  Chip: a small status badge, for example Live, Signal lost, Reconnecting, No credit, Rated today.
  It is not interactive. It is a filled rounded rectangle (radius.chip), control.xs tall.
  Text: 12/16 medium in the label role, sentence case unless a brand sets label.case.
  Props: tone (live, warn, danger, ok, neutral), dot (a 6 px dot before the word; it pulses on tone live),
  children (the word).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  let { tone = 'neutral', dot = false, children }: { tone?: 'live' | 'warn' | 'danger' | 'ok' | 'neutral'; dot?: boolean; children: Snippet } = $props();
</script>

<span class="chip" data-tone={tone} data-component="Chip">{#if dot}<i aria-hidden="true"></i>{/if}{@render children()}</span>

<style>
  .chip {
    display: inline-flex; align-items: center; gap: 6px; height: var(--control-xs); padding: 0 var(--size-2); white-space: nowrap;
    font-family: var(--font-label); font-size: var(--text-label); line-height: var(--text-label-lh); letter-spacing: var(--label-tracking); text-transform: var(--label-case); font-weight: 500;
    border-radius: var(--radius-chip);
    background: var(--bg-element); color: var(--fg);
  }
  .chip[data-tone="live"] { background: var(--bg-success-subtle); color: var(--fg-success-strong); }
  .chip[data-tone="live"] i { background: var(--solid-success); }
  .chip[data-tone="warn"] { background: var(--bg-warning-subtle); color: var(--fg-warning-strong); }
  .chip[data-tone="danger"] { background: var(--bg-danger-subtle); color: var(--fg-danger-strong); }
  .chip[data-tone="ok"] { background: var(--bg-success-subtle); color: var(--fg-success-strong); }
  i { width: 6px; height: 6px; border-radius: var(--radius-pill); background: currentColor; }
  @media (prefers-reduced-motion: no-preference) { .chip[data-tone="live"] i { animation: dot-pulse var(--motion-loop) ease-in-out infinite alternate; } }
</style>
