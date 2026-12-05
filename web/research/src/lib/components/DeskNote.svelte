<!--
  DeskNote: the desk note (narration skill), rendering a Note exactly as GET /api/digest sends it and composing
  nothing. DOM: section.digest[data-block="digest"] whose first child is h2.digest-label (the micro-label), then
  div.digest-body (the 18 px headline and the ranked sentences, one per 28 px line), then nav.digest-footer (the
  footer links). The one mark and the one link are wrapped where Note.mark and Note.link say (line counts ranked
  sentences from 1); each sentence's cost is wrapped in a CostTip where it appears in the text (or appended when it
  does not). Five sentences inline on desk, two on hand; the rest behind "Show n more", which expands in place.
  Quiet note: the headline alone, no label, no footer.
  Props: note (Note), visible (sentences inline; default 5 on desk and 2 on hand).
  Hooks: data-label, data-headline, [data-rows] > [data-sentence] [data-cost], data-more (layout skill fold test).
-->
<script lang="ts">
  import { MediaQuery } from 'svelte/reactivity';
  import type { Note, NoteRow } from './types';
  import type { CostValue } from '#lib/api';
  import { formatUsd, isFormatted } from '#lib/money';
  import CostTip from './tips/CostTip.svelte';

  let { note, visible }: { note: Note; visible?: number } = $props();
  const desk = new MediaQuery('(width >= 1024px)', true);
  let expanded = $state(false);
  const rows = $derived<NoteRow[]>((note.sentences ?? []).map((r) => (typeof r === 'string' ? { sentence: r } : r)));
  const cap = $derived(visible ?? (desk.current ? 5 : 2));
  const shown = $derived(expanded ? rows : rows.slice(0, cap));
  const hidden = $derived(Math.max(0, rows.length - cap));

  type Seg = { text: string; mark?: boolean; link?: string; cost?: CostValue };
  const shownCost = (c: CostValue): string => {
    const raw = typeof c === 'object' ? c.cost_usd : c;
    if (raw === null || raw === undefined || raw === '') return 'unpriced';
    return isFormatted(raw) ? raw.trim() : formatUsd(raw);
  };
  /** Split one sentence at the cost, mark and link spans; nothing is added to the text except a missing cost. */
  function segments(r: NoteRow, line: number): { segs: Seg[]; trailing?: CostValue } {
    const t = r.sentence;
    const spans: { a: number; b: number; key: 'mark' | 'link' | 'cost' }[] = [];
    let trailing: CostValue | undefined;
    if (r.cost !== undefined && r.cost !== null) {
      const c = shownCost(r.cost);
      const at = t.lastIndexOf(c);
      if (at >= 0) spans.push({ a: at, b: at + c.length, key: 'cost' }); else trailing = r.cost;
    }
    const find = (s: string) => { const costSpan = spans.find((x) => x.key === 'cost'); let i = t.indexOf(s); while (i >= 0 && costSpan && i < costSpan.b && i + s.length > costSpan.a) i = t.indexOf(s, i + 1); return i; };
    if (note.mark && note.mark.line === line) { const i = find(note.mark.text); if (i >= 0) spans.push({ a: i, b: i + note.mark.text.length, key: 'mark' }); }
    if (note.link && note.link.line === line) { const i = find(note.link.text); if (i >= 0) spans.push({ a: i, b: i + note.link.text.length, key: 'link' }); }
    const cuts = [...new Set([0, t.length, ...spans.flatMap((s) => [s.a, s.b])])].sort((x, y) => x - y);
    const segs: Seg[] = [];
    for (let k = 0; k < cuts.length - 1; k++) {
      const a = cuts[k], b = cuts[k + 1];
      const inSpan = (key: string) => spans.some((s) => s.key === key && s.a <= a && s.b >= b);
      segs.push({ text: t.slice(a, b), mark: inSpan('mark'), link: inSpan('link') ? note.link!.href : undefined, cost: inSpan('cost') ? r.cost! : undefined });
    }
    return { segs, trailing };
  }
</script>

{#snippet seg(s: Seg)}
  {#if s.cost !== undefined}<CostTip cost={s.cost} data-cost="" />
  {:else if s.link && s.mark}<a href={s.link}><mark>{s.text}</mark></a>
  {:else if s.link}<a href={s.link}>{s.text}</a>
  {:else if s.mark}<mark>{s.text}</mark>
  {:else}{s.text}{/if}
{/snippet}

<section class="digest" data-block="digest" data-component="DeskNote" data-quiet={note.quiet ? 'true' : undefined}>
  {#if note.quiet}
    <h2 class="t-heading headline quiet" data-headline>{note.headline}</h2>
  {:else}
    <h2 class="t-label digest-label" data-label>{note.label}</h2>
    <div class="digest-body">
      <p class="t-heading headline" data-headline>{note.headline}</p>
      {#if rows.length}
        <ul class="sentences" data-rows>
          {#each shown as r, i (r.seq ?? `${i}:${r.sentence}`)}
            {@const parts = segments(r, i + 1)}
            <li class="sentence t-body" data-sentence>
              <span class="text">{#each parts.segs as s, k (k)}{@render seg(s)}{/each}{#if parts.trailing !== undefined}<span class="sep"> · </span><CostTip cost={parts.trailing} data-cost="" />{/if}</span>
            </li>
          {/each}
        </ul>
        {#if hidden > 0}
          <div class="more-row">
            <button type="button" class="more t-secondary" data-more aria-expanded={expanded} onclick={() => (expanded = !expanded)}>{expanded ? 'Show fewer' : `Show ${hidden} more`}</button>
          </div>
        {/if}
      {/if}
    </div>
    {#if note.footer?.length}
      <nav class="digest-footer t-secondary" aria-label="Follow up">
        {#each note.footer as f, i (f.href)}{#if i > 0}<span class="sep" aria-hidden="true"> · </span>{/if}<a href={f.href}>{f.text}</a>{/each}
      </nav>
    {/if}
  {/if}
</section>

<style>
  .digest { min-width: 0; }
  .digest-label { display: flex; align-items: center; height: var(--size-4); color: var(--fg-muted); }
  .headline { display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; max-inline-size: 960px; }
  .headline.quiet { display: block; }
  .sentence { display: flex; align-items: center; min-height: var(--row-digest); }
  .text { min-width: 0; }
  @media (--bp-desk) { .text { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; } }
  .sep { color: var(--fg-muted); }
  .digest-body a, .digest-footer a { color: var(--fg); text-decoration: underline; text-decoration-thickness: 1px; text-underline-offset: 2px; cursor: pointer; }
  @media (hover: hover) { .digest-body a:hover, .digest-footer a:hover { text-decoration-thickness: 2px; } }
  mark { background: linear-gradient(transparent 58%, var(--bg-mark) 58%); color: var(--fg); }
  .more-row { display: flex; align-items: center; height: var(--row-digest); }
  .more { position: relative; display: inline-flex; align-items: center; min-height: var(--size-6); color: var(--fg); text-decoration: underline; text-decoration-thickness: 1px; text-underline-offset: 2px; cursor: pointer; }
  @media (hover: hover) { .more:hover { text-decoration-thickness: 2px; } }
  .digest-footer { display: flex; align-items: center; height: var(--size-8); }
</style>
