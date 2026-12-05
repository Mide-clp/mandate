<!--
  DecisionQueue: the Home "Waiting on you" block (next-level Home, operator decision 11 Oct 2026). A BlockHead (2 px
  rule, label, meta), then the rows as the only children of ul[data-rows]. No inner scroll anywhere: desk shows six
  rows and hand three, then one line "n more · Show all n" expands the block in place; moving the cursor past the
  last shown row expands it too. Desk cursor: one tint and 2 px bar drawn by the list (ul::before and ::after),
  placed by row index, gliding 80 ms between rows; when the cursor row is decided the band holds its index, the next
  row glides up into it and focus follows instead of falling to body. Keys while mounted: J and K move the cursor;
  1 accepts (Watch, Use it now, Raise), 2 rejects, 3 or H is Not now; auto-repeat is ignored. While pending (after
  the 300 ms gate) the skeleton shows, never the empty state.
  Compact (the Home stage, 11 Oct 2026): the list works as vertical tabs for the case panel. Each row is an index
  card (rank, name, reason, score; no verbs, a click picks it), the first is selected on arrival, and every cursor move
  calls onselect(row, dir) so the case turns the way the cursor went (+1 down, -1 up). The selected card lifts off one
  Newsprint ink plate (ul::before) that glides from card to card, with a wedge (ul::after) pointing at the case. The
  cards are dealt in, one after another, the first time the stack scrolls into view (reveal), and never again.
  Props: rows, status (the query's), empty ({ type, heading, line }), pending ({ key, verb } in flight), errors
  (per row key), onverb(row, verb, index), hand, compact, onselect, label, meta, unread(row) (the read marks) and
  ontoggleread(row) (U on the cursor row). step(d) moves the cursor by d, the same as J and K (the case panel's
  stepper calls it).
-->
<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import type { Decision } from '#lib/api';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';
  import DecisionRow from './DecisionRow.svelte';
  import Empty from './Empty.svelte';
  import Skeleton from './Skeleton.svelte';
  import BlockHead from './BlockHead.svelte';
  import EmptyScene from './EmptyScene.svelte';
  import { intentOf, type Intent } from '#lib/copy/verbs';
  import { reveal } from '#lib/motion/reveal';

  let { rows, status, empty, pending = null, errors = {}, onverb, hand = false, compact = false, onselect, label = 'Waiting on you', meta = 'Strongest evidence first', unread, ontoggleread }: {
    rows: Decision[]; status: 'pending' | 'error' | 'success'; empty: { type: 'first-use' | 'cleared'; heading: string; line: string };
    pending?: { key: string; verb: string } | null; errors?: Record<string, string>; onverb: (row: Decision, verb: string, index: number) => void; hand?: boolean;
    compact?: boolean; onselect?: (row: Decision, dir: number) => void; label?: string; meta?: string;
    unread?: (r: Decision) => boolean; ontoggleread?: (r: Decision) => void;
  } = $props();

  const keyOf = (r: Decision) => `${r.kind}:${r.entity_id}`;
  let cursor = $state<string | null>(null);
  let showAll = $state(false);
  const limit = $derived(hand ? 3 : 6);
  const shown = $derived(showAll ? rows : rows.slice(0, limit));
  const hidden = $derived(rows.length - shown.length);
  const cursorRow = $derived(rows.find((r) => keyOf(r) === cursor));
  let list = $state<HTMLUListElement>();
  // Compact: select the first row on arrival, and report every cursor move with its direction.
  $effect(() => { if (compact && !cursor && rows.length) untrack(() => { cursor = keyOf(rows[0]); }); });
  let lastSel = -1;
  $effect(() => {
    if (!compact || !onselect) return;
    const i = rows.findIndex((r) => keyOf(r) === cursor);
    if (i < 0) return;
    const dir = lastSel < 0 || i === lastSel ? 1 : i > lastSel ? 1 : -1;
    lastSel = i;
    untrack(() => onselect(rows[i], dir));
  });

  let cursorY = $state<number | null>(null);
  /** Glide only from one row to another; a cursor that appears (first J, a click) is drawn in place. */
  let glide = $state(false);
  let lastIndex = -1;
  $effect(() => {
    if (!cursor || !list) { untrack(() => { cursorY = null; glide = false; }); return; }
    const el = list.querySelector<HTMLElement>(`[data-row="${CSS.escape(cursor)}"]`);
    const i = shown.findIndex((r) => keyOf(r) === cursor);
    if (!el || i < 0) return;
    // Placed by index, not offsetTop: while a decided row is still collapsing, the cursor row's offsetTop is one row
    // too low. By index, the band stays where it is and the next row glides up into it. The pitch is the cursor
    // row's own height (a 48 px row, or an index card and its gap), which never collapses: it is never the one leaving.
    const row = el.offsetHeight || parseFloat(getComputedStyle(list).getPropertyValue('--row-decision')) || 48;
    glide = untrack(() => cursorY) !== null;
    cursorY = i * row;
  });
  // The cursor row left (decided, or Later): keep the cursor at its index, on the row that moved up into it.
  $effect(() => {
    const i = rows.findIndex((r) => keyOf(r) === cursor);
    if (i >= 0) { lastIndex = i; return; }
    if (!cursor || lastIndex < 0) return;
    const lostFocus = typeof document !== 'undefined' && (document.activeElement === document.body || !document.activeElement?.isConnected);
    const next = rows[Math.min(lastIndex, rows.length - 1)];
    cursor = next ? keyOf(next) : null;
    if (next && lostFocus) queueMicrotask(() => list?.querySelector<HTMLElement>(`[data-row="${CSS.escape(keyOf(next))}"] [data-verb]`)?.focus({ preventScroll: true }));
  });

  const move = (d: number) => {
    if (!rows.length) return;
    const i = rows.findIndex((r) => keyOf(r) === cursor);
    const next = Math.min(rows.length - 1, Math.max(0, i < 0 ? 0 : i + d));
    if (next >= limit) showAll = true; // the cursor never moves onto a row that is not shown
    cursor = keyOf(rows[next]);
  };
  /** Moves the cursor by d rows, as J (+1) and K (-1) do. */
  export function step(d: number) { move(d); }

  /** The deal: the cards are dealt once, when the stack is first seen (motion/seen.ts: at once in view, else as it
   * scrolls in; drawn meanwhile), then are left alone (data-reveal "done"), so a row that arrives later (undo, a new
   * find) only plays its own rowIn. */
  const deal = (node: HTMLElement) => {
    let t: ReturnType<typeof setTimeout> | undefined;
    const settle = () => { if (node.dataset.reveal === 'in' && !t) { mo.disconnect(); t = setTimeout(() => { node.dataset.reveal = 'done'; }, 1200); } };
    const mo = new MutationObserver(settle);
    mo.observe(node, { attributes: true, attributeFilter: ['data-reveal'] });
    const off = reveal(0)(node);
    settle();
    return () => { off?.(); mo.disconnect(); if (t) clearTimeout(t); };
  };

  onMount(() => {
    const run = (want: Intent[]) => {
      const r = cursorRow;
      if (!r) return;
      const i = r.verbs.findIndex((v) => want.includes(intentOf(v) as Intent));
      if (i >= 0) onverb(r, r.verbs[i], i);
    };
    const verb = (n: number) => run(n === 0 ? ['accept', 'release', 'raise'] : ['reject']);
    const later = () => run(['later']);
    const offs = [
      shortcuts.pushScope('queue'),
      shortcuts.register({ key: 'j', scope: 'queue', run: () => move(1) }),
      shortcuts.register({ key: 'k', scope: 'queue', run: () => move(-1) }),
      // A held verb key must not decide row after row as the cursor advances: auto-repeat is ignored.
      shortcuts.register({ key: '1', scope: 'queue', run: (e) => { if (!e?.repeat) verb(0); } }),
      shortcuts.register({ key: '2', scope: 'queue', run: (e) => { if (!e?.repeat) verb(1); } }),
      shortcuts.register({ key: '3', scope: 'queue', run: (e) => { if (!e?.repeat) later(); } }),
      shortcuts.register({ key: 'h', scope: 'queue', run: (e) => { if (!e?.repeat) later(); } }),
      shortcuts.register({ key: 'u', scope: 'queue', run: (e) => { if (!e?.repeat && cursorRow) ontoggleread?.(cursorRow); } }),
      shortcuts.register({ key: 'Escape', scope: 'queue', run: () => (cursor = null) }),
    ];
    return () => offs.forEach((f) => f());
  });
</script>

<section class="queue" data-block="queue" data-component="DecisionQueue" aria-busy={status === 'pending' ? 'true' : undefined}>
  {#if status === 'pending'}
    <Skeleton lines={3} height="var(--row-decision)" />
  {:else if rows.length}
    <BlockHead {label} {meta} />
    <ul class="rows" class:hand class:compact={compact && !hand} {@attach deal} data-slide={hand ? undefined : ''} data-has-cursor={!hand && cursorY !== null ? '' : undefined} data-glide={glide ? '' : undefined} style:--cursor-y={cursorY === null ? undefined : `${cursorY}px`} data-rows bind:this={list}>
      {#each shown as r, i (keyOf(r))}
        <DecisionRow decision={r} rank={i + 1} {hand} {compact} cursor={cursor === keyOf(r)} pending={pending?.key === keyOf(r) ? pending.verb : null} error={errors[keyOf(r)]} onverb={(v, i) => { cursor = keyOf(r); onverb(r, v, i); }} onpick={() => (cursor = keyOf(r))} unread={unread?.(r) ?? false} />
      {/each}
    </ul>
    {#if rows.length > limit}
      <p class="more t-secondary" data-more>
        {#if hidden > 0}<span>{hidden} more</span><span class="sep" aria-hidden="true">·</span>{/if}
        <button type="button" class="link" aria-expanded={showAll} onclick={() => (showAll = !showAll)}>{showAll ? 'Show fewer' : `Show all ${rows.length}`}</button>
      </p>
    {/if}
  {:else if empty.type === 'cleared'}
    <BlockHead label="Waiting on you" meta="Nothing open" />
    <EmptyScene heading={empty.heading} line={empty.line} />
  {:else}
    <Empty {status} count={rows.length} type={empty.type} screen="home.needs-you" heading={empty.heading} line={empty.line} replacesHeading />
  {/if}
</section>

<style>
  .rows { margin: var(--size-2) 0 0; padding: 0; list-style: none; }
  .rows[data-slide] { position: relative; }
  .rows[data-slide]::before, .rows[data-slide]::after { content: ""; position: absolute; top: 0; left: 0; height: var(--row-decision); pointer-events: none; opacity: 0; translate: 0 var(--cursor-y, 0px); }
  .rows[data-slide]::before { right: 0; background: var(--fg); }
  .rows[data-slide]::after { width: 2px; background: var(--fg); }
  .rows[data-has-cursor]::before { opacity: var(--layer-focus); }
  .rows[data-has-cursor]::after { opacity: 1; }
  @media (prefers-reduced-motion: no-preference) {
    .rows[data-glide]::before, .rows[data-glide]::after { transition: translate var(--motion-fast) var(--ease-in-place); }
  }
  /* The list draws the desk cursor; the row's own tint and bar stay for the phone and for stories. */
  .rows[data-slide] > :global(.row[data-cursor="true"])::after { opacity: 0; }
  .rows[data-slide] > :global(.row[data-cursor="true"]) { box-shadow: none; }
  /* The stage's index cards: the cursor band becomes the ink plate the selected card lifts off (it is drawn 3 px down
     and right of the card's resting box while the card rises 3 px up and left), and the 2 px bar becomes a wedge on
     the card's right edge pointing at the case. The plate glides between cards with the studio ease. */
  .rows.compact { --card-h: 64px; margin-top: var(--size-3); }
  .rows.compact[data-slide]::before { right: 0; height: var(--card-h); border-radius: var(--radius-md); background: var(--card-shadow); translate: 3px calc(var(--cursor-y, 0px) + 3px); }
  .rows.compact[data-slide]::after { left: auto; right: -5px; top: calc(var(--card-h) / 2 - 8px); width: 10px; height: 10px; background: var(--fg); rotate: 45deg; translate: -3px calc(var(--cursor-y, 0px) - 3px); }
  .rows.compact[data-has-cursor]::before { opacity: 1; }
  @media (prefers-reduced-motion: no-preference) {
    .rows.compact[data-glide]::before, .rows.compact[data-glide]::after { transition: translate var(--motion-lift) var(--ease-studio); }
    .rows:global([data-reveal="wait"]) > :global(.row .card) { opacity: 0; }
    .rows:global([data-reveal="in"]) > :global(.row .card) { animation: stage-deal 460ms calc(var(--n, 0) * 55ms) var(--ease-studio) backwards; }
  }
  @keyframes -global-stage-deal { from { opacity: 0; transform: perspective(700px) translateY(18px) rotateX(-16deg); } }
  .more { display: flex; align-items: center; gap: var(--size-2); min-height: 36px; margin: 0; color: var(--fg-muted); }
  .link { background: none; border: 0; padding: 0; font: inherit; color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; cursor: pointer; }
  .rows.hand + .more { min-height: var(--row-touch); }
</style>
