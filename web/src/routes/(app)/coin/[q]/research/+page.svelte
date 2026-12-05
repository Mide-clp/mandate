<!-- A deep dive, opened from its coin: what each researcher found, what the second pass attacked, what was kept.
     Claims and sources only. -->
<script lang="ts">
  import { page } from '$app/state';
  import { api, ApiError } from '$lib/api';
  import { short } from '$lib/format';
  import { ddt } from '$lib/desk';
  import Icon from '$lib/kit/Icon.svelte';
  import Mark from '$lib/kit/Mark.svelte';
  import Foot from '$lib/kit/Foot.svelte';

  type Claim = { text: string; source: string; trust: string; kept: boolean };
  type Dive = {
    symbol: string;
    at: string;
    facts?: number;
    sources: number;
    claims: number;
    kept: number;
    roles: { name: string; what?: string; summary: string; claims: Claim[] }[];
    attacks: { text: string; outcome: string }[];
    confidence_before: number | null;
    confidence_after: number | null;
    sources_by_name?: { name: string; count: number }[];
  };
  const q = $derived((page.params.q ?? '').trim());
  let d = $state<Dive | null>(null);
  let none = $state('');
  $effect(() => {
    const want = q;
    d = null;
    none = '';
    api<Dive>(`/api/coin/${encodeURIComponent(want)}/research`).then(
      (x) => want === q && (d = x),
      (e) => (none = e instanceof ApiError && e.status !== 404 && e.sentence ? e.sentence : 'A deep dive is the research behind a note: four researchers and a second pass. When Mandate has run one on this coin, it opens here.')
    );
  });
  const sym = $derived(d?.symbol || (q.length > 20 ? short(q) : q.toUpperCase()));
  const coin = $derived(`/coin/${encodeURIComponent(q)}`);
  const TR: Record<string, string> = { direct: 'Direct data', reported: 'Reported by others', project: 'From the project', unverified: 'Unverified' };
</script>

<svelte:head><title>Deep dive on {sym} · Mandate</title></svelte:head>
{#if none}
  <header class="ph"><p class="eyebrow"><a href={coin}>{sym}</a> · Deep dive</p><h1 class="h1">Mandate has no deep dive on {sym} yet.</h1><p class="lede">{none}</p><p class="act"><a class="btn" href={coin}>Open {sym}<Icon name="right" /></a></p></header><Foot />
{:else if !d}
  <p class="wait">Opening the deep dive…</p>
{:else}
  <header class="ph">
    <p class="eyebrow"><a href={coin}>{sym}</a> · Deep dive · {ddt(d.at)}</p>
    <h1 class="h1">Four researchers read {d.sources} sources. {d.kept} of their {d.claims} claims were kept.</h1>
    <p class="lede">A deep dive is the research behind a note. Each researcher may only record a claim with its source. A second pass attacks the claims, and the note is then written from what is left.</p>
    <p class="act"><a class="btn" href={coin}>Read the note on {sym}<Icon name="right" /></a></p>
  </header>
  <div class="pipe">
    <div><b>Facts</b><span>{d.facts != null ? `${d.facts} gathered in code, each with its source` : 'Gathered in code, each with its source'}</span></div>
    <div><b>Four researchers</b><span>The project, social activity, the story, on Solana</span></div>
    <div><b>A second pass</b><span>Told to disagree; {d.claims - d.kept} claims taken out</span></div>
    <div><b>The note</b><span>Written from the {d.kept} kept claims only</span></div>
    <div><b>How sure</b><span>{d.confidence_after != null ? `Added up in code: ${d.confidence_after} of 100` : 'Added up in code'}</span></div>
  </div>
  <section class="sec">
    <header><h2 class="h2">What each researcher found</h2><span class="by">A claim with one weak source is taken out</span></header>
    {#each d.roles as r (r.name)}
      <div class="role">
        <div><h3>{r.name}</h3>{#if r.what}<p class="what">{r.what}</p>{/if}<p class="sum">{r.summary}</p></div>
        <ul class="cl">{#each r.claims as c, i (i)}<li><span class:strike={!c.kept}>{c.text}</span><span class="src">{c.source}<br /><span class="faint">{TR[c.trust] ?? c.trust}</span></span><span class="out">{#if c.kept}<Mark st="holds" word="Kept" />{:else}<Mark st="unknown" word="Taken out" />{/if}</span></li>{/each}</ul>
      </div>
    {/each}
  </section>
  {#if d.attacks.length}
    <section class="sec">
      <header><h2 class="h2">What the second pass attacked</h2>{#if d.confidence_before != null && d.confidence_after != null}<span class="by">How sure: {d.confidence_before} before, {d.confidence_after} after</span>{/if}</header>
      <ul class="rows att">{#each d.attacks as a, i (i)}<li><span class="a">{a.text}</span><span class="o">{a.outcome}</span></li>{/each}</ul>
      <p class="note">The second pass cannot add facts. It can only weaken or remove claims, and lower how sure the note is.</p>
    </section>
  {/if}
  {#if d.sources_by_name?.length}
    <section class="sec">
      <header><h2 class="h2">Every source</h2><span class="by">{d.sources} read, each kept as it answered</span></header>
      <p class="lede srcs">{d.sources_by_name.map((s) => `${s.name} (${s.count})`).join(', ')}. Each one is stored with the time it answered, so a number on the note can be traced to what the source said that day.</p>
    </section>
  {/if}
  <Foot />
{/if}

<style>
  .act { margin-top: 18px; }
  .srcs { font-size: 16px; padding: 16px 0; }
  .pipe { display: grid; grid-template-columns: repeat(5, 1fr); margin-top: 28px; border-top: 1px solid var(--ink); border-bottom: 1px solid var(--ink); counter-reset: p; }
  .pipe > div { counter-increment: p; padding: 14px 16px 16px 0; position: relative; }
  .pipe > div + div { padding-left: 16px; border-left: 1px solid var(--rule); }
  .pipe b { display: block; font-weight: 600; }
  .pipe b::before { content: counter(p) '. '; color: var(--ink-3); font-weight: 500; }
  .pipe span { font-size: 13px; color: var(--ink-2); }
  .role { display: grid; grid-template-columns: 300px minmax(0, 1fr); gap: 40px; padding: 24px 0; border-bottom: 1px solid var(--rule); }
  .role h3 { font: 500 22px/1.2 var(--serif); }
  .role .what { font-size: 13px; color: var(--ink-3); margin-top: 4px; }
  .role .sum { font: 400 16px/1.55 var(--serif); margin-top: 12px; }
  .cl { list-style: none; margin: 0; padding: 0; }
  .cl li { display: grid; grid-template-columns: 1fr 150px 110px; gap: 14px; padding: 10px 0; border-bottom: 1px solid var(--rule); align-items: baseline; font-size: 15px; }
  .cl li:last-child { border: 0; }
  .cl .src { color: var(--ink-2); font-size: 13.5px; }
  .cl .out { text-align: right; font-size: 13.5px; }
  .att > li { grid-template-columns: 1fr 300px; }
  .att .a { font: 400 17px/1.5 var(--serif); }
  .att .o { color: var(--ink-2); font-size: 14px; }
  @media (max-width: 860px) {
    .pipe { grid-template-columns: 1fr; }
    .pipe > div + div { padding-left: 0; border-left: 0; border-top: 1px solid var(--rule); }
    .role { grid-template-columns: 1fr; gap: 12px; }
    .cl li { grid-template-columns: 1fr; gap: 2px; }
    .cl .out { text-align: left; }
    .att > li { grid-template-columns: 1fr; gap: 4px; }
  }
</style>
