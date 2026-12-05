<script lang="ts">
  /*
    Records > Researched (was /research until the stage pages, 12 Oct 2026; interaction-feel.md,
    wireframe docs/design/wireframes/research.md). Masthead; the
    section strip; the ratings ticker; the lede; the desk: five pop-out cards in Home's language (the strongest case,
    where every asset stands, the latest ratings, the typical score, the practice positions), each one figure, one
    plain line and a live illustration that opens into the full detail; the stage: every scored asset as a dot on
    evidence score against chance, tabs by stage, a rail (zoom, names, compare, expand), a stepper, a caption and the
    detail panel that swaps in reading order; then the researched assets: every asset grouped by stage, research done
    first, new finds and the unscored watching group collapsed, Watch and Reject on the row or on a selection. A click opens the row's research
    summary in place; Enter or the name opens the asset.
  */
  import { goto } from '$app/navigation';
  import { onMount } from 'svelte';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';
  import { Screen, Table, Empty, Inspector, Lede, BlockHead, Skeleton, Button, PopCard } from '#lib/components';
  import { rise } from '#lib/motion/rise';
  import { researched } from '#lib/table/declarations/researched';
  import { chanceWords, chanceCell } from '#lib/table/types';
  import { STAGE_WORD as stageWord, stagePlural, STAGE_HELP } from '#lib/copy/stages';
  import { useSubjectPages, SUBJECT_PAGE, useReports, useCounts, subjectRows, isTodayUtc, assetLine, firstSentence, type SubjectRow } from '#lib/screens/research/query';
  import { researchLede } from '#lib/screens/research/copy';
  import { assetVerbs } from '#lib/screens/research/verbs.svelte';
  import Ticker from '#lib/components/Ticker.svelte';
  import { ratingTicks } from '#lib/screens/research/ticks';
  import Stage from '#lib/screens/research/Stage.svelte';
  import Field, { type Point } from '#lib/screens/research/Field.svelte';
  import ScoreDial from '#lib/screens/research/ScoreDial.svelte';
  import Pipeline from '#lib/screens/research/Pipeline.svelte';
  import RatingTrail from '#lib/screens/research/RatingTrail.svelte';
  import ScoreSpread from '#lib/screens/research/ScoreSpread.svelte';
  import HoldStack from '#lib/screens/research/HoldStack.svelte';

  const fig = (n: number) => (Number.isInteger(n) ? String(n) : n.toFixed(1));
  const subjects = useSubjectPages();
  const reports = useReports();
  const counts = useCounts();
  const verbs = assetVerbs();
  const rows = $derived(subjectRows(subjects.data, reports.data));
  const lede = $derived(subjects.data ? researchLede(rows, counts.data) : null);
  // A stage group whose rows all lack an evidence score (watched before any research ran) starts collapsed, like new
  // finds: its header says why and a click opens it, so a wall of blank rows never buries the scored ones.
  const decl = $derived.by(() => {
    const g = researched.group!;
    const blank = ['watchlist', 'scouted'].filter((k) => { const rs = rows.filter((r) => r.stage === k); return rs.length > 6 && rs.every((r) => r.score === null); });
    return blank.length ? { ...researched, group: { ...g, collapsed: [...g.collapsed, ...blank] } } : researched;
  });
  let cursor = $state<string | null>(null);
  let selected = $state<string[]>([]);
  let query = $state('');

  // The ticker: today's ratings, or the latest ones when nothing was rated today (the head says which).
  const rated = $derived(rows.filter((r) => r.rated_at).sort((a, b) => (b.rated_at ?? '').localeCompare(a.rated_at ?? '')));
  const today = $derived(rated.filter((r) => isTodayUtc(r.rated_at ?? '')));
  const tickerItems = $derived((today.length ? today : rated.slice(0, 10)).map((r) => ({ id: r.id, name: r.name, score: r.score, chance: r.chance, at: r.rated_at ?? r.updated_at })));

  // The stage: scored assets on evidence score (y) against chance (x).
  const scored = $derived(rows.filter((r) => r.score !== null));
  const STAGE_ORDER = ['researched', 'scouted', 'watchlist', 'promoted', 'position', 'exited'];
  const tabs = $derived([{ key: 'all', label: 'All scored', n: scored.length }, ...STAGE_ORDER.map((k) => ({ key: k, label: stageWord[k] ?? k, n: scored.filter((r) => r.stage === k).length })).filter((t) => t.n)]);
  let tab = $state('all');
  const inTab = $derived((tab === 'all' ? scored : scored.filter((r) => r.stage === tab)).sort((a, b) => (b.score ?? 0) - (a.score ?? 0)));
  const top = $derived(Math.max(10, Math.ceil(((scored[0] ? Math.max(...scored.map((r) => r.score ?? 0)) : 10) + 1) / 10) * 10));
  let zoom = $state(1);
  const yMax = $derived(Math.min(100, Math.max(5, top / zoom)));
  let picked = $state<string | null>(null);
  let compared = $state<string | null>(null);
  let comparing = $state(false);
  let names = $state(false);
  let sheet = $state(false);
  $effect(() => { if (!picked && inTab[0]) picked = inTab[0].id; });
  const pick = (id: string) => { if (comparing && picked && id !== picked) { compared = id === compared ? null : id; return; } picked = id; cursor = id; };
  const pickedRow = $derived(rows.find((r) => r.id === picked) ?? null);
  const comparedRow = $derived(comparing ? (rows.find((r) => r.id === compared) ?? null) : null);
  const points = $derived<Point[]>(inTab.map((r) => ({
    id: r.id, nx: r.chance ?? 0, ny: (r.score ?? 0) / yMax, r: 5 + Math.min(4, (r.reports ?? 0) * 1.5), label: r.name,
    tone: r.chance === null ? 'hollow' : r.stage === 'researched' ? 'ink' : r.stage === 'scouted' ? 'ring' : 'muted',
    tip: `${r.name}: evidence strength ${fig(r.score ?? 0)}, ${r.chance === null ? 'no call yet' : `confidence ${chanceWords(r.chance)}`}`,
  })));
  const yTicks = $derived(Array.from({ length: 6 }, (_, i) => ({ at: i / 5, label: fig(Math.round((yMax * i) / 5 * 10) / 10) })));
  const xTicks = Array.from({ length: 11 }, (_, i) => ({ at: i / 10, label: `${i * 10}` }));
  function stepBy(d: number) {
    if (!inTab.length) return;
    const i = inTab.findIndex((r) => r.id === picked);
    pick(inTab[(i + d + inTab.length) % inTab.length].id);
  }
  onMount(() => shortcuts.register({ key: 'c', scope: 'global', run: () => { comparing = !comparing; if (!comparing) compared = null; } }));
  const caption = $derived.by(() => {
    const lead = inTab[0];
    if (!lead) return 'Nothing in this set has an evidence strength yet.';
    const unscored = rows.length - scored.length;
    const sure = inTab.filter((r) => (r.chance ?? 0) >= 0.5).length;
    return `${lead.name} leads at ${fig(lead.score ?? 0)} with ${lead.chance === null ? 'no call yet' : `confidence ${chanceWords(lead.chance)}`}. ${sure ? `${sure} of ${inTab.length} are at 50% confidence or better.` : `None here reaches 50% confidence.`} ${unscored} assets have no score yet; they are in the table below.`;
  });
  const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
  const dayOf = (iso: string) => { const d = new Date(iso); return `${DAYS[d.getUTCDay()]} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`; };
  // The desk: each card says one thing; its panel has the rest.
  const ranked = $derived([...scored].sort((a, b) => (b.score ?? 0) - (a.score ?? 0)));
  const leader = $derived(ranked[0] ?? null);
  const scores = $derived(ranked.map((r) => r.score ?? 0));
  const med = $derived.by(() => {
    const v = [...scores].sort((a, b) => a - b);
    if (v.length < 2) return null;
    const m = v.length % 2 ? v[(v.length - 1) / 2] : (v[v.length / 2 - 1] + v[v.length / 2]) / 2;
    return Math.round(m * 10) / 10;
  });
  const reportsN = $derived(rows.reduce((a, r) => a + (r.reports ?? 0), 0));
  const holding = $derived(rows.filter((r) => r.stage === 'position'));
  const by = (s: string) => counts.data?.subjects_by_status?.[s] ?? rows.filter((r) => r.stage === s).length;
  const pipeline = $derived(['candidate', 'scouted', 'researched', 'watchlist', 'position'].map((k) => ({ key: k, label: stagePlural(k), n: by(k) })));
  const trail = $derived((today.length ? today : rated.slice(0, 14)).map((r) => ({ id: r.id, score: r.score, chance: r.chance, today: isTodayUtc(r.rated_at ?? '') })));
  const leadLine = $derived(leader ? `${leader.name} leads with ${leader.chance === null ? 'no call yet on whether it is right' : `confidence ${chanceWords(leader.chance)}`}.` : 'Nothing has an evidence strength yet.');
  const stagesLine = $derived(`${by('candidate')} ideas wait for an initial screen, ${by('scouted')} were screened and ${by('watchlist')} are on the watchlist.`);
  const ratingsLine = $derived(today.length ? `${today.length} ${today.length === 1 ? 'rating' : 'ratings'} today; the newest is ${today[0].name}.` : rated[0]?.rated_at ? `Nothing rated today; the latest was ${rated[0].name} on ${dayOf(rated[0].rated_at)}.` : 'No ratings yet.');
  const spreadLine = $derived(med === null ? 'Too few scores to say what is typical yet.' : `Half of the ${scores.length} scored assets sit at ${fig(med)} or below, out of 100.`);
  const holdLine = $derived(holding.length ? `${holding.map((r) => r.name).slice(0, 4).join(', ')}${holding.length > 4 ? ' and more' : ''}. Practice only.` : 'No practice trades open.');
