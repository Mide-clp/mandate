<!--
  RatingBox: the note's rating box, top right of the header (after a sell-side initiation
  note). On top the thesis state as a stamp with what it is ("Position thesis" or "Research thesis"); then one row
  each for the rating and conviction, the fair value against the price, the relative rating against its benchmark,
  the evidence strength and the confidence. A missing figure says so in words ("not rated yet"), never a dash.
  Each figure that changed since your last visit carries data-new and gets the highlighter (AssetPage's seen memory).
  Props: thesis ({ label, state }), rating, conviction, horizon (months), fair ({ value, gap_pct } | null),
  relative (string | null), evidence (0 to 100 | null), confidence ({ word, pct } | null), changed (keys new since the
  last visit), action (optional snippet under the box: the one thing to do).
  Hooks: [data-component="RatingBox"], [data-rate={key}].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import ThesisStamp from './ThesisStamp.svelte';
  import { who } from '#lib/mandate/me.svelte';
  import { sweep } from './changed';
  import { money, signedPct, cap } from './words';

  type StampState = 'intact' | 'at_risk' | 'broken' | 'unchecked' | 'none';
  let { thesis, rating, conviction = null, horizon = null, fair = null, relative = null, evidence = null, confidence = null, changed = [], stampId, action, name }: {
    thesis: { label: string; state: StampState }; rating: string | null; conviction?: number | null; horizon?: number | null;
    fair?: { value: number | null; gap_pct: number | null } | null; relative?: string | null; evidence?: number | null;
    confidence?: { word: string; pct: number } | null; changed?: string[]; stampId?: string; action?: Snippet; name?: string;
  } = $props();

  const rows = $derived([
    { key: 'rating', k: 'Rating', v: rating ? `${cap(rating)}${conviction !== null ? ` · conviction ${conviction}/5` : ''}` : 'Not rated yet', sub: horizon ? `${horizon} month horizon` : '' },
    { key: 'fair', k: 'Fair value', v: fair?.value != null ? `${money(fair.value)}${fair.gap_pct != null ? ` (${signedPct(fair.gap_pct, 0)})` : ''}` : fair?.gap_pct != null ? `${signedPct(fair.gap_pct, 0)} to fair value` : 'Not valued yet', sub: '' },
    { key: 'relative', k: 'Relative', v: relative ?? 'No relative rating yet', sub: '' },
    { key: 'evidence', k: 'Evidence strength', v: evidence !== null ? `${Math.round(evidence)}/100` : 'Not scored yet', sub: '' },
    { key: 'confidence', k: 'Confidence', v: confidence ? `${cap(confidence.word)} (${confidence.pct}%)` : 'Not given yet', sub: '' },
  ]);
</script>

<aside class="rb" data-component="RatingBox" aria-label={who.admin ? 'Rating box' : name ? `Rating for ${name}` : 'Rating'}>
  <div class="top">
    <span class="t-label k">{thesis.label}</span>
    <ThesisStamp id={stampId} status={thesis.state} />
  </div>
  <dl>
    {#each rows as r (r.key)}
      <div class="row" data-rate={r.key} data-new={changed.includes(r.key) ? 'true' : undefined} {@attach sweep(changed.includes(r.key))}>
        <dt class="t-caption">{r.k}</dt>
        <dd class="t-data">{r.v}{#if r.sub}<span class="t-caption sub">{r.sub}</span>{/if}</dd>
      </div>
    {/each}
  </dl>
  {#if action}<div class="act">{@render action()}</div>{/if}
</aside>

<style>
  .rb { display: grid; gap: var(--size-3); min-width: 0; padding: var(--size-4); border: 1px solid var(--border-strong); border-radius: var(--radius-lg); background: var(--bg-app); }
  .top { display: grid; justify-items: start; gap: var(--size-2); padding-bottom: var(--size-3); border-bottom: 1px solid var(--border-subtle); }
  .k { color: var(--fg-muted); }
  dl { display: grid; gap: var(--size-2); margin: 0; }
  .row { display: grid; grid-template-columns: minmax(0, 8.5rem) minmax(0, 1fr); gap: var(--size-3); align-items: baseline; }
  dt { color: var(--fg-muted); }
  dd { margin: 0; display: grid; min-width: 0; overflow-wrap: anywhere; white-space: normal; }
  .sub { color: var(--fg-muted); }
  .act { display: grid; padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); }
</style>
