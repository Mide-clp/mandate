<!--
  ChecksBlock: what the checks said (GET /api/subjects/{id}/finding), in the words the Safety check stage page uses.
  The safety check first: its verdict in one sentence with the day, then every check as a row: a glyph and word for
  its state (Passed, Failed, Not run, Retrying), its plain name, what it found with its numbers (money already in $k
  and $M from the core), whether it is a hard check or a softer one, and where the number came from. A failed row also
  says what failing it means. Then the Scout: its rating and score of 100, its one line, its reasons and its red flags,
  and the questions it left for a deep dive behind a disclosure. Rows ink in once, 40 ms apart (asset-rise); reduced
  motion shows them at once.
  Props: finding (null while loading), pending.
  Hooks: [data-component="ChecksBlock"], [data-check={name}] with data-state, [data-scout], [data-scout-why],
  [data-scout-flags], [data-scout-questions].
-->
<script lang="ts">
  import Glyph, { type GlyphName } from '#lib/components/Glyph.svelte';
  import Skeleton from '#lib/components/Skeleton.svelte';
  import type { SubjectFinding, FindCheck } from './api';
  import { when, plural } from './copy';
  import { who } from '#lib/mandate/me.svelte';
  let { finding, pending = false }: { finding: SubjectFinding | null; pending?: boolean } = $props();
  const c = $derived(finding?.checks ?? null);
  const s = $derived(finding?.scout ?? null);
  const STATE: Record<FindCheck['state'], [string, GlyphName]> = {
    pass: ['Passed', 'check'], fail: ['Failed', 'x'], skipped: ['Not run', 'circle-minus'], retry: ['Retrying', 'clock'], not_configured: ['Not set up', 'circle-minus'],
  };
  // People see each check and what it found; the rules version, the AI's name and set-up states are for admin wallets.
  const PLAIN: Partial<Record<FindCheck['state'], string>> = { skipped: 'Not checked', retry: 'Checking again' };
  const stateWord = (st: FindCheck['state']) => (who.admin ? STATE[st][0] : PLAIN[st] ?? STATE[st][0]);
  const checkRows = $derived((c?.rows ?? []).filter((r) => who.admin || r.state !== 'not_configured'));
  const verdict = $derived(c?.passed === true ? 'pass' : c?.passed === false ? 'fail' : 'none');
  const ratingTone = $derived(!s ? 'none' : s.priority >= 2 ? 'high' : s.priority === 1 ? 'mid' : 'low');
</script>

