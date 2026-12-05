<!--
  NoteRow: one in-app notification (core/internal/notify), in the drawer and on the Notifications page. A 3 px rule on
  the left in the severity's colour (needs you danger, worth knowing warning, fyi quiet), then the meta line (the
  severity word, the kind, the asset, when, how many times), the core's title as the link to where it happened, and its
  body. Unread rows carry a dot and set the title in weight 500; the dot and the word both say it, never colour alone.
  A grouped row (a burst the core folded into one, "12 jobs failed in the last hour") opens on the page into the newest
  entries it kept. Verbs: Mark read while unread, Mark done while open (a done alert is acknowledged too).
  Entrance: with `enter`, the row rises 4 px and fades in over motion.enter (200 ms, ease.studio), 30 ms after the one above (--i), once, when the
  drawer opens; reduced motion shows it at once. Hooks: [data-note={id}][data-severity][data-unread][data-state].
  A thesis condition's notification (the exit prompt, a locked condition failed) carries what each condition compared
  in its payload (readings, core/internal/figures; operator, 18 Oct 2026: "I don't know by what figures it does"): on
  the page each shows under the body as its figures (Figures), the body already saying them in one sentence.
  Hooks: [data-note-figures], [data-note-fig={predicate id}].
  Selection (the page only; operator, 22 Oct 2026: "notification should be able to have multiple marks as read or mark
  as all as read"): with `selectable`, a checkbox leads the row, labelled "Select: {title}", in a 24 px target; a
  selected row carries the list's selected layer (12 percent ink, 20 on hover) and data-selected. A click with Shift
  held asks for a range (onselect's second argument); the page owns the selection, the anchor and the keys.
  Hooks: [data-note-pick], [data-selected].
  The paper policy's prompt (kind paper_buy_prompt, migration 0057; operator, 22 Oct 2026: no paper buy on an AI score
  alone) offers Accept and Dismiss while it is open: Accept runs the same policy and caps as the operator's own buy,
  Dismiss closes it unbought. Hooks: [data-note-accept], [data-note-dismiss].
  Props: note, compact (the drawer: no expansion), enter (play the entrance), i (stagger index), onread, ondone,
  onprompt (Accept or Dismiss on a prompt), onfollow (the title link was followed, so a drawer can close), pending (a
  write for this row is in flight), selectable, selected, onselect(note, range).
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import RelativeTime from '#lib/components/RelativeTime.svelte';
  import Figures from '#lib/components/thesis/Figures.svelte';
  import type { Reading } from '#lib/screens/portfolio/trade';
  import type { Note } from './api';
  import { SEVERITY_WORD, isUnread, isClosed, stateWord, timesWord, recentOf } from './words';

  let { note, compact = false, enter = false, i = 0, onread, ondone, onprompt, onfollow, pending = false, selectable = false, selected = false, onselect }: {
    note: Note; compact?: boolean; enter?: boolean; i?: number; onread?: (n: Note) => void; ondone?: (n: Note) => void;
    onprompt?: (n: Note, decision: 'accept' | 'dismiss') => void; onfollow?: (n: Note) => void; pending?: boolean;
    selectable?: boolean; selected?: boolean; onselect?: (n: Note, range: boolean) => void;
  } = $props();
  const id = $props.id();
  let open = $state(false);
  const unread = $derived(isUnread(note));
  const closed = $derived(isClosed(note));
  const recent = $derived(recentOf(note));
  const times = $derived(timesWord(note));
  const href = $derived(note.href || (note.subject_id ? `/research/assets/${encodeURIComponent(note.subject_id)}` : null));
  type NoteReading = { predicate_id: string; name?: string; claim?: string; faulty_reason?: string; reading: Reading };
  const prompt = $derived(note.kind === 'paper_buy_prompt' && !closed && !!onprompt && typeof note.payload?.authorization_id === 'string');
  const readings = $derived.by((): NoteReading[] => {
    const rs = note.payload?.readings;
    return Array.isArray(rs) ? (rs as NoteReading[]).filter((r) => r && typeof r === 'object' && r.reading?.words) : [];
  });
</script>

<article class="row" class:compact class:enter class:pickable={selectable} data-note={note.id} data-selected={selectable && selected ? 'true' : undefined} data-severity={note.severity} data-unread={unread ? 'true' : undefined}
  data-state={stateWord(note).toLowerCase()} style:--i={i} aria-labelledby={`${id}-t`} data-component="NoteRow">
  {#if selectable}
    <label class="pick">
      <input type="checkbox" checked={selected} aria-label={`Select: ${note.title}`} data-note-pick onclick={(e) => onselect?.(note, e.shiftKey)} />
    </label>
  {/if}
  <div class="main">
    <p class="meta t-caption">
      {#if unread}<span class="dot" aria-hidden="true"></span><span class="sr-only">Unread. </span>{/if}
      <span class="sev">{SEVERITY_WORD[note.severity]}</span>
      <span class="sep" aria-hidden="true">·</span><span>{note.kind_label || note.kind}</span>
      {#if note.subject_label}<span class="sep" aria-hidden="true">·</span><span class="subj">{note.subject_label}</span>{/if}
      <span class="sep" aria-hidden="true">·</span><RelativeTime at={note.last_at} compact={compact} />
      {#if times}<span class="sep" aria-hidden="true">·</span><span class="t-data">{times}</span>{/if}
      {#if closed}<span class="sep" aria-hidden="true">·</span><span>{stateWord(note)}</span>{/if}
    </p>
    <h3 class="title t-body" class:strong={unread} id={`${id}-t`}>
      {#if href}<a class="lnk" {href} onclick={() => onfollow?.(note)}>{note.title}</a>{:else}{note.title}{/if}
    </h3>
    {#if note.body}<p class="body t-secondary">{note.body}</p>{/if}
    {#if readings.length && !compact}
      <ul class="figs" data-note-figures>
        {#each readings as r (r.predicate_id)}
          <li data-note-fig={r.predicate_id}><span class="t-label fig-k">{r.name ?? r.predicate_id}</span><Figures reading={r.reading} faulty={r.faulty_reason} /></li>
        {/each}
      </ul>
    {/if}
    {#if !compact && note.count > 1 && recent.length}
      <button type="button" class="more t-caption" aria-expanded={open} aria-controls={`${id}-r`} onclick={() => (open = !open)}>
        {open ? 'Hide' : 'Show'} the newest {recent.length} of {note.count}
      </button>
      {#if open}
        <ol class="recent" id={`${id}-r`}>
          {#each recent as r, k (k)}<li class="t-secondary">{#if r.at}<span class="t-caption when"><RelativeTime at={r.at} /></span>{/if}<span>{r.text}</span></li>{/each}
        </ol>
      {/if}
    {/if}
  </div>
  {#if !closed && (onread || ondone || prompt)}
    <div class="acts">
      {#if prompt}
        <Button variant="primary" size="sm" disabled={pending} aria-label={`Accept: ${note.title}`} onclick={() => onprompt?.(note, 'accept')} data-note-accept>Accept</Button>
        <Button variant="ghost" size="sm" disabled={pending} aria-label={`Dismiss: ${note.title}`} onclick={() => onprompt?.(note, 'dismiss')} data-note-dismiss>Dismiss</Button>
      {/if}
      {#if unread && onread}<Button variant="ghost" size="sm" glyph="check" disabled={pending} aria-label={`Mark read: ${note.title}`} onclick={() => onread(note)}>Mark read</Button>{/if}
      {#if ondone}<Button variant="ghost" size="sm" disabled={pending} aria-label={`Mark done: ${note.title}`} onclick={() => ondone(note)}>Mark done</Button>{/if}
    </div>
  {/if}
</article>

<style>
  .row { position: relative; display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--size-2) var(--size-4); padding: var(--size-3) 0 var(--size-3) var(--size-4); border-bottom: 1px solid var(--border-subtle); min-width: 0; }
  .row::before { content: ""; position: absolute; left: 0; top: var(--size-3); bottom: var(--size-3); width: 3px; border-radius: var(--radius-pill); background: var(--border); }
  .row[data-severity="needs_you"]::before { background: var(--solid-danger); }
  .row[data-severity="worth_knowing"]::before { background: var(--solid-warning); }
  .row[data-state="done"], .row[data-state="cleared"] { color: var(--fg-muted); }
  .row.compact { grid-template-columns: minmax(0, 1fr); }
  .row.pickable { grid-template-columns: auto minmax(0, 1fr) auto; padding-left: var(--size-3); }
  .row::after { content: ""; position: absolute; inset: 0; background: var(--fg); opacity: 0; pointer-events: none; }
  .row[data-selected="true"]::after { opacity: var(--layer-selected); }
  @media (hover: hover) { .row[data-selected="true"]:hover::after { opacity: var(--layer-selected-active); } }
  /* hand: the verbs go under the text, so the box does not squeeze the title */
  @media (width < 1024px) {
    .row.pickable { grid-template-columns: auto minmax(0, 1fr); }
    .row.pickable .acts { grid-column: 2; justify-content: flex-start; margin: var(--size-1) 0 0 calc(var(--size-2) * -1); }
  }
  .pick { display: grid; place-items: center; width: var(--size-6); height: var(--size-6); margin-top: -2px; cursor: pointer; }
  .pick input { width: var(--size-4); height: var(--size-4); margin: 0; accent-color: var(--fg); cursor: pointer; }
  .pick input:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .main { display: grid; gap: var(--size-1); min-width: 0; }
  p, h3 { margin: 0; }
  .meta { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--size-1); color: var(--fg-muted); }
  .sev { font-weight: 500; }
  .row[data-severity="needs_you"] .sev { color: var(--fg-danger-strong); }
  .row[data-severity="worth_knowing"] .sev { color: var(--fg-warning-strong); }
  .dot { width: var(--size-2); height: var(--size-2); margin-right: var(--size-1); border-radius: var(--radius-pill); background: var(--fg); }
  .title { overflow-wrap: anywhere; font-weight: 400; }
  .title.strong { font-weight: 500; }
  .lnk { color: var(--fg); text-decoration: none; }
  @media (hover: hover) { .lnk:hover { text-decoration: underline; text-underline-offset: 3px; } }
  .lnk:focus-visible, .more:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .body { overflow-wrap: anywhere; color: var(--fg-muted); }
  .figs { margin: var(--size-1) 0 0; padding: 0; list-style: none; display: grid; gap: var(--size-2); }
  .figs li { display: grid; gap: 2px; padding-left: var(--size-3); border-left: 1px solid var(--border-subtle); }
  .fig-k { color: var(--fg); }
  .more { justify-self: start; min-height: 24px; padding: 0; border: 0; background: none; color: var(--fg); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .recent { display: grid; gap: var(--size-1); margin: var(--size-1) 0 0; padding-left: var(--size-5); }
  .recent li { display: flex; flex-wrap: wrap; gap: var(--size-2); overflow-wrap: anywhere; }
  .when { color: var(--fg-muted); }
  .acts { display: flex; flex-wrap: wrap; align-items: start; justify-content: flex-end; gap: var(--size-1); }
  .compact .acts { justify-content: flex-start; margin-left: calc(var(--size-2) * -1); }
  @media (prefers-reduced-motion: no-preference) {
    .row.enter { animation: note-row-in var(--motion-enter) var(--ease-studio) both; animation-delay: calc(var(--i, 0) * 30ms); }
  }
  @keyframes -global-note-row-in { from { opacity: 0; translate: 0 4px; } to { opacity: 1; translate: 0 0; } }
</style>
