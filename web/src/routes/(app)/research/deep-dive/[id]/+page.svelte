<!-- A deep dive: each researcher's section with its claims and sources, and the case against with each claim's result.
     Then the total and every source. Claims and sources only. -->
<script lang="ts">
  import { page } from '$app/state';
  import { ApiError } from '$lib/api';
  import { short } from '$lib/format';
  import { ddy } from '$lib/desk';
  import { getDive, getDives, getReport, getSubject, type Dive, type DiveRow, type ReportAnswer, type SubjectAnswer } from '$lib/research/api';
  import { benchWord, DIVE_MARK, diveView, of100, ratingWord, rowState } from '$lib/research/words';
  import Icon from '$lib/kit/Icon.svelte';
  import Mark from '$lib/kit/Mark.svelte';
  import Foot from '$lib/kit/Foot.svelte';

  const id = $derived(page.params.id ?? '');
  let d = $state<Dive | null>(null);
  let rep = $state<ReportAnswer | null>(null);
  let subj = $state<SubjectAnswer | null>(null);
  let others = $state<DiveRow[]>([]);
  let none = $state<'' | 'missing' | 'trouble'>('');
  let timer: ReturnType<typeof setTimeout> | undefined;

  function load(want: string) {
    getDive(want).then(
      (x) => {
        if (want !== id) return;
        d = x;
        if (x.report?.id && rep?.report.id !== x.report.id) getReport(x.report.id).then((r) => want === id && (rep = r), () => {});
        const sid = x.bundle.subject_id;
        if (sid && !subj) {
          getSubject(sid).then((s) => want === id && (subj = s), () => {});
          getDives(sid).then((l) => want === id && (others = [...l].sort((a, b) => Date.parse(b.started_at) - Date.parse(a.started_at))), () => {});
        }
        // The page reads research in progress again without a reload.
        if (x.bundle.status !== 'done' && x.bundle.status !== 'failed' && x.bundle.status !== 'cancelled') timer = setTimeout(() => load(want), 10000);
      },
      (e) => want === id && (none = e instanceof ApiError && e.status === 404 ? 'missing' : 'trouble')
    );
  }
  $effect(() => {
    const want = id;
    d = null;
    rep = null;
    subj = null;
    others = [];
    none = '';
    load(want);
    return () => clearTimeout(timer);
  });

  const mint = $derived(subj?.subject.identifier ?? '');
  const sym = $derived(subj?.token?.symbol || subj?.subject.name || (mint ? short(mint) : 'this coin'));
  const coin = $derived(mint ? `/coin/${encodeURIComponent(mint)}` : '/research');
  const v = $derived(d ? diveView(d, rep) : null);
  const sure = $derived(of100(d?.report?.confidence));
  const strength = $derived(d?.report?.score_total != null ? Math.round(d.report.score_total) : null);
  const rating = $derived(ratingWord(rep?.call?.direction ?? d?.report?.direction));
  const days = $derived(rep?.call?.horizon_days ?? d?.report?.horizon_days ?? null);
  const top = $derived(Math.max(1, ...(v?.sources ?? []).map((s) => s[1])));
  const slug = (n: string) => n.toLowerCase().replace(/[^a-z]+/g, '-');
</script>

<svelte:head><title>Deep dive on {sym} · Mandate</title></svelte:head>

