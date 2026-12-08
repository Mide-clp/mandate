<!-- The sources: the community numbers, every source Mandate used, and how many it opened.
     It also lists what Mandate could not read, and other places that show the coin and the project. -->
<script lang="ts">
  import type { RecordRead, Part } from './read';
  import { plainGaps, safeUrl } from './words';
  import { dd } from '$lib/desk';
  import Icon from '$lib/kit/Icon.svelte';

  let { record, part, sym }: { record: RecordRead; part: Part | null; sym: string } = $props();
  const gapLines = $derived(plainGaps([], record.gaps, sym));
  const KIND: Record<string, string> = { data: 'Data', project: 'The project', news: 'News', social: 'Social', chain: 'Solana' };
  const social = $derived(record.social.filter((f) => f.display));
  const sources = $derived([...record.sources].sort((a, b) => b.count - a.count));
  const total = $derived(sources.reduce((n, s) => n + s.count, 0));
  const opened = $derived(sources.reduce((n, s) => n + s.opened, 0));
  const most = $derived(Math.max(1, ...sources.map((s) => s.count)));
  const links = (l: { label: string; url: string; from: string }[]) => l.filter((x) => safeUrl(x.url));
</script>

<section class="sec" id="sources">
  <header><h2 class="h2">Where it comes from</h2>{#if total}<span class="by">{sources.length} {sources.length === 1 ? 'source' : 'sources'} · Mandate opened {opened} of {total} pages itself</span>{/if}</header>
  {#if part && part.state !== 'ready' && part.line}<p class="wait" role="status">{part.line}</p>{/if}

  {#if social.length}
    <h3 class="sub">Its community, counted</h3>
    <dl class="tiles">{#each social as f (f.key)}<div><dt>{f.label}</dt><dd>{f.display}</dd><p>{f.sub ? f.sub + ' · ' : ''}From {f.source}</p></div>{/each}</dl>
  {/if}

  {#if sources.length}
    <h3 class="sub">Every source<span>Darker: pages Mandate opened and read itself</span></h3>
    <ul class="srcs">
      {#each sources as s (s.name + s.kind)}
        <li><span class="nm">{s.name}<small>{KIND[s.kind] ?? s.kind}</small></span><span class="bar" role="img" aria-label="{s.opened} of {s.count} opened"><i class="all" style="width:{((s.count / most) * 100).toFixed(1)}%"></i><i class="op" style="width:{((s.opened / most) * 100).toFixed(1)}%"></i></span><span class="ct">{s.opened} of {s.count}</span><span class="at">{s.last_at ? dd(s.last_at) : ''}</span></li>
      {/each}
    </ul>
  {/if}

  {#if gapLines.length}
    <h3 class="sub">What Mandate could not read</h3>
    <ul class="plain">{#each gapLines as g (g)}<li>{g}</li>{/each}</ul>
  {/if}

  {#if links(record.find_it).length}<p class="links"><span class="faint">See {sym} elsewhere</span>{#each links(record.find_it) as l (l.url)}<a href={l.url} target="_blank" rel="noopener noreferrer">{l.label}<Icon name="out" /></a>{/each}</p>{/if}
  {#if links(record.project).length}<p class="links"><span class="faint">The project's own links</span>{#each links(record.project) as l (l.url)}<a href={l.url} target="_blank" rel="noopener noreferrer" title="From {l.from}">{l.label}<Icon name="out" /></a>{/each}</p>{/if}
</section>

<style>
  .sub { display: flex; justify-content: space-between; gap: 12px; align-items: baseline; font: 600 13px var(--sans); color: var(--ink-2); margin: 24px 0 0; }
  .sub span { font-weight: 400; color: var(--ink-3); }
  .tiles { display: grid; grid-template-columns: repeat(4, 1fr); margin: 8px 0 0; border-top: 1px solid var(--ink); border-bottom: 1px solid var(--rule); }
  .tiles > div { padding: 12px 16px 12px 0; }
  .tiles > div + div { padding-left: 16px; border-left: 1px solid var(--rule); }
  .tiles dt { font-size: 13px; color: var(--ink-3); }
  .tiles dd { margin: 3px 0 0; font-weight: 600; font-size: 19px; font-variant-numeric: tabular-nums; }
  .tiles p { margin: 3px 0 0; font-size: 12.5px; color: var(--ink-3); }
  .srcs { list-style: none; margin: 8px 0 0; padding: 0; }
  .srcs li { display: grid; grid-template-columns: 190px 1fr 70px 64px; gap: 12px; align-items: center; padding: 7px 0; border-bottom: 1px solid var(--rule); font-size: 14.5px; }
  .nm small { margin-left: 8px; font-size: 12.5px; color: var(--ink-3); }
  .bar { position: relative; display: block; height: 8px; }
  .bar i { position: absolute; left: 0; top: 0; height: 100%; border-radius: 2px; }
  .bar .all { background: var(--rule-2); }
  .bar .op { background: var(--ink); }
  .ct { text-align: right; font-variant-numeric: tabular-nums; font-size: 13.5px; }
  .at { text-align: right; font-size: 12.5px; color: var(--ink-3); }
  .plain { margin: 8px 0 0; padding-left: 18px; font-size: 15px; line-height: 1.55; }
  .links { display: flex; gap: 6px 16px; flex-wrap: wrap; margin-top: 16px; font-size: 14px; }
  .links a { display: inline-flex; gap: 4px; align-items: center; }
  .links :global(.ic) { width: 12px; height: 12px; }
  @media (max-width: 860px) {
    .tiles { grid-template-columns: 1fr 1fr; }
    .tiles > div { border-left: 0 !important; padding-left: 0 !important; border-bottom: 1px solid var(--rule); }
    .srcs li { grid-template-columns: 1fr 70px; }
    .srcs .bar { grid-column: 1 / -1; order: 3; }
    .srcs .at { display: none; }
  }
</style>
