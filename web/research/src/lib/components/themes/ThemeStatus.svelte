<!--
  ThemeStatus: a theme's status as a lozenge, glyph plus word plus tone, the word always carrying it (colour skill):
  Watching (a candidate the detector is still looking at), Proposed, Active, Weakening, Invalidated, Expired, Dismissed.
  The status flip lands like a stamp: when the status differs from the one this browser last saw for the theme, the
  lozenge presses in once (520 ms, scale and opacity), so a theme that weakened since your last look announces it.
  First sight, the same status, reduced motion or keyboard arrival: it is simply there.
  Props: status, word (the core's status_word), id (the theme id that owns the seen memory; omitted, it never stamps),
  size (sm in a row, md on the theme page).
  Hooks: [data-component="ThemeStatus"][data-status][data-stamp].
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import Glyph, { type GlyphName } from '../Glyph.svelte';
  import { motion } from '#lib/motion.svelte';
  import type { ThemeStatus } from '#lib/screens/themes/api';
  let { status, word, id, size = 'sm' }: { status: ThemeStatus; word: string; id?: string; size?: 'sm' | 'md' } = $props();
  const GLYPH: Record<ThemeStatus, GlyphName> = {
    candidate: 'eye', proposed: 'hand', active: 'activity', weakening: 'triangle-alert', invalidated: 'circle-x', expired: 'clock', dismissed: 'minus',
  };
  let stamp = $state(false);
  onMount(() => {
    if (!id) return;
    const k = `mandate.theme-status.${id}`;
    let seen: string | null = null;
    try { seen = localStorage.getItem(k); localStorage.setItem(k, status); } catch { /* private window: never stamps */ }
    if (seen && seen !== status && !motion.reduced && document.documentElement.dataset.input !== 'keyboard') stamp = true;
  });
</script>

<span class="ts t-label" data-component="ThemeStatus" data-status={status} data-size={size} data-stamp={stamp ? '' : undefined}>
  <Glyph name={GLYPH[status]} size={16} />
  <span>{word}</span>
</span>

<style>
  .ts { display: inline-flex; align-items: center; gap: 6px; height: 24px; padding: 0 var(--size-2); border-radius: var(--radius-pill); white-space: nowrap; background: var(--bg-element); color: var(--fg); box-shadow: inset 0 0 0 1px var(--border-subtle); }
  .ts[data-size="md"] { height: 28px; padding: 0 var(--size-3); }
  .ts[data-status="proposed"] { background: var(--bg-info-subtle); color: var(--fg-info-strong); box-shadow: inset 0 0 0 1px var(--border-info-subtle); }
  .ts[data-status="active"] { background: var(--bg-success-subtle); color: var(--fg-success-strong); box-shadow: inset 0 0 0 1px var(--border-success-subtle); }
  .ts[data-status="weakening"] { background: var(--bg-warning-subtle); color: var(--fg-warning-strong); box-shadow: inset 0 0 0 1px var(--border-warning-subtle); }
  .ts[data-status="invalidated"] { background: var(--bg-danger-subtle); color: var(--fg-danger-strong); box-shadow: inset 0 0 0 1px var(--border-danger-subtle); }
  .ts[data-status="dismissed"], .ts[data-status="expired"], .ts[data-status="candidate"] { background: transparent; color: var(--fg-muted); }
  .ts :global(.glyph) { flex: none; }
  @media (prefers-reduced-motion: no-preference) { .ts[data-stamp] { animation: thm-stamp 520ms var(--ease-spring) both; } }
  @keyframes -global-thm-stamp { 0% { opacity: 0; scale: 1.35; } 55% { opacity: 1; scale: 0.94; } 100% { scale: 1; } }
</style>
