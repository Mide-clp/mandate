<!--
  Checklist: a theme's invalidation, one line per condition the thesis committed to on day one, with its live state.
  Each line: the severity (Fatal, Structural, Watch), the condition in words, what its breach would mean, and on the
  right the state as a word with a glyph (Intact, At risk, Broken, Cannot be checked, Not checked yet; the core's
  state_line says the rest) over a persistence meter: one segment per check the condition needs in a row
  (required), filled for each check it has already tripped. A tripping condition's segments fill in one after another
  when the page opens, so you see how close it is to breaking; a breached one is full and stamped. Soft conditions
  judged weekly say so. The last value read and when sit under the meter. A thesis condition that carries its reading
  (core/internal/figures) shows what it compared under its claim: what it measures, the rule, the latest reading, the
  reading when written, the gap and the streak (Figures), and why it is faulty when it is. A condition that is no fair
  test says so under its claim: faulty (it could never have been one) or one that can hardly fail (a
  breadth rule that breaks only at exactly 0%, a floor far below anything the last 90 days read); the daily review
  asks for a fresh thesis when it sees one.
  Props: predicates (the core's rows).
  Hooks: [data-component="Checklist"], [data-predicate=<id>][data-state][data-severity], [data-meter] [data-seg][data-on],
  [data-flag="loose"|"faulty"].
-->
<script lang="ts">
  import Glyph, { type GlyphName } from '../Glyph.svelte';
  import { who } from '#lib/mandate/me.svelte';
  import RelativeTime from '../RelativeTime.svelte';
  import Figures from '../thesis/Figures.svelte';
  import type { Predicate, PredicateState } from '#lib/screens/themes/api';
  import type { Reading } from '#lib/screens/portfolio/trade';
  let { predicates }: { predicates: (Predicate & { reading?: Reading; faulty?: string })[] } = $props();
  const STATE: Record<PredicateState, [string, GlyphName]> = {
    holding: ['Intact', 'check'], tripping: ['At risk', 'triangle-alert'], breached: ['Broken', 'circle-x'], unevaluable: ['Cannot be checked', 'circle-help'],
  };
  const SEV: Record<Predicate['severity'], string> = { fatal: 'Fatal', structural: 'Structural', watch: 'Watch' };
  const order: Record<PredicateState, number> = { breached: 0, tripping: 1, unevaluable: 2, holding: 3 };
  const rows = $derived([...predicates].sort((a, b) => order[a.state] - order[b.state]));
  const filled = (p: Predicate) => (p.state === 'breached' ? p.required : p.state === 'tripping' ? Math.min(p.trip_count, p.required) : 0);
  const UNIT: Record<string, string> = { percent: '%', ratio: 'x', usd: ' USD', count: '' };
  const valueText = (p: Predicate) => `${p.last_value}${p.unit && p.unit !== 'event' ? (UNIT[p.unit] ?? ` ${p.unit}`) : ''}`;
  const word = (p: Predicate) => (!p.last_checked_at && p.state === 'holding' ? (who.admin ? 'Not checked yet' : 'First check tonight') : STATE[p.state][0]);
</script>

<ol class="cl" data-component="Checklist">
  {#each rows as p, i (p.predicate_id)}
    {@const n = filled(p)}
    <li class="row" data-predicate={p.predicate_id} data-state={p.state} data-severity={p.severity} style:--i={i}>
      <div class="what">
        <span class="sev t-micro" data-sev={p.severity}>{SEV[p.severity]}{p.kind === 'soft' ? ', judged from the news' : ''}</span>
        <p class="claim">{p.claim}</p>
        {#if p.breach_means}<p class="t-secondary means">{p.breach_means}</p>{/if}
        {#if p.reading}<Figures reading={p.reading} faulty={p.faulty} />{/if}
        {#if !p.reading && (p.loose || p.faulty)}
          <p class="flag t-secondary" data-flag={p.loose ? 'loose' : 'faulty'}><Glyph name="circle-alert" size={16} /><span><strong>{p.loose ? 'Can hardly fail.' : 'Faulty condition.'}</strong> {p.loose ?? p.faulty}.</span></p>
        {/if}
      </div>
      <div class="state">
        <span class="word t-label" data-word><Glyph name={STATE[p.state][1]} size={16} />{word(p)}</span>
        <span class="meter" data-meter role="img" aria-label={`${p.state_line}. ${n} of ${p.required} checks in a row.`}>
          {#each Array.from({ length: Math.max(1, p.required) }, (_, k) => k) as k (k)}
            <i data-seg data-on={k < n ? '' : undefined} style:--k={k}></i>
          {/each}
        </span>
        {#if p.state_line !== word(p) || p.cadence === 'weekly'}<span class="t-caption line" data-state-line>{p.state_line}{p.cadence === 'weekly' ? ', judged weekly' : ''}</span>{/if}
        {#if p.last_checked_at}
          <span class="t-caption read">{#if p.last_value !== null}<span class="t-data v">{valueText(p)}</span>&#32;·&#32;{/if}read <RelativeTime at={p.last_checked_at} /></span>
        {/if}
      </div>
    </li>
  {/each}
</ol>

<style>
  .flag { display: flex; gap: var(--size-2); align-items: start; margin: var(--size-1) 0 0; max-width: 64ch; color: var(--fg-warning-strong); }
  .flag strong { font-weight: 500; }
  .cl { margin: 0; padding: 0; list-style: none; }
  .row { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-3); align-items: start; padding: var(--size-4) 0; border-bottom: 1px solid var(--border-subtle); }
  @media (width >= 720px) { .row { grid-template-columns: minmax(0, 1fr) 220px; gap: var(--size-6); } }
  .what { display: grid; gap: var(--size-1); min-width: 0; }
  .sev { color: var(--fg-muted); text-transform: uppercase; letter-spacing: var(--tracking-label); }
  .sev[data-sev="fatal"] { color: var(--fg-danger-strong); }
  .claim { margin: 0; font-weight: 500; text-wrap: pretty; }
  .means { margin: 0; color: var(--fg-muted); text-wrap: pretty; }
  .state { display: grid; gap: 6px; align-content: start; justify-items: start; }
  @media (width >= 720px) { .state { justify-items: end; text-align: right; } }
  .word { display: inline-flex; align-items: center; gap: 6px; }
  [data-state="tripping"] .word { color: var(--fg-warning-strong); }
  [data-state="breached"] .word { color: var(--fg-danger-strong); }
  [data-state="unevaluable"] .word, [data-state="holding"] .word { color: var(--fg-muted); }
  .meter { display: inline-grid; grid-auto-flow: column; grid-auto-columns: 18px; gap: 3px; }
  .meter i { height: 6px; border-radius: 1px; background: var(--border); position: relative; overflow: hidden; }
  .meter i::after { content: ''; position: absolute; inset: 0; transform-origin: left; scale: 0 1; }
  .meter i[data-on]::after { scale: 1 1; }
  [data-state="tripping"] .meter i::after { background: var(--fg-warning); }
  [data-state="breached"] .meter i::after { background: var(--fg-danger); }
  [data-state="breached"] .meter { outline: 1px solid var(--border-danger); outline-offset: 2px; }
  .line, .read { color: var(--fg-muted); }
  .v { color: var(--fg); }
  @media (prefers-reduced-motion: no-preference) {
    .meter i[data-on]::after { animation: thm-seg 420ms calc(240ms + var(--i) * 80ms + var(--k) * 110ms) var(--ease-studio) both; }
  }
  @keyframes -global-thm-seg { from { scale: 0 1; } to { scale: 1 1; } }
</style>
