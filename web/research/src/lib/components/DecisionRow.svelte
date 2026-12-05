<!--
  DecisionRow: one Needs you row (memo inventory "Decision row"; component-plain-language; the next-level Home
  prototype, operator decision 11 Oct 2026). Desk: one 48 px row of four columns: the name (or "Anthropic is paused",
  in the danger word colour) over a one-line plain reason; the evidence score with its 48 x 2 rule; cost over age; the
  verbs. Verbs are quiet at rest (no border) and show their border on row hover and on the cursor row, where the first
  verb takes the accent and each verb prints its key. Hand: name and score on one line, the reason on up to two
  lines, cost and age as one line, then the 44 px verbs with borders. A decided row leaves with rowOut and a returning
  row arrives with rowIn (lib/motion/list.ts); from the frame a verb is pressed the words go muted (data-deciding).
  Props: decision, cursor, pending (the verb label in flight), error (inline line under the verbs), onverb(verb, index),
  hand (phone layout).
  Compact (the Home stage's vertical tabs): no cost and age column and no verbs at all (the selected find's verbs live
  in the case panel, keys 1 to 3), so a click anywhere on the row only picks it (onpick) and the case panel turns to it.
  A hover overlay of verbs used to cover the name, where a click meant to pick a coin could press Watch instead.
  Compact rows lean up to 1.5 degrees toward the pointer and the selected one pulls toward it (lib/motion/pointer.ts).
  Index cards (the Home stage, compact and hand): the row is a slot whose bottom padding is the gap, and the card inside
  it carries the face (rank, name over reason, score figure over its rule), so the exit's collapse closes the gap too.
  A compact card lifts 2 px off a hard shadow under the pointer; the selected one rises 3 px off the queue's gliding
  ink plate. A hand card is the same card with its cost line and 44 px verbs; the strongest find's card sits on a plate.
  Why: a plain row (and a hand card) carries a small Why toggle that unfolds the reason and what each verb does to
  this coin in place (aria-expanded); the words used to hide in a title attribute. Read: an unread row shows an ink
  dot beside its name (U toggles it from the keyboard; opening the case marks it read). Each verb's quick tip says
  what it does and shows its key as a keycap.
  Hooks: li[data-row][data-kind][data-cursor][data-deciding][data-unread], [data-verb] on each verb, [data-why],
  [data-score], .card.
