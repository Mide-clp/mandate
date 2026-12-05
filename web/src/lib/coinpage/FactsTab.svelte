<!-- Facts, /coin/{id}/facts: the line on what was gathered, the five check tiles, one card a group (Social activity,
     News, Holders, Pools and trading, Safety, Market), then what Mandate could not check. A row opens its fact in the
     panel. The numbers run in the note's own order, so a card need not start at 1. -->
<script lang="ts">
  import Icon from '$lib/ui/Icon.svelte';
  import { GROUPS, GROUP_NAME, ddt, atOn, type Fact } from '$lib/desk';
  import { getCoinView } from './view.svelte';
  import StateWord from './StateWord.svelte';
  import Spark from './Spark.svelte';

  const v = getCoinView();
  const d = $derived(v.d!);
  const sym = $derived(d.symbol || d.mint.slice(0, 4));
  const busy = $derived(d.state !== 'ready');
  const TILES = ['social', 'news', 'holders', 'liquidity', 'safety'] as const;
  const gapGroups = $derived(TILES.filter((g) => (d.checks[g]?.level ?? 'unknown') === 'unknown').length);
  const rows = (g: string) => d.facts.filter((f) => f.group === g);
  const tags = (f: Fact) => [...new Set(f.used.map((u) => (u === 'for' ? 'Case for' : u === 'against' ? 'Case against' : 'Condition')))];
  const open = (n: number) => (v.panel = { kind: 'fact', n });
  const key = (e: KeyboardEvent, n: number) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); open(n); } };
  function jump(e: MouseEvent, g: string) {
    const t = document.getElementById('g-' + g);
    if (!t) return;
    e.preventDefault();
    t.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start' });
  }
</script>

{#if d.state === 'writing'}
  <section class="sheet" aria-label="Where the note is up to"><div class="bar"><span>Where the note is up to</span><span class="who">1 of 4 done</span></div>
    <div class="steps">
      {#each [`Gathered ${d.facts.length} facts on ${sym}`, 'Read the news of the last 30 days', 'Writing the case for, the case against and the conditions', 'Checking every claim and every number against the facts'] as s, i (i)}
        <div class:todo={i > 0}><span class="stw" class:holds={i === 0}><Icon name={i === 0 ? 'check' : i === 1 ? 'clock' : 'dot'} /></span><span>{s}</span></div>
      {/each}
    </div>
  </section>
{/if}

<p class="muted" style="margin:{d.state === 'writing' ? 'var(--s4)' : '0'} 0 var(--s4);max-width:78ch">Mandate gathered {d.facts.length} {d.facts.length === 1 ? 'fact' : 'facts'} on {sym}{#if d.facts_at}{' at '}{atOn(d.facts_at)}{/if}{#if gapGroups}, and could not check {gapGroups} {gapGroups === 1 ? 'group' : 'groups'}{/if}. {busy ? 'A note is written from these facts and nothing else.' : 'The note was written from these facts and nothing else. Select a fact to see its source.'}</p>

<div class="checks" aria-label="The five checks">
  {#each TILES as g (g)}
    {@const l = d.checks[g] ?? { level: 'unknown', reason: '' }}
    <a href={'#g-' + g} onclick={(e) => jump(e, g)}><b>{GROUP_NAME[g]}</b><StateWord s={l.level} level /><small>{l.reason}</small></a>
  {/each}
</div>

{#each GROUPS as [g, name] (g)}
  {@const rs = rows(g)}
  {#if rs.length || (g === 'news' && d.news.length)}
    <div class="below"><section class="sheet" id={'g-' + g} aria-label={name}>
      <div class="bar"><span>{name}</span>{#if g !== 'market' && d.checks[g]}<span class="who" style="font-weight:600"><StateWord s={d.checks[g]!.level} level /></span>{/if}</div>
      {#if rs.length}
        <table class="tbl ftbl"><thead><tr><th>No.</th><th>Fact</th><th>Number</th><th>Source</th><th>Answered</th></tr></thead><tbody>
          {#each rs as f (f.n)}
            <tr tabindex="0" aria-selected={v.panel?.kind === 'fact' && v.panel.n === f.n} onclick={() => open(f.n)} onkeydown={(e) => key(e, f.n)}>
              <td class="no"><span class="cite plain">{f.n}</span></td>
              <td class="lb">{f.label}{#if f.sub}<small>{f.sub}</small>{/if}{#if !busy && tags(f).length}<div>{#each tags(f) as u (u)}<span class="used">{u}</span>{/each}</div>{/if}</td>
              <td class="vl">{f.display}<Spark t={f.trend} /></td>
              <td class="so">{f.source}</td>
              <td class="tm">{ddt(f.as_of)}</td>
            </tr>
          {/each}
        </tbody></table>
      {/if}
      {#if g === 'news' && d.news.length}
        <table class="tbl ftbl"><thead><tr><th></th><th>Headline</th><th></th><th>Source</th><th>Published</th></tr></thead><tbody>
          {#each d.news as a, i (i)}
            <tr class="nw"><td class="no"></td><td class="lb"><a href={a.url} target="_blank" rel="noopener noreferrer">{a.title}</a></td><td class="vl"></td><td class="so">{a.publisher || new URL(a.url).hostname}</td><td class="tm">{a.published ?? ''}</td></tr>
          {/each}
        </tbody></table>
        <p class="xline">These articles have no number: Mandate read them, and no claim in the note may cite them.</p>
      {/if}
      {#if g === 'social' && d.x_search}
        <p class="xline"><b>What search says about X.</b> {d.x_search} This is a search of x.com, not a count, and no claim in the note may rest on it.</p>
      {/if}
    </section></div>
  {/if}
{/each}

<div class="below"><section class="sheet" id="g-gaps" aria-label="What Mandate could not check">
  <div class="bar"><span>What Mandate could not check</span></div>
  {#if d.missing.length}
    <ul class="gaps">{#each d.missing as m, i (i)}<li><Icon name="gap" /><span><b style="font-weight:600">{m.label}</b><small>{m.reason}{#if m.label !== GROUP_NAME[m.group]} {GROUP_NAME[m.group]}.{/if}</small></span></li>{/each}</ul>
  {/if}
  <p class="note3">A missing fact is never guessed, and the note may not use it. A condition can only rest on a number Mandate can get again every day.</p>
</section></div>