<div class="checks" data-component="ChecksBlock">
  {#if pending && !finding}
    <Skeleton lines={6} />
  {:else if !c && !s}
    <p class="t-secondary muted">{!who.admin ? 'No safety checks for this coin yet.' : finding?.candidate ? 'Not checked yet: the safety check runs on new ideas within the hour.' : 'Nothing checked it: checks run on what the feeds find, and no feed found this asset.'}</p>
  {:else}
    {#if c}
      <section class="part" aria-labelledby="chk-safety">
        <div class="part-head">
          <h3 class="t-label" id="chk-safety">Safety check</h3>
          <span class="t-caption muted">{c.at ? when(c.at) : ''}{c.version && who.admin ? ` · rules ${c.version}` : ''}</span>
        </div>
        <p class="t-body verdict" data-verdict={verdict}>
          <span class="vglyph" aria-hidden="true"><Glyph name={verdict === 'pass' ? 'shield-check' : verdict === 'fail' ? 'shield-x' : 'clock'} /></span>{c.summary}
        </p>
        <ul class="rows">
          {#each checkRows as r, i (r.name)}
            <li class="row" data-check={r.name} data-state={r.state} style:--i={i}>
              <span class="state t-caption" data-state={r.state}><Glyph name={STATE[r.state][1]} />{stateWord(r.state)}</span>
              <div class="body">
                <p class="t-secondary name">{r.label}{#if who.admin}<span class="tier t-micro">{r.tier === 'hard' ? 'hard' : 'softer'}</span>{/if}</p>
                <p class="t-secondary says">{r.says}</p>
                {#if r.state === 'fail' && r.fails}<p class="t-caption means">Failing it means: {r.fails.toLowerCase()}.</p>{/if}
              </div>
              <span class="t-caption src">{#if r.source_url}<a class="link" href={r.source_url} target="_blank" rel="noopener noreferrer">{r.source}<span class="sr-only"> (opens in new tab)</span></a>{:else}{r.source ?? ''}{/if}</span>
            </li>
          {/each}
        </ul>
      </section>
    {/if}
    {#if s}
      <section class="part" aria-labelledby="chk-scout" data-scout>
        <div class="part-head">
          <h3 class="t-label" id="chk-scout">Initial screen</h3>
          <span class="t-caption muted">{s.at ? when(s.at) : ''}{s.model && who.admin ? ` · ${s.model}` : ''}</span>
        </div>
        <div class="rating">
          <span class="t-data score" data-tone={ratingTone}><b>{s.score}</b><span class="of">/100</span></span>
          <div class="rbody">
            <p class="t-body"><strong>Rated {s.rating}.</strong> {s.one_line}</p>
            <div class="meter" role="meter" aria-label="Screen rating" aria-valuemin={0} aria-valuemax={100} aria-valuenow={s.score}><i style:--w={`${s.score}%`}></i></div>
          </div>
        </div>
        <div class="lists">
          {#if s.why.length}
            <div data-scout-why><p class="t-label k">Why</p>
              <ul class="notes">{#each s.why as w, i (i)}<li class="t-secondary"><Glyph name="plus" />{w}</li>{/each}</ul>
            </div>
          {/if}
          {#if s.red_flags.length}
            <div data-scout-flags><p class="t-label k">Red flags</p>
              <ul class="notes flags">{#each s.red_flags as w, i (i)}<li class="t-secondary"><Glyph name="triangle-alert" />{w}</li>{/each}</ul>
            </div>
          {/if}
        </div>
        {#if s.questions.length}
          <details class="qs" data-scout-questions>
            <summary class="t-secondary"><Glyph name="chevron-right" />{plural(s.questions.length, 'question')} it left for a deep dive</summary>
            <ol>{#each s.questions as q, i (i)}<li class="t-secondary">{q}</li>{/each}</ol>
          </details>
        {/if}
      </section>
    {/if}
  {/if}
</div>

<style>
  .checks { display: grid; gap: var(--size-8); padding-top: var(--size-3); }
  .part { display: grid; gap: var(--size-3); }
  .part-head { display: flex; justify-content: space-between; align-items: baseline; gap: var(--size-3); }
  .part-head h3 { margin: 0; }
  .muted { color: var(--fg-muted); margin: 0; }
  .verdict { display: flex; gap: var(--size-2); align-items: flex-start; margin: 0; }
  .vglyph { display: inline-flex; padding-top: 2px; }
  .verdict[data-verdict="pass"] .vglyph { color: var(--fg-success); }
  .verdict[data-verdict="fail"] .vglyph { color: var(--fg-danger); }
  .rows { display: grid; margin: 0; padding: 0; border-top: 1px solid var(--border-subtle); }
  .row { display: grid; grid-template-columns: 96px minmax(0, 1fr) auto; gap: var(--size-3); align-items: start; padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .state { display: inline-flex; align-items: center; gap: var(--size-1); white-space: nowrap; padding-top: 1px; }
  .state[data-state="pass"] { color: var(--fg-success); }
  .state[data-state="fail"] { color: var(--fg-danger); }
  .state[data-state="skipped"], .state[data-state="not_configured"], .state[data-state="retry"] { color: var(--fg-muted); }
  .body { display: grid; gap: 2px; min-width: 0; }
  .body p { margin: 0; }
  .name { color: var(--fg); font-weight: 500; display: flex; align-items: baseline; gap: var(--size-2); }
  .tier { color: var(--fg-muted); font-weight: 400; text-transform: uppercase; letter-spacing: var(--tracking-label); }
  .says { color: var(--fg); overflow-wrap: anywhere; }
  .means { color: var(--fg-danger); }
  .src { color: var(--fg-muted); text-align: right; max-width: 160px; overflow-wrap: anywhere; }
  .rating { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--size-4); align-items: start; }
  .score { display: inline-flex; align-items: baseline; font-size: var(--text-h1); line-height: var(--text-h1-lh); }
  .score b { font-weight: 500; }
  .of { font-size: var(--text-label); color: var(--fg-muted); }
  .rbody { display: grid; gap: var(--size-2); }
  .rbody p { margin: 0; }
  .meter { height: 6px; border-radius: var(--radius-pill); background: var(--bg-element); overflow: hidden; max-width: 320px; }
  .meter i { display: block; height: 100%; width: var(--w); background: var(--fg); transform-origin: left; }
  .score[data-tone="high"] b { color: var(--fg); }
  .lists { display: grid; gap: var(--size-4); }
  @media (width >= 1280px) { .lists { grid-template-columns: 1fr 1fr; } }
  .k { color: var(--fg-muted); margin: 0 0 var(--size-1); }
  .notes { display: grid; gap: var(--size-2); margin: 0; padding: 0; }
  .notes li { display: grid; grid-template-columns: 16px minmax(0, 1fr); gap: var(--size-2); align-items: start; }
  .notes :global(svg) { margin-top: 2px; color: var(--fg-muted); }
  .flags :global(svg) { color: var(--fg-warning); }
  .qs summary { display: inline-flex; align-items: center; gap: var(--size-1); cursor: pointer; list-style: none; color: var(--fg); }
  .qs summary::-webkit-details-marker { display: none; }
  .qs summary :global(svg) { transition: rotate var(--motion-base) var(--ease-in-place); }
  .qs[open] summary :global(svg) { rotate: 90deg; }
  .qs ol { display: grid; gap: var(--size-2); margin: var(--size-2) 0 0; padding-left: var(--size-6); list-style: decimal; }
  @media (width < 640px) {
    .row { grid-template-columns: minmax(0, 1fr); gap: var(--size-1); }
    .src { text-align: left; max-width: none; }
  }
  @media (prefers-reduced-motion: no-preference) {
    .row { animation: asset-rise 480ms var(--ease-studio) both; animation-delay: calc(var(--i, 0) * 40ms); }
    .meter i { animation: asset-tick 300ms var(--ease-enter) both; }
  }
  @keyframes -global-asset-rise { from { opacity: 0; translate: 0 6px; } to { opacity: 1; translate: 0 0; } }
  @keyframes -global-asset-tick { from { transform: scaleX(0); } to { transform: scaleX(1); } }
</style>
