<!--
  Chip: a chamfered status stamp (component-effects-studio "Chamfered chip"): Live, Signal lost, Reconnecting,
  No credit, Rated today. Never interactive, so the clip-path never clips a focus ring. Mono 11 px caps.
  Props: tone (live, warn, danger, ok, neutral), dot (a 6 px dot before the word; it breathes on tone live),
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
    font-family: var(--font-mono); font-size: var(--text-micro); line-height: var(--text-micro-lh); letter-spacing: var(--tracking-label); text-transform: uppercase; font-weight: 500;
    clip-path: polygon(5px 0, 100% 0, 100% calc(100% - 5px), calc(100% - 5px) 100%, 0 100%, 0 5px);
    background: var(--bg-element); color: var(--fg);
  }
  .chip[data-tone="live"] { background: var(--solid-danger); color: var(--solid-danger-contrast); }
  .chip[data-tone="warn"] { background: var(--bg-warning-subtle); color: var(--fg-warning-strong); }
  .chip[data-tone="danger"] { background: var(--bg-danger-subtle); color: var(--fg-danger-strong); }
  .chip[data-tone="ok"] { background: var(--bg-success-subtle); color: var(--fg-success-strong); }
  i { width: 6px; height: 6px; border-radius: var(--radius-pill); background: currentColor; }
  @media (prefers-reduced-motion: no-preference) { .chip[data-tone="live"] i { animation: dot-pulse var(--motion-loop) ease-in-out infinite alternate; } }
</style>
