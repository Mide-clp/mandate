<!-- The research behind the page: what the deep dive found, in the reader's words, with a way into the deep dive. -->
<script lang="ts">
  import type { CoinResearch } from './api';
  import { benchWord, claims, diveView, of100, partWord, ratingWord, rowState, readerLines, noStance, RESEARCHERS } from './words';
  import { dd } from '$lib/desk';
  import Icon from '$lib/kit/Icon.svelte';

  let { r, sym }: { r: CoinResearch; sym: string } = $props();
  const rep = $derived(r.report?.report ?? null);
  const risks = $derived(readerLines(rep?.risks));
  const unknowns = $derived(readerLines(rep?.unknowns));
  const call = $derived(r.report?.call ?? null);
  const dive = $derived(r.dive);
  const view = $derived(dive ? diveView(dive, r.report) : null);
  const all = $derived(claims(r.report?.evidence ?? [], dive?.attacks ?? []).filter((c) => c.kept).sort((a, b) => b.weight - a.weight));
  const direction = $derived(call?.direction ?? dive?.report?.direction ?? null);
  const bench = $derived(benchWord(call?.benchmark ?? dive?.report?.benchmark));
  const days = $derived(call?.horizon_days ?? dive?.report?.horizon_days ?? null);
  const sure = $derived(of100(rep?.confidence));
  const strength = $derived(rep?.score_total != null ? Math.round(rep.score_total) : null);
  const parts = $derived(Object.entries(rep?.score_components?.components ?? {}).filter(([, p]) => p && p.max > 0));
  // the newest deep dive that has not ended in a report: research going on now
  const open = $derived(r.dives.find((d) => ['running', 'waiting', 'unfinished'].includes(rowState(d)) && (!rep || Date.parse(d.started_at) > Date.parse(rep.created_at))) ?? null);
  const pending = $derived(!rep && !open && (r.finding?.research?.running || !!r.finding?.research?.job_status));
  const diveHref = $derived(dive ? `/research/deep-dive/${encodeURIComponent(dive.bundle.id)}` : null);
  const misses = $derived(call?.what_market_misses && !/^none/i.test(call.what_market_misses) ? call.what_market_misses : '');
</script>