-->
<script lang="ts">
  import type { Decision } from '#lib/api';
  import Button from './Button.svelte';
  import CostTip from './tips/CostTip.svelte';
  import RelativeTime from './RelativeTime.svelte';
  import { rowIn, rowOut } from '#lib/motion/list';
  import { tilt } from '#lib/motion/pointer';
  import { intentOf, keyOf, pendingOf, destructive, tipOf, keysOf } from '#lib/copy/verbs';

  let { decision: d, cursor = false, pending = null, error, onverb, hand = false, compact = false, onpick, rank, unread = false }: {
    decision: Decision; cursor?: boolean; pending?: string | null; error?: string; onverb: (verb: string, index: number) => void; hand?: boolean;
    compact?: boolean; onpick?: () => void; rank?: number; unread?: boolean;
  } = $props();
  let whyOpen = $state(false);
  const whyId = $derived(`why-${d.kind}-${d.entity_id}`.replace(/[^\w-]/g, '_'));
  const carded = $derived(compact || hand);

  const title = $derived(d.title ?? d.label ?? d.entity_id);
  const why = $derived(d.why ?? d.reason);
  const paused = $derived(d.kind === 'release' || d.kind === 'budget');
  const score = $derived(typeof d.score === 'number' ? Math.max(0, Math.min(100, d.score)) : null);
  const deciding = $derived(!!pending && intentOf(pending) !== 'later');
  const variant = (v: string, i: number) =>
    (destructive(intentOf(v)) ? 'destructive' : i === 0 && cursor ? 'primary' : hand ? 'neutral' : 'ghost') as 'destructive' | 'primary' | 'neutral' | 'ghost';
  const pendingLabel = (v: string) => { const it = intentOf(v); return it ? pendingOf[it] : `${v}...`; };
  const key = (v: string) => { const it = intentOf(v); return it ? keyOf[it] : ''; };
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<li in:rowIn out:rowOut use:tilt={{ max: compact ? 1.5 : 0, magnet: compact }} class="row" class:hand class:compact class:plain={!carded} class:paused onclick={(e) => { if (onpick && !(e.target as HTMLElement).closest('button, a')) onpick(); }} data-row={`${d.kind}:${d.entity_id}`} data-kind={d.kind}
  data-cursor={cursor ? 'true' : undefined} data-deciding={deciding ? 'true' : undefined} data-unread={unread ? 'true' : undefined} data-component="DecisionRow" style:--n={rank ?? 0}>
  <div class="card" class:fx-card={compact} class:lead={hand && rank === 1}>
    {#if carded && rank}<span class="rank t-data" aria-hidden="true">{String(rank).padStart(2, '0')}</span>{/if}
    <span class="who">
      <span class="name t-body">{#if unread}<span class="dot" aria-hidden="true"></span><span class="sr-only">Unread: </span>{/if}{title}</span>
      <span class="why t-secondary">{why}</span>
    </span>
    <span class="score" data-score={score ?? undefined}>
      {#if score !== null}
        <span class="t-data fig"><b>{Math.round(score)}</b><small>/100</small></span>
        <span class="rule" aria-hidden="true"><i style:width={`${score}%`}></i></span>
        <span class="sr-only">evidence strength</span>
      {:else if d.kind === 'release'}<span class="t-data muted">AI paused</span>{/if}
    </span>
    {#if !hand && !compact}
      <span class="meta">
        <span class="t-data cost">{#if d.cost !== undefined && d.cost !== null}<CostTip cost={d.cost} />{:else}<span class="muted">not tracked</span>{/if}</span>
        <span class="t-data age">{#if d.at}<RelativeTime at={d.at} compact />{/if}</span>
      </span>
    {:else if hand}
      <span class="meta-hand t-data">
        {#if d.cost !== undefined && d.cost !== null}<CostTip cost={d.cost} />{/if}{#if d.cost && d.at}<span aria-hidden="true"> · </span>{/if}{#if d.at}<RelativeTime at={d.at} compact />{/if}
      </span>
    {/if}
    {#if !compact}<span class="verbs" role="group" aria-label={`Decide on ${title}`}>
      {#each d.verbs as v, i (v)}
        <Button size={hand ? 'lg' : 'md'} variant={variant(v, i)} pending={pending === v} pendingLabel={pendingLabel(v)}
          unavailable={pending && pending !== v ? 'Another verb on this row is in flight.' : undefined} data-verb={v} data-tip={tipOf(v, title)} data-tip-kbd={keysOf(v) || undefined} onclick={() => onverb(v, i)}>
          {v}{#if cursor && !hand && key(v)}<kbd class="key" aria-hidden="true">{key(v)}</kbd>{/if}
        </Button>
      {/each}
    </span>{/if}
    {#if !compact && (d.reason || d.consequence)}
      <button type="button" class="whybtn t-caption" aria-expanded={whyOpen} aria-controls={whyId} data-why onclick={() => (whyOpen = !whyOpen)}>Why<span class="chev" aria-hidden="true"></span></button>
      {#if whyOpen}
        <div class="whytext t-secondary" id={whyId}>
          {#if d.reason}<p>{d.reason}</p>{/if}
          {#if d.consequence}<p class="cons">{d.consequence}</p>{/if}
        </div>
      {/if}
    {/if}
    {#if error}<p class="error t-caption" role="status">{error}</p>{/if}
  </div>
</li>

<style>
  .row { position: relative; }
  /* Plain (the desk queue outside the stage, and the stories): one 48 px row of four columns; the card is see-through. */
  .row.plain { display: grid; grid-template-columns: minmax(0, 1fr) 64px 84px auto; align-items: center; column-gap: var(--size-5, 20px); min-height: var(--row-decision); padding-left: var(--size-3); border-bottom: 1px solid var(--border-subtle); }
  .row.plain .card { display: contents; }
  .row.plain::after { content: ""; position: absolute; inset: 0; background: var(--fg); opacity: 0; pointer-events: none; }
  @media (hover: hover) { .row.plain:hover::after { opacity: var(--layer-hover); } }
  .row.plain[data-cursor="true"]::after { opacity: var(--layer-focus); }
  .row.plain[data-cursor="true"] { box-shadow: inset 2px 0 0 var(--fg); }
  .who { min-width: 0; display: grid; }
  .name { font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .why { color: var(--fg-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .row.paused .name { color: var(--fg-danger); }
  /* Deciding: from the frame the verb is pressed the row's words go muted (instant; colour never transitions). */
  .row[data-deciding="true"] .name, .row[data-deciding="true"] .why { color: var(--fg-muted); }
  .score { display: grid; justify-items: end; gap: 5px; }
  .fig b { font-weight: 500; color: var(--fg); }
  .fig small { font-size: var(--text-micro); color: var(--fg-muted); }
  .rule { position: relative; width: 48px; height: 2px; background: var(--border-subtle); }
  .rule i { position: absolute; inset: 0 auto 0 0; background: var(--fg); }
  .meta { display: grid; justify-items: end; }
  .cost { color: var(--fg); }
  .age, .muted { color: var(--fg-muted); }
  .verbs { position: relative; z-index: 1; display: inline-flex; justify-content: flex-end; gap: var(--size-1); }
  /* Quiet verbs: no border at rest; the border shows on row hover and on the cursor row (the operator sees what can
     be pressed where the pointer or keyboard is, and the queue reads as text, not a wall of boxes). */
  .row.plain .verbs :global(.btn:is([data-variant="ghost"], [data-variant="destructive"])) { --b-border: transparent; }
  @media (hover: hover) { .row.plain:hover .verbs :global(.btn:is([data-variant="ghost"], [data-variant="destructive"])) { --b-border: var(--btn-border-quiet); } }
  .row.plain[data-cursor="true"] .verbs :global(.btn:is([data-variant="ghost"], [data-variant="destructive"])) { --b-border: var(--btn-border-quiet); }
  .key { margin-left: 4px; padding: 0 3px; border: 1px solid currentColor; border-radius: var(--radius-pill); font-family: var(--font-mono); font-size: var(--text-micro); line-height: var(--text-micro-lh); }
  .error { grid-column: 1 / -1; margin: 0; color: var(--fg-danger); }
  /* Unread: a 6 px ink dot before the name. */
  .dot { display: inline-block; width: 6px; height: 6px; margin-right: var(--size-2); border-radius: var(--radius-pill); background: var(--fg); vertical-align: middle; }
  @media (prefers-reduced-motion: no-preference) { .dot { animation: why-dot var(--motion-fill) var(--ease-spring) both; } }
  @keyframes -global-why-dot { from { scale: 0; } }
  /* Why: a quiet text toggle; its chevron turns, the words unfold under the row. */
  .whybtn { position: relative; z-index: 1; display: inline-flex; align-items: center; gap: var(--size-1); justify-self: start; min-height: var(--size-6); padding: 0; color: var(--fg-muted); cursor: pointer; }
  @media (hover: hover) { .whybtn:hover { color: var(--fg); } }
  .whybtn .chev { width: 6px; height: 6px; border-right: 1px solid currentColor; border-bottom: 1px solid currentColor; rotate: -45deg; transition: rotate var(--motion-fast) var(--ease-studio); }
  .whybtn[aria-expanded="true"] .chev { rotate: 45deg; }
  .whytext { grid-column: 1 / -1; display: grid; gap: var(--size-1); margin: 0 0 var(--size-2); padding-left: var(--size-3); border-left: 2px solid var(--fg); color: var(--fg); }
  .whytext p { margin: 0; }
  .whytext .cons { color: var(--fg-muted); }
  @media (prefers-reduced-motion: no-preference) { .whytext { animation: nav-unfold var(--motion-fill) var(--ease-enter) both; } }
  /* Plain rows put Why under the name, in the first column. */
  .row.plain .whybtn { grid-column: 1; grid-row: 2; }
  .row.hand .whybtn { grid-column: 1 / -1; }

  /* Index cards (compact and hand): the slot's bottom padding is the gap between cards. */
  .row:is(.compact, .hand) { padding-bottom: var(--size-2); }
  .card { min-width: 0; }
  .row:is(.compact, .hand) .card { display: grid; align-items: center; column-gap: var(--size-3); border-radius: var(--radius-md); }
  .rank { align-self: start; padding-top: 2px; color: var(--fg-muted); font-size: var(--text-micro); line-height: var(--text-micro-lh); letter-spacing: var(--tracking-label); }
  .row[data-cursor="true"] .rank { color: var(--fg); }

  /* Compact: a 64 px card (rank, name over reason, figure over rule); the whole card picks the coin. */
  .row.compact { cursor: pointer; }
  .row.compact .card { grid-template-columns: 20px minmax(0, 1fr) auto; height: 64px; padding: 0 var(--size-4) 0 var(--size-3); }
  .row.compact .rank { align-self: center; padding-top: 0; }
  .row.compact .fig b { font-size: var(--text-h2); line-height: var(--text-h2-lh); }
  .row.compact .rule { width: 40px; }
  /* The selected card rises off the queue's ink plate (the plate is the list's, so it can glide); its own hover
     shadow stays hidden so there is one shadow, never two. */
  .row.compact[data-cursor="true"] .card { translate: -3px -3px; }
  .row.compact[data-cursor="true"] .card::after { box-shadow: inset 0 0 0 1px var(--fg); }
  .row.compact[data-cursor="true"] .card::before { opacity: 0; }

  /* Hand: the card holds name and score, the reason on two lines, cost and age, then the verbs. */
  .row.hand .card { grid-template-columns: auto minmax(0, 1fr) auto; grid-template-rows: auto auto auto; row-gap: var(--size-3); padding: var(--size-4); border: 1px solid var(--border-subtle); background: var(--bg-app); }
  .row.hand .card.lead { border-color: var(--fg); box-shadow: 4px 4px 0 var(--card-shadow); margin-right: 4px; }
  .row.hand .rank { grid-column: 1; grid-row: 1; padding-top: 4px; }
  .row.hand .who { grid-column: 2; grid-row: 1; }
  .row.hand .why { white-space: normal; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; }
  .row.hand .score { grid-column: 3; grid-row: 1; align-self: start; }
  .row.hand .fig b { font-size: var(--text-h2); line-height: var(--text-h2-lh); }
  .row.hand .meta-hand { grid-column: 2 / -1; color: var(--fg-muted); }
  .row.hand .verbs { grid-column: 1 / -1; justify-content: flex-start; flex-wrap: wrap; gap: var(--size-2); }
  @media (prefers-reduced-motion: no-preference) {
    .row.compact .card { transition: translate var(--motion-lift) var(--ease-studio); }
  }
</style>
