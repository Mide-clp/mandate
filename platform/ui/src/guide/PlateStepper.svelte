<!--
  PlateStepper: the start of the Guide of each app. It is a construction drawing made of N plates.
  Plate 0 is the empty sheet. Then there is one component for each plate, the lifecycle, and the assembly.
  The reader steps through them with Next and Back.
  While focus is in the stepper, the arrow keys also step (Left and Right, Home and End).
  A status line says "Plate n of N" and is announced politely.
  Each plate is a drawing from the app (the plate snippet). The snippet gets the plate and its index.
  Thus a drawing can add to what earlier plates drew.
  The new plate fades in with a short slide in the direction of travel.
  Reduced motion (the system setting or the Motion setting of the app, motion.reduced), or allAtOnce:
  all plates show at once as one sheet. It shows the sheet snippet when the app gives one (the assembled drawing),
  then the title and note of each plate in order. Without a sheet snippet, it shows the drawing of each plate in order.
  No buttons and no motion.
  The look comes only from tokens (layout.plate for the sheet width, radius, border, fg, type).
  Props: plates (Plate[]), index (bindable, 0 based), label (the region name), allAtOnce, onchange(index), and the
  words: nextLabel, backLabel, status(n, total) (n is 1 based), allStatus(total), firstReason, lastReason, keysHint;
  snippets plate(plate, i) and sheet().
  Hooks: [data-component="PlateStepper"][data-mode=step|sheet], [data-plate={id}], [data-plate-status].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Button from '../components/Button.svelte';
  import { motion } from '../motion/motion.svelte';
  import type { Plate } from './types';

  let {
    plates, index = $bindable(0), label = 'How it is built', allAtOnce, onchange, plate, sheet,
    nextLabel = 'Next', backLabel = 'Back', status = (n: number, total: number) => `Plate ${n} of ${total}`,
    allStatus = (total: number) => `All ${total} plates`, firstReason = 'This is the first plate', lastReason = 'This is the last plate',
    keysHint = 'Use the Left and Right arrow keys to step through the plates.',
  }: {
    plates: Plate[]; index?: number; label?: string; allAtOnce?: boolean; onchange?: (index: number) => void;
    plate: Snippet<[Plate, number]>; sheet?: Snippet;
    nextLabel?: string; backLabel?: string; status?: (n: number, total: number) => string; allStatus?: (total: number) => string;
    firstReason?: string; lastReason?: string; keysHint?: string;
  } = $props();

  const uid = $props.id();
  const all = $derived(allAtOnce ?? motion.reduced);
  const total = $derived(plates.length);
  const at = $derived(Math.min(Math.max(0, index), Math.max(0, total - 1)));
  const current = $derived(plates[at]);
  let dir = $state<'next' | 'back'>('next');

  function go(i: number) {
    const next = Math.min(Math.max(0, i), total - 1);
    if (next === at) return;
    dir = next > at ? 'next' : 'back';
    index = next;
    onchange?.(next);
  }
  function keydown(e: KeyboardEvent) {
    if (all || e.altKey || e.ctrlKey || e.metaKey) return;
    if ((e.target as HTMLElement | null)?.closest('input, textarea, select, [contenteditable="true"]')) return;
    const to = e.key === 'ArrowRight' ? at + 1 : e.key === 'ArrowLeft' ? at - 1 : e.key === 'Home' ? 0 : e.key === 'End' ? total - 1 : null;
    if (to === null) return;
    e.preventDefault();
    go(to);
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<section class="stepper" data-component="PlateStepper" data-mode={all ? 'sheet' : 'step'} aria-label={label} onkeydown={keydown}>
  {#if all}
    <p class="status t-label" data-plate-status>{allStatus(total)}</p>
    {#if sheet}
      <div class="frame">{@render sheet()}</div>
      <ol class="legend">
        {#each plates as p, i (p.id)}
          <li data-plate={p.id}><span class="no t-data">{i}</span><span class="words"><b>{p.title}</b>{#if p.note}<span class="note">{p.note}</span>{/if}</span></li>
        {/each}
      </ol>
    {:else}
      <ol class="plates">
        {#each plates as p, i (p.id)}
          <li class="one" data-plate={p.id}>
            <div class="frame">{@render plate(p, i)}</div>
            <p class="cap"><span class="no t-data">{i}</span><b>{p.title}</b></p>
            {#if p.note}<p class="note">{p.note}</p>{/if}
          </li>
        {/each}
      </ol>
    {/if}
  {:else if current}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class="frame" tabindex="0" role="group" aria-roledescription="plate" aria-label={`${status(at + 1, total)}: ${current.title}`} aria-describedby="{uid}-keys">
      {#key at}
        <div class="draw" data-plate={current.id} data-dir={dir}>{@render plate(current, at)}</div>
      {/key}
    </div>
    <p class="sr-only" id="{uid}-keys">{keysHint}</p>
    <div class="foot">
      <div class="words">
        <p class="status t-label" data-plate-status aria-live="polite">{status(at + 1, total)}</p>
        <h3 class="title">{current.title}</h3>
        {#if current.note}<p class="note">{current.note}</p>{/if}
      </div>
      <div class="buttons">
        <Button size="md" variant="neutral" glyph="chevron-left" unavailable={at === 0 ? firstReason : undefined} onclick={() => go(at - 1)}>{backLabel}</Button>
        <Button size="md" variant="primary" orb unavailable={at === total - 1 ? lastReason : undefined} onclick={() => go(at + 1)}>{nextLabel}</Button>
      </div>
    </div>
  {/if}
</section>

<style>
  .stepper { display: grid; gap: var(--size-4); max-width: var(--layout-plate); min-width: 0; }
  .frame { position: relative; display: block; min-width: 0; overflow: hidden; border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); }
  .frame:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .draw { display: block; }
  .draw :global(svg) { display: block; width: 100%; height: auto; }
  .foot { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: var(--size-4); }
  .words { display: grid; gap: var(--size-1); min-width: 0; flex: 1 1 280px; }
  .status { margin: 0; color: var(--fg-muted); }
  .title { margin: 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); font-weight: 500; }
  .note { margin: 0; max-width: 60ch; color: var(--fg-muted); font-family: var(--font-text); text-wrap: pretty; }
  .buttons { display: flex; gap: var(--size-2); flex: none; }
  .no { color: var(--fg-muted); min-width: var(--size-6); }

  /* One sheet: all plates at once. */
  .plates, .legend { display: grid; gap: var(--size-6); margin: 0; padding: 0; list-style: none; }
  .plates { grid-template-columns: repeat(auto-fill, minmax(min(100%, 360px), 1fr)); }
  .one { display: grid; gap: var(--size-2); align-content: start; min-width: 0; }
  .one .frame :global(svg) { display: block; width: 100%; height: auto; }
  .cap { display: flex; gap: var(--size-2); align-items: baseline; margin: 0; }
  .cap b, .legend b { font-weight: 500; }
  .legend { gap: var(--size-2); }
  .legend li { display: flex; gap: var(--size-2); align-items: baseline; padding-top: var(--size-2); border-top: 1px solid var(--border-subtle); }
  .legend .words { gap: 2px; }

  @media (prefers-reduced-motion: no-preference) {
    .draw[data-dir="next"] { animation: plate-in var(--motion-enter) var(--ease-enter) both; --from: var(--size-3); }
    .draw[data-dir="back"] { animation: plate-in var(--motion-enter) var(--ease-enter) both; --from: calc(var(--size-3) * -1); }
  }
  @keyframes -global-plate-in { from { opacity: 0; translate: var(--from, 0) 0; } }
  @media (width < 640px) { .buttons { width: 100%; } .buttons :global(.btn-wrap) { flex: 1; } .buttons :global(.btn) { width: 100%; } }
</style>