{#snippet crumb()}<p class="eyebrow"><a href="/research">Research</a> · <a href={coin}>{sym}</a> · Deep dive{d ? ` · ${ddy(d.bundle.started_at)}` : ''}</p>{/snippet}

{#if none}
  <header class="ph">
    <p class="eyebrow"><a href="/research">Research</a> · Deep dive</p>
    <h1 class="h1">{none === 'missing' ? 'There is no deep dive at this address.' : 'Mandate could not open this deep dive just now.'}</h1>
    <p class="lede">{none === 'missing' ? 'A deep dive is opened from its coin, or from Research.' : 'Try again in a minute.'}</p>
    <p class="act"><a class="btn" href="/research">Open Research<Icon name="right" /></a></p>
  </header>
  <Foot />
{:else if !d || !v}
  <p class="wait">Opening the deep dive…</p>
{:else if v.state === 'unfinished' || v.state === 'empty'}
  <header class="ph">
    {@render crumb()}
    <h1 class="h1">{v.state === 'empty' ? `This research ended without a report on ${sym}.` : `This research on ${sym} did not finish.`}</h1>
    <p class="lede">Nothing was written down from it. Mandate will try again on its own; the result appears here and on {sym}'s page.</p>
    <p class="act"><a class="btn" href={coin}>Open {sym}<Icon name="right" /></a></p>
  </header>
  <Foot />
{:else if v.state !== 'done'}
  <header class="ph">
    {@render crumb()}
    <h1 class="h1">{v.state === 'running' ? `Research on ${sym} is in progress.` : `Research on ${sym} has not started yet.`}</h1>
    <p class="lede">Four researchers look at the project, social activity, the story and on-chain data. A fifth then argues against them. You can leave and come back; this page follows it.</p>
  </header>
  <ol class="steps">
    {#each v.roles as r (r.key)}<li class:todo={r.word[1] === 'dash'}><Icon name={r.word[1]} /><span>{#if r.run?.status === 'running'}<b>{r.name}</b>{:else}{r.name}{/if}</span><span class="muted">{r.word[0]}{r.run?.status === 'done' && r.count ? ` · ${r.count} ${r.count === 1 ? 'claim' : 'claims'}` : ''}</span></li>{/each}
    <li class="todo"><Icon name="dash" /><span>The case against</span><span class="muted">After the four</span></li>
  </ol>
  <Foot />
{:else}
  <header class="ph">
    {@render crumb()}
    <h1 class="h1">{#if v.total}Four researchers found {v.total} claims on {sym}. {v.kept} of them held up.{:else}Four researchers looked at {sym}.{/if}</h1>
    <p class="lede">A deep dive is the research behind {sym}'s page. Each researcher writes down only what a source says. A fifth argues against them, and a claim that cannot stand is taken out.</p>
    <p class="act"><a class="btn" href={coin}>Open {sym}<Icon name="right" /></a></p>
  </header>
  <div class="five">
    {#each v.roles as r (r.key)}<a href="#{slug(r.name)}"><b>{r.name}</b><small>{r.claims.length ? `${r.claims.length} ${r.claims.length === 1 ? 'claim' : 'claims'}, ${r.kept} held up` : r.word[0]}</small></a>{/each}
    <a href="#against"><b>The case against</b><small>{v.against.length} {v.against.length === 1 ? 'objection' : 'objections'}</small></a>
  </div>
  <section class="sec">
    <header><h2 class="h2">What each researcher found</h2><span class="by">Every claim with its source</span></header>
    {#each v.roles as r (r.key)}
      <div class="role" id={slug(r.name)}>
        <div><h3>{r.name}</h3><p class="what">{r.what}</p>{#if r.summary}<p class="sum">{r.summary}</p>{/if}<p class="cnt">{r.claims.length ? `${r.claims.length} ${r.claims.length === 1 ? 'claim' : 'claims'}, ${r.kept} held up` : r.word[0]}</p></div>
        {#if r.claims.length}
          <ul class="cl">
            {#each r.claims as c (c.key)}
              <li><span class="c"><span class:strike={!c.kept}>{c.text}</span><small>Counts {c.side === 'for' ? 'for' : 'against'} {sym}</small></span><span class="src">{#if c.url}<a href={c.url} target="_blank" rel="noopener noreferrer">{c.host}</a>{:else}{c.host}{/if}{#if c.trust}<br /><span class="faint">{c.trust}</span>{/if}</span><span class="out">{#if c.kept}<Mark st="holds" word="Held up" />{:else}<Mark st="unknown" word="Taken out" />{/if}</span></li>
            {/each}
          </ul>
        {:else}<p class="nocl">{r.run?.status === 'done' ? 'It found nothing it could put a source to.' : 'This part of the research did not finish.'}</p>{/if}
      </div>
    {/each}
  </section>
  <section class="sec" id="against">
    <header><h2 class="h2">The case against</h2><span class="by">{v.against.length} {v.against.length === 1 ? 'objection' : 'objections'}</span></header>
    {#if v.against.length}
      <ul class="rows att">{#each v.against as a, i (i)}<li><span class="a">{a.text}{#if a.about}<small>About: "{a.about}"</small>{/if}</span><span class="o"><b>{a.outcome}</b>{#if a.settle}What would settle it: {a.settle}{/if}</span></li>{/each}</ul>
    {:else}<p class="nocl">No objections were raised.</p>{/if}
  </section>
  {#if d.report}
    <section class="sec" id="sum">
      <header><h2 class="h2">What it added up to</h2><a class="more" href="{coin}#research">Read it on {sym}'s page</a></header>
      <div class="kpis" style="--n:{[rating, sure, strength].filter((x) => x != null && x !== '').length || 1}">
        {#if rating}<div><span class="lab">The longer view</span><p class="v">{rating} against {benchWord(rep?.call?.benchmark ?? d.report.benchmark)}</p>{#if days}<p class="s">Over {days} days</p>{/if}</div>{/if}
        {#if sure != null}<div><span class="lab">How sure{d.report.horizon_days ? `, over ${d.report.horizon_days} days` : ''}</span><p class="v">{sure} <small>of 100</small></p></div>{/if}
        {#if strength != null}<div><span class="lab">Evidence strength</span><p class="v">{strength} <small>of 100</small></p><p class="s">From the claims that held up.</p></div>{/if}
      </div>
      {#if d.report.summary}<p class="say">{d.report.summary}</p>{/if}
    </section>
  {/if}
  {#if v.sources.length}
    <section class="sec">
      <header><h2 class="h2">Every source</h2><span class="by">{v.sources.length} {v.sources.length === 1 ? 'site' : 'sites'} · {v.total} claims</span></header>
      <ul class="rows srcs">{#each v.sources as [name, n] (name)}<li><span>{name}</span><span class="bar"><i style="width:{(n / top) * 100}%"></i></span><span class="n">{n}</span></li>{/each}</ul>
      <p class="note">Each source is kept with the time it was read, so a claim can be traced to what the source said that day.</p>
    </section>
  {/if}
  {#if others.length > 1}
    <section class="sec">
      <header><h2 class="h2">Every deep dive on {sym}</h2></header>
      <div class="rows old">{#each others as o (o.id)}{@const m = DIVE_MARK[rowState(o)]}<a href="/research/deep-dive/{encodeURIComponent(o.id)}"><b>{ddy(o.started_at)}</b><span><Mark st={m[0]} word={m[1]} /></span><span>{#if o.id === id}<span class="tag">This page</span>{/if}</span><Icon name="right" /></a>{/each}</div>
    </section>
  {/if}
  <Foot />
{/if}

<style>
  .act { margin-top: 18px; }
  .five { display: grid; grid-template-columns: repeat(5, 1fr); margin-top: 28px; border-top: 1px solid var(--ink); border-bottom: 1px solid var(--ink); }
  .five > a { padding: 14px 16px 16px 0; color: var(--ink); text-decoration: none; min-width: 0; }
  .five > a + a { padding-left: 16px; border-left: 1px solid var(--rule); }
  .five b { display: block; font-weight: 600; }
  .five small { display: block; font-size: 13px; color: var(--ink-2); margin-top: 2px; }
  .five a:hover b { text-decoration: underline; text-underline-offset: 3px; }
  .role { display: grid; grid-template-columns: 300px minmax(0, 1fr); gap: 40px; padding: 24px 0; border-bottom: 1px solid var(--rule); scroll-margin-top: 80px; }
  .role h3 { font: 500 22px/1.2 var(--serif); }
  .what { font-size: 13px; color: var(--ink-3); margin-top: 4px; }
  .sum { font: 400 16px/1.55 var(--serif); margin-top: 12px; }
  .cnt { font-size: 13px; color: var(--ink-2); margin-top: 12px; }
  .cl { list-style: none; margin: 0; padding: 0; }
  .cl li { display: grid; grid-template-columns: 1fr 170px 110px; gap: 14px; padding: 10px 0; border-bottom: 1px solid var(--rule); align-items: baseline; font-size: 15px; }
  .cl li:last-child { border: 0; }
  .cl .c small { display: block; color: var(--ink-3); font-size: 12.5px; margin-top: 2px; }
  .cl .src { color: var(--ink-2); font-size: 13.5px; overflow-wrap: anywhere; }
  .cl .out { text-align: right; font-size: 13.5px; }
  .nocl { padding: 14px 0; color: var(--ink-2); }
  .att > li { grid-template-columns: minmax(0, 1fr) 320px; }
  .att .a { font: 400 17px/1.5 var(--serif); }
  .att .a small { display: block; font: 400 13.5px/1.45 var(--sans); color: var(--ink-3); margin-top: 6px; }
  .att .o { color: var(--ink-2); font-size: 14px; }
  .att .o b { display: block; color: var(--ink); margin-bottom: 2px; }
  .kpis { margin-top: 0; border-top: 0; }
  .kpis .v { font-size: 24px; }
  .say { font: 400 18px/1.55 var(--serif); max-width: 68ch; padding: 18px 0; }
  .srcs > li { grid-template-columns: 1fr 120px 60px; align-items: center; }
  .srcs .bar { height: 6px; background: var(--sunk); border-radius: 3px; }
  .srcs .bar i { display: block; height: 100%; background: var(--ink-2); border-radius: 3px; }
  .srcs .n { text-align: right; font-weight: 600; }
  .old > a { grid-template-columns: 140px 1fr 110px 16px; align-items: center; }
  .old :global(.ic) { width: 14px; height: 14px; }
  .steps { list-style: none; margin: 24px 0 0; padding: 0; max-width: 560px; }
  .steps li { display: grid; grid-template-columns: 28px 1fr auto; gap: 8px; padding: 12px 0; border-bottom: 1px solid var(--rule); align-items: center; }
  .steps li.todo { color: var(--ink-3); }
  @media (max-width: 860px) {
    .five { grid-template-columns: 1fr 1fr; }
    .five > a { border-left: 0 !important; padding-left: 0 !important; border-bottom: 1px solid var(--rule); }
    .five > a:last-child { grid-column: 1 / -1; border-bottom: 0; }
    .role { grid-template-columns: 1fr; gap: 12px; }
    .cl li { grid-template-columns: 1fr; gap: 2px; }
    .cl .out { text-align: left; }
    .att > li { grid-template-columns: 1fr; gap: 6px; }
    .srcs > li { grid-template-columns: 1fr 40px; }
    .srcs .bar { display: none; }
    .old > a { grid-template-columns: 1fr 1fr 16px; }
    .old > a > span:nth-child(3) { display: none; }
  }
</style>