<section class="sec" id="research">
  <header><h2 class="h2">The research behind it</h2>{#if diveHref}<a class="more" href={diveHref}>Open the deep dive</a>{/if}</header>
  {#if rep}
    <p class="lede say0">A deep dive on {dd(rep.created_at)}{view?.sources.length ? ` read ${view.sources.length} ${view.sources.length === 1 ? 'source' : 'sources'}` : ' looked at the project, social activity, the story and on-chain data'}.{view && view.total ? ` ${view.kept} of ${view.total} claims held up.` : ''}</p>
    <div class="kpis" style="--n:{[direction, sure, strength].filter((x) => x != null && x !== '').length || 1}">
      {#if ratingWord(direction)}<div><span class="lab">The longer view</span><p class="v">{ratingWord(direction)} against {bench}</p>{#if days}<p class="s">Over {days} days</p>{/if}</div>{/if}
      {#if sure != null}<div><span class="lab">How sure{days ? `, over ${days} days` : ''}</span><p class="v">{sure} <small>of 100</small></p></div>{/if}
      {#if strength != null}<div><span class="lab">Evidence strength</span><p class="v">{strength} <small>of 100</small></p><p class="s">From the claims that held up.</p></div>{/if}
    </div>
    {#if rep.summary}<p class="say">{noStance(rep.summary)}</p>{/if}
    {#if all.length}
      <div class="two">
        {#each [['for', 'Strongest for'], ['against', 'Strongest against']] as [side, title] (side)}
          {@const top = all.filter((c) => c.side === side).slice(0, 3)}
          {#if top.length}<div><p class="sub">{title}</p><ul class="plain">{#each top as c (c.key)}<li>{c.text}<small>{#if c.url}<a href={c.url} target="_blank" rel="noopener noreferrer">{c.host}</a>{:else}{c.host}{/if}{c.trust ? ` · ${c.trust}` : ''}</small></li>{/each}</ul></div>{/if}
        {/each}
      </div>
    {/if}
    {#if misses}<p class="sub">What the price may be missing</p><p class="say sm">{misses}</p>{/if}
    {#if risks.length || unknowns.length}
      <div class="two">
        {#if risks.length}<div><p class="sub">Risks the research names</p><ul class="plain">{#each risks as t, i (i)}<li>{t}</li>{/each}</ul></div>{/if}
        {#if unknowns.length}<div><p class="sub">What it could not find out</p><ul class="plain">{#each unknowns as t, i (i)}<li>{t}</li>{/each}</ul></div>{/if}
      </div>
    {/if}
    {#if parts.length && strength != null}
      <p class="sub">How "evidence strength {strength} of 100" adds up</p>
      <ul class="rows parts">{#each parts as [k, p] (k)}<li><span>{partWord(k)}</span><span class="bar"><i style="width:{Math.max(0, Math.min(100, (p.points / p.max) * 100))}%"></i></span><span class="n"><b>{Math.round(p.points)}</b> of {p.max}</span></li>{/each}</ul>
    {/if}
  {/if}
  {#if open}
    {@const st = rowState(open)}
    <a class="now" href="/research/deep-dive/{encodeURIComponent(open.id)}">
      <span>{#if st === 'running'}<b>A new deep dive on {sym} is in progress.</b> It started on {dd(open.started_at)}; this page changes when it is finished.{:else if st === 'unfinished'}<b>The last research on {sym} did not finish.</b> Mandate will try again.{:else}<b>Research on {sym} has not started yet.</b> The report will appear here.{/if}</span><Icon name="right" />
    </a>
  {:else if !rep}
    <p class="none">{#if pending}Research on {sym} has not started yet. The report will appear here.{:else}Mandate has no deep dive on {sym} yet. When it has one, what it found opens here.{/if}</p>
    <ul class="five">{#each RESEARCHERS as [k, name, what] (k)}<li><b>{name}</b><span>{what}</span></li>{/each}<li><b>The case against</b><span>A fifth argues against the other four</span></li></ul>
  {/if}
</section>

<style>
  .say0 { font-size: 16px; padding: 14px 0 4px; }
  .kpis { margin-top: 14px; }
  .kpis .v { font-size: 24px; }
  .say { font: 400 17px/1.55 var(--serif); max-width: 68ch; padding: 16px 0 6px; }
  .say.sm { padding-top: 0; font-size: 16px; }
  .two { display: grid; grid-template-columns: 1fr 1fr; gap: 0 40px; }
  .plain { list-style: none; margin: 0; padding: 0; }
  .plain li { padding: 12px 0; border-bottom: 1px solid var(--rule); font: 400 16px/1.5 var(--serif); }
  .plain small { display: block; font: 400 13px var(--sans); color: var(--ink-3); margin-top: 2px; }
  .sub { font: 600 13px var(--sans); color: var(--ink-2); padding: 16px 0 6px; }
  .parts > li { grid-template-columns: 1fr 140px 70px; align-items: center; padding: 10px 0; }
  .parts .bar { height: 6px; background: var(--sunk); border-radius: 3px; }
  .parts .bar i { display: block; height: 100%; background: var(--ink); border-radius: 3px; }
  .parts .n { text-align: right; }
  .none { padding: 14px 0; border-bottom: 1px solid var(--rule); color: var(--ink-2); }
  .now { display: grid; grid-template-columns: 1fr 16px; gap: 12px; align-items: center; padding: 14px 0; border-bottom: 1px solid var(--rule); color: var(--ink); text-decoration: none; }
  .now:hover { background: var(--sunk); }
  .now :global(.ic) { width: 14px; height: 14px; color: var(--ink-3); }
  .five { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(5, 1fr); border-bottom: 1px solid var(--rule); }
  .five li { padding: 12px 14px 14px 0; }
  .five li + li { padding-left: 14px; border-left: 1px solid var(--rule); }
  .five b { display: block; font-weight: 600; font-size: 14.5px; }
  .five span { font-size: 13px; color: var(--ink-2); }
  @media (max-width: 860px) {
    .two { grid-template-columns: 1fr; }
    .parts > li { grid-template-columns: 1fr 70px; }
    .parts .bar { display: none; }
    .five { grid-template-columns: 1fr; }
    .five li + li { padding-left: 0; border-left: 0; border-top: 1px solid var(--rule); }
  }
</style>
