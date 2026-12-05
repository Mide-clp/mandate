<!--
  StageStamp: the daily review's word for where a theme is in its life (core/internal/themes/review.go StageOf), as an
  ink stamp beside the status lozenge: Emerging (found and drafted, not adopted), Building (adopted, the move still
  forming), Leading (ahead of its benchmark with more than half its members up), Fading (weakening, or rolling over for
  5 days), Ended. The status in the database is untouched; the stamp is the review's reading of it. The word always
  carries the meaning and the frame only repeats it (colour skill): Leading is inked solid, Fading is struck with the
  warning hairline, Ended is muted.
  The stamp lands: the first time this browser sees a theme at a stage (or sees it change stage) it presses down once
  (420 ms, scale, a small turn and opacity), so a theme that turned Fading since your last look announces it. A stage
  already seen, reduced motion, the console's own Motion setting or keyboard arrival: it is simply there.
  Props: stage, word (the core's stage_word; the console's word otherwise), id (the theme id that owns the seen memory;
  omitted, it never lands), size (sm in a row or a chip, md on the theme page).
  Hooks: [data-component="StageStamp"][data-stage][data-land].
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { motion } from '#lib/motion.svelte';
  import { STAGE_WORD, type Stage } from '#lib/screens/themes/api';
  let { stage, word, id, size = 'sm' }: { stage: Stage; word?: string; id?: string; size?: 'sm' | 'md' } = $props();
  const label = $derived(word || STAGE_WORD[stage] || stage);
  let land = $state(false);
  onMount(() => {
    if (!id) return;
    const k = `mandate.theme-stage.${id}`;
    let seen: string | null = null;
    try { seen = localStorage.getItem(k); localStorage.setItem(k, stage); } catch { /* private window: never lands */ }
    if (seen !== stage && !motion.reduced && document.documentElement.dataset.input !== 'keyboard') land = true;
  });
</script>

<span class="ss t-micro" data-component="StageStamp" data-stage={stage} data-size={size} data-land={land ? '' : undefined}><span class="sr-only">Stage:</span> {label}</span>

<style>
  .ss { display: inline-flex; align-items: center; height: 22px; padding: 0 var(--size-2); border-radius: var(--radius-md); white-space: nowrap;
    text-transform: uppercase; letter-spacing: var(--tracking-label); color: var(--fg); box-shadow: inset 0 0 0 1.5px var(--fg); background: transparent; rotate: -2deg; }
  .ss[data-size="md"] { height: 26px; padding: 0 var(--size-3); }
  .ss[data-stage="emerging"] { color: var(--fg-info-strong); box-shadow: inset 0 0 0 1.5px var(--border-info); }
  .ss[data-stage="leading"] { background: var(--fg); color: var(--bg-app); box-shadow: none; }
  .ss[data-stage="fading"] { color: var(--fg-warning-strong); box-shadow: inset 0 0 0 1.5px var(--border-warning); background: var(--bg-warning-subtle); }
  .ss[data-stage="ended"] { color: var(--fg-muted); box-shadow: inset 0 0 0 1px var(--border-strong); rotate: 0deg; }
  @media (prefers-reduced-motion: no-preference) { .ss[data-land] { animation: thm-stage-land 420ms var(--ease-enter) both; } }
  @keyframes -global-thm-stage-land {
    0% { opacity: 0; scale: 1.6; rotate: -9deg; }
    60% { opacity: 1; scale: 0.94; rotate: -1deg; }
    100% { scale: 1; rotate: -2deg; }
  }
</style>