</script>

{#snippet facts(r: SubjectRow, c: SubjectRow | null)}
  <p class="t-label pk-kick">{stageWord[r.stage] ?? r.stage}{#if c} · compared with {c.name}{/if}</p>
  <h3 class="pk-name">{r.name}{#if c}<span class="vs t-secondary"> and </span>{c.name}{/if}</h3>
  <div class="pk-rows">
    {#each c ? [r, c] : [r] as x (x.id)}
      <div class="pk-score">
        {#if c}<span class="t-caption pk-who">{x.name}</span>{/if}
        <span class="rule" aria-hidden="true"><i style:width={`${Math.min(100, x.score ?? 0)}%`}></i></span>
        <span class="t-data pk-fig">{x.score === null ? 'not known' : fig(x.score)}<small>/100</small></span>
        <span class="t-secondary pk-ch">{x.chance === null ? 'no call yet' : `confidence ${chanceWords(x.chance)}`}</span>
      </div>
    {/each}
  </div>
  <p class="pk-sum">{firstSentence(r.summary) ?? `No research report yet. ${assetLine(r)}.`}</p>
  <p class="t-secondary pk-meta">{r.reports ?? 0} {r.reports === 1 ? 'report' : 'reports'}{#if r.rated_at} · rated {dayOf(r.rated_at)}{/if} · {assetLine(r)}</p>
  <div class="pk-verbs">
    {#if ['candidate', 'scouted', 'researched'].includes(r.stage)}<Button size="sm" variant="primary" pending={verbs.pending[r.id] === 'watch'} pendingLabel="Watching..." onclick={() => verbs.run('watch', [r])}>Watch</Button>{/if}
    {#if ['candidate', 'scouted', 'researched', 'watchlist', 'promoted'].includes(r.stage)}<Button size="sm" variant="destructive" pending={verbs.pending[r.id] === 'reject'} pendingLabel="Rejecting..." onclick={() => verbs.run('reject', [r])}>Reject</Button>{/if}
    <Button size="sm" variant="link" href={`/research/coin/${r.id}`}>Open asset</Button>
  </div>
{/snippet}

<Screen id="researched" title="Researched" mastMeta={subjects.data ? `${rows.length} assets` : undefined}>
  {#snippet decision()}
    <div class="top">
      <Ticker {...ratingTicks(tickerItems, today.length > 0)} look="ink" move />
      {#if lede}<Lede kicker={lede.kicker} figure={lede.figure} head={lede.head} detail={lede.detail} />{:else}<Skeleton lines={2} />{/if}
      <section aria-labelledby="rdesk-h">
        <BlockHead id="rdesk-h" label="The desk" meta="Open any card for the full picture" />
        {#if subjects.data}
          <div class="desk">
            <PopCard id="r-lead" i={0} kicker="Strongest case" title="The strongest cases so far" line={leadLine}>
              {#snippet figure()}{#if leader}{fig(leader.score ?? 0)}<small class="unit">/100</small>{:else}None yet{/if}{/snippet}
              {#snippet viz()}<ScoreDial score={leader?.score ?? null} chance={leader?.chance ?? null} name={leader?.name ?? 'nothing scored yet'} />{/snippet}
              {#snippet detail()}
                <p class="t-secondary dnote">Evidence strength runs from 0 to 100: how much checkable evidence backs the case. Confidence is the final review's call on whether the case is right.</p>
                <ol class="board">
                  {#each ranked.slice(0, 10) as r, n (r.id)}
                    <li>
                      <span class="t-data rank">{n + 1}</span>
                      <a class="bname" href={`/research/coin/${r.id}`}>{r.name}<span class="t-caption bsub">{stageWord[r.stage] ?? r.stage}</span></a>
                      <span class="rule" aria-hidden="true"><i style:width={`${Math.min(100, r.score ?? 0)}%`}></i></span>
                      <span class="t-data bfig">{fig(r.score ?? 0)}</span>
                      <span class="t-secondary bch">{r.chance === null ? 'no call' : chanceCell(r.chance)}</span>
                    </li>
                  {/each}
                </ol>
              {/snippet}
            </PopCard>
            <PopCard id="r-stages" i={1} span={2} kicker="Where every asset stands" title="Where every asset stands" line={stagesLine}>
              {#snippet figure()}{by('researched')}<small class="unit"> researched</small>{/snippet}
              {#snippet viz()}<Pipeline stages={pipeline} flowing={by('candidate') > 0} />{/snippet}
              {#snippet detail()}
                <p class="t-secondary dnote">Every asset moves left to right: found, screened, researched, then watched or bought on paper. The table below lists them all.</p>
                <dl class="steps">
                  {#each pipeline as s (s.key)}
                    <div><dt><span class="t-data sn">{s.n}</span> {s.label}</dt><dd class="t-secondary">{STAGE_HELP[s.key]}</dd></div>
                  {/each}
                </dl>
                <p class="t-secondary dnote"><a class="u" href="/research/ideas">Open ideas</a> · <a class="u" href="/research/admin/assets">Open all assets</a></p>
              {/snippet}
            </PopCard>
            <PopCard id="r-ratings" i={2} kicker="Latest ratings" title="The latest ratings" line={ratingsLine}>
              {#snippet figure()}{reportsN}<small class="unit"> reports</small>{/snippet}
              {#snippet viz()}<RatingTrail items={trail} />{/snippet}
              {#snippet detail()}
                {#if rated.length}
                  <ol class="board">
                    {#each rated.slice(0, 14) as r (r.id)}
                      <li>
                        <span class="t-data rank">{dayOf(r.rated_at ?? r.updated_at)}</span>
                        <a class="bname" href={`/research/coin/${r.id}`}>{r.name}<span class="t-caption bsub">{firstSentence(r.summary) ?? 'No summary.'}</span></a>
                        <span class="rule" aria-hidden="true"><i style:width={`${Math.min(100, r.score ?? 0)}%`}></i></span>
                        <span class="t-data bfig">{r.score === null ? 'not known' : fig(r.score)}</span>
                        <span class="t-secondary bch">{r.chance === null ? 'no call' : chanceCell(r.chance)}</span>
                      </li>
                    {/each}
                  </ol>
                {:else}<p class="t-secondary dnote">No ratings yet. A rating lands when an initial screen or a deep dive finishes.</p>{/if}
              {/snippet}
            </PopCard>
            <PopCard id="r-spread" i={3} kicker="Typical score" title="How evidence strength is spread" line={spreadLine}>
              {#snippet figure()}{med === null ? 'not known' : fig(med)}<small class="unit"> median</small>{/snippet}
              {#snippet viz()}<ScoreSpread {scores} median={med} />{/snippet}
              {#snippet detail()}
                <ScoreSpread {scores} median={med} />
                <p class="t-secondary dnote">Each dot is one scored asset, placed by its evidence strength. {scores.length} of {rows.length} assets have a score; the rest have not been researched yet. A score above 50 means most of the case is backed by checkable evidence.</p>
              {/snippet}
            </PopCard>
            <PopCard id="r-hold" i={4} kicker="Holding (paper)" title="Practice positions" line={holdLine}>
              {#snippet figure()}{holding.length}<small class="unit"> held</small>{/snippet}
              {#snippet viz()}<HoldStack names={holding.map((r) => r.name)} />{/snippet}
              {#snippet detail()}
                {#if holding.length}
                  <ul class="held">
                    {#each holding as r (r.id)}<li><a class="bname" href={`/research/coin/${r.id}`}>{r.name}<span class="t-caption bsub">{assetLine(r)}</span></a></li>{/each}
                  </ul>
                {/if}
                <p class="t-secondary dnote">Paper trading: practice positions with no real money. <a class="u" href="/research/admin/portfolio">Open the Portfolio</a> for every position.</p>
              {/snippet}
            </PopCard>
          </div>
        {:else}<Skeleton lines={4} />{/if}
      </section>
      <section aria-labelledby="field-h" class="block" {@attach rise(0)}>
        <BlockHead id="field-h" label="Evidence against chance" meta="each dot a scored asset; bigger dots have more reports" />
        <div class="stage">
          <Stage id="research" label="Evidence against chance" {tabs} bind:tab bind:sheet panelKey={`${picked}:${comparing ? compared : ''}`} {caption}
            hint="Hover a dot. [ and ] step, C compares, F expands."
            step={{ label: pickedRow?.name ?? 'Nothing picked', prev: () => stepBy(-1), next: () => stepBy(1) }}
            tools={[
              { key: 'in', label: 'Zoom in', glyph: 'zoom-in', onclick: () => (zoom = Math.min(8, zoom * 2)) },
              { key: 'out', label: 'Zoom out', glyph: 'zoom-out', onclick: () => (zoom = Math.max(top / 100, zoom / 2)) },
              { key: 'names', label: names ? 'Hide names' : 'Show names', glyph: 'tag', pressed: names, onclick: () => (names = !names) },
              { key: 'compare', label: comparing ? 'Stop comparing (C)' : 'Compare two assets (C)', glyph: 'columns-2', pressed: comparing, onclick: () => { comparing = !comparing; if (!comparing) compared = null; } },
            ]}>
            {#snippet stage({ dir, focus })}
              <Field {points} {xTicks} {yTicks} xName="Confidence, %" yName="Evidence strength" {picked} compared={comparing ? compared : null} {names} {dir} setKey={tab}
                height={focus ? 560 : 360} zone={{ from: 0.5, label: '50% or better' }} label={`Evidence strength against confidence for ${inTab.length} assets`} onpick={pick} onopen={(id) => goto(`/research/coin/${id}`)} />
            {/snippet}
            {#snippet panel()}
              {#if pickedRow}
                {@render facts(pickedRow, comparedRow)}
              {/if}
            {/snippet}
          </Stage>
        </div>
      </section>
    </div>
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}
    <section aria-labelledby="watch-h" class="block" {@attach rise(0)}>
      <BlockHead id="watch-h" label="Researched assets" meta="Strongest evidence first, unknowns last" />
      <div class="tbl">
        <Table {decl} {rows} bind:cursor bind:selected bind:query label="Researched assets"
          state={{ loading: subjects.isPending, error: subjects.isError ? (subjects.error as Error).message : null }}
          pending={verbs.pending} moving={verbs.moving}
          onopen={(r) => goto(`/research/coin/${r.id}`)} onaction={(a, rs) => verbs.run(a, rs)}>
          {#snippet expanded(r: SubjectRow)}
            <div class="peek">
              <div class="pk-main">
                <p class="t-label pk-k">Latest research</p>
                <p class="pk-sum">{r.summary ?? `No research report yet. ${assetLine(r)}.`}</p>
              </div>
              <dl class="pk-facts">
                <div><dt class="t-caption">Evidence strength</dt><dd class="t-data">{r.score === null ? 'not known' : `${fig(r.score)}/100`}</dd></div>
                <div><dt class="t-caption">Confidence</dt><dd class="t-secondary">{r.chance === null ? 'no call yet' : chanceWords(r.chance)}</dd></div>
                <div><dt class="t-caption">Reports</dt><dd class="t-data">{r.reports ?? 0}</dd></div>
              </dl>
              <div class="pk-go">
                <Button size="sm" variant="primary" onclick={() => goto(`/research/coin/${r.id}`)}>Open asset</Button>
                {#if r.url}<Button size="sm" variant="link" href={r.url}>Source page</Button>{/if}
              </div>
            </div>
          {/snippet}
          {#snippet empty()}<Empty status={subjects.status} count={rows.length} type="first-use" screen="research.researched" heading="No assets yet." line="Assets appear once an idea passes the safety checks and gets an initial screen." replacesHeading />{/snippet}
        </Table>
        {#if subjects.hasMore}<p class="t-secondary loadmore" data-load-more>Showing {subjects.data?.length ?? 0} of {counts.data?.subjects ?? 'more'} assets. <button type="button" class="link" disabled={subjects.loadingMore} onclick={() => subjects.more()}>{subjects.loadingMore ? 'Loading...' : `Load ${SUBJECT_PAGE} more`}</button></p>{/if}
      </div>
    </section>
  {/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Asset" />{/snippet}
</Screen>

<style>
  .loadmore { margin: var(--size-3) 0 0; color: var(--fg-muted); }
  .top { display: grid; gap: var(--size-6); }
  /* The desk: Home's bento of pop-out cards. Three columns on a desk, two on a tablet, one in the hand. */
  .desk { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-5); margin-top: var(--size-4); }
  @media (width < 1024px) { .desk { grid-template-columns: repeat(2, minmax(0, 1fr)); } .desk :global(.cell) { grid-column: auto; } .desk :global(.cell[data-span="2"]) { grid-column: 1 / -1; } }
  @media (width < 640px) { .desk { grid-template-columns: minmax(0, 1fr); } }
  .unit { margin-left: 0.15em; font-size: var(--text-h2); letter-spacing: 0; color: var(--fg-muted); font-weight: 400; }
  .dnote { margin: var(--size-3) 0 0; color: var(--fg-muted); max-width: 64ch; }
  .dnote:first-child { margin-top: 0; }
  .u { color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; }
  .board, .held { display: grid; margin: var(--size-4) 0 0; padding: 0; list-style: none; }
  .board li { display: grid; grid-template-columns: 72px minmax(0, 1fr) 96px 48px 72px; align-items: center; gap: var(--size-3); padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .held li { padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .rank { color: var(--fg-muted); font-size: var(--text-label); }
  .bname { display: grid; min-width: 0; color: var(--fg); font-weight: 500; text-decoration: none; }
  @media (hover: hover) { .bname:hover { text-decoration: underline 1px; text-underline-offset: 3px; } }
  .bsub { color: var(--fg-muted); font-weight: 400; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .board .rule { position: relative; height: 2px; background: var(--border-subtle); }
  .board .rule i { position: absolute; inset: 0 auto 0 0; background: var(--fg); }
  .bfig { text-align: right; font-weight: 500; }
  .bch { color: var(--fg-muted); text-align: right; }
  @media (width < 640px) { .board li { grid-template-columns: 56px minmax(0, 1fr) 40px; } .board .rule, .board .bch { display: none; } }
  .steps { display: grid; gap: var(--size-3); margin: var(--size-4) 0 0; }
  .steps div { display: grid; grid-template-columns: minmax(0, 200px) minmax(0, 1fr); gap: var(--size-4); padding-bottom: var(--size-3); border-bottom: 1px solid var(--border-subtle); }
  @media (width < 640px) { .steps div { grid-template-columns: minmax(0, 1fr); gap: var(--size-1); } }
  .steps dt { font-weight: 500; }
  .steps dd { margin: 0; color: var(--fg-muted); }
  .sn { display: inline-block; min-width: 3ch; }
  /* Blocks below the desk rise into place as they scroll in (lib/motion/rise.ts); nothing is left transformed. */
  @media (prefers-reduced-motion: no-preference) {
    .block:global([data-rise="wait"]) { opacity: 0; }
    .block:global([data-rise="in"]) { animation: rs-rise 600ms var(--ease-studio) backwards; }
  }
  @keyframes -global-rs-rise { from { opacity: 0; transform: perspective(1200px) translateY(32px) rotateX(6deg); } }
  .stage { margin-top: var(--size-4); }
  .pk-kick { margin: 0; color: var(--fg-muted); }
  .pk-name { margin: var(--size-1) 0 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); font-weight: 500; letter-spacing: var(--tracking-h2); }
  .vs { font-weight: 400; }
  .pk-rows { display: grid; gap: var(--size-3); margin-top: var(--size-4); }
  .pk-score { display: grid; grid-template-columns: auto 1fr; align-items: center; column-gap: var(--size-3); row-gap: 2px; }
  .pk-who { grid-column: 1 / -1; color: var(--fg-muted); }
  .pk-score .rule { position: relative; width: 96px; height: 2px; background: var(--border-subtle); }
  .pk-score .rule i { position: absolute; inset: 0 auto 0 0; background: var(--fg); }
  .pk-fig { font-size: var(--text-h2); line-height: var(--text-h2-lh); font-weight: 500; }
  .pk-fig small { font-size: var(--text-micro); color: var(--fg-muted); }
  .pk-ch { grid-column: 1 / -1; color: var(--fg-muted); }
  .pk-sum { margin: var(--size-4) 0 0; text-wrap: pretty; }
  .pk-meta { margin: var(--size-2) 0 0; color: var(--fg-muted); }
  .pk-verbs { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); margin-top: var(--size-4); }
  .tbl { margin-top: var(--size-3); }
  .peek { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; gap: var(--size-8); align-items: start; padding: var(--size-2) 0 var(--size-1) var(--size-3); }
  .pk-k { margin: 0 0 var(--size-1); color: var(--fg-muted); }
  .pk-sum { margin: 0; max-width: 72ch; text-wrap: pretty; }
  .pk-facts { display: grid; grid-template-columns: repeat(3, auto); gap: var(--size-6); margin: 0; }
  .pk-facts div { display: grid; gap: 2px; }
  .pk-facts dt { color: var(--fg-muted); }
  .pk-facts dd { margin: 0; }
  .pk-go { display: flex; gap: var(--size-2); align-items: center; }
</style>
