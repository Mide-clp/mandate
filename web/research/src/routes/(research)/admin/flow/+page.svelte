<script lang="ts">
  /*
    Research (stage pages, 12 Oct 2026; the operator: "we need a way to show this, and each at different stage as it's
    quite noisy in the research page with claim, ai session etc"; wireframe docs/design/wireframes/stages.md). The flow
    overview: the lede says what needs you, the stage rail (hero) shows every stage in order with what waits there and
    whether it is paused, and each station opens its stage's page. Then what needs you in plain lines, the week stage by
    stage, and where the full records live. The old desk (the strongest case, the scatter, the researched table) is
    Records > Researched. Everything here is GET /api/stages, and What needs you adds each proposed thesis waiting for
    your accept and each failed thesis build (GET /api/thesis/states), each opening the asset's thesis.
  */
  import { Screen, Lede, BlockHead, Skeleton, Inspector, Empty } from '#lib/components';
  import StageRail from '#lib/components/StageRail.svelte';
  import Banner from '#lib/shell/Banner.svelte';
  import { rise } from '#lib/motion/rise';
  import { useStages } from '#lib/screens/stages/query';
  import { FLOW, stepOf, needsOperator, stateWord } from '#lib/screens/stages/flow';
  import { sectionPages } from '#lib/nav/screens';
  import { useNavCounts } from '#lib/nav/counts.svelte';
  import { useThesisStates } from '#lib/screens/thesis/query';
  import { thesisNeeds } from '#lib/screens/thesis/words';

  const q = useStages();
  const stages = $derived(q.data?.stages);
  const theses = useThesisStates();
  const needs = $derived(stages ? [...needsOperator(stages, q.data?.service_wait), ...thesisNeeds(theses.data)] : []);
  const by = (k: string) => stages?.find((s) => s.key === k);
  const yours = $derived((by('signoff')?.waiting ?? 0) + (by('verdict')?.waiting ?? 0));
  const head = $derived.by(() => {
    if (!stages) return '';
    const so = by('signoff')?.waiting ?? 0, v = by('verdict')?.waiting ?? 0;
    const parts = [so ? `${so} ${so === 1 ? 'idea waits' : 'ideas wait'} for research approval` : '', v ? `${v} researched ${v === 1 ? 'asset waits' : 'assets wait'} for your call` : ''].filter(Boolean);
    return parts.length ? `${parts.join(' and ')}.` : 'Nothing waits for you right now.';
  });
  const detail = $derived.by(() => {
    if (!stages) return '';
    const f = by('find'), sc = by('screen'), r = by('research');
    const bits = [`${f?.today.in ?? 0} found today`, `${sc?.today.passed ?? 0} passed the safety check`];
    if (r?.running) bits.push(`${r.running} ${r.running === 1 ? 'deep dive' : 'deep dives'} running`);
    const paused = stages.filter((s) => s.paused).map((s) => s.label);
    return `${bits.join(', ')}.${paused.length ? ` ${paused.join(' and ')} ${paused.length === 1 ? 'is' : 'are'} paused.` : ''}`;
  });
  const records = sectionPages('researched');
  const counts = useNavCounts(() => true);
</script>

<Screen id="research" title="Research" mastMeta={stages ? `${yours} for you` : undefined}>
  {#snippet strip()}{/snippet}
  {#snippet decision()}
    <div class="top">
      {#if stages}
        <Lede kicker="The pipeline, stage by stage" figure={yours} {head} {detail} />
      {:else if q.isError}
        <Banner kind="unavailable" heading="Mandate is not answering." text={`GET /api/stages: ${(q.error as Error).message}.`} action={{ label: 'Retry', onclick: () => q.refetch() }} />
      {:else}<Skeleton lines={2} />{/if}
      <section aria-labelledby="flow-h">
        <BlockHead id="flow-h" label="The flow" meta="an idea moves left to right; open a stage for its switch and its items" />
        <div class="rail"><StageRail stages={stages} variant="hero" /></div>
      </section>
    </div>
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}
    <div class="stack">
      <section aria-labelledby="needs-h" class="block" {@attach rise(0)}>
        <BlockHead id="needs-h" label="Action items" meta="most urgent first" />
        {#if stages && needs.length}
          <ul class="needs" data-needs>
            {#each needs as n (n.key)}
              <li class="need fx-row" data-need={n.key} data-tone={n.tone}><span class="mark" aria-hidden="true"></span><span class="txt">{n.text}</span><a class="u go" href={n.href}>Open</a></li>
            {/each}
          </ul>
        {:else if stages}
          <Empty status="success" count={0} type="cleared" screen="research.needs" heading="No action items." line="Nothing is paused, and no idea, finished research or proposed thesis waits for your call." replacesHeading />
        {:else}<Skeleton lines={3} />{/if}
      </section>

      <section aria-labelledby="week-h" class="block" {@attach rise(1)}>
        <BlockHead id="week-h" label="The last 7 days" meta="stage by stage" />
        {#if stages}
          <table class="week" data-week>
            <caption class="sr-only">Each stage over the last 7 days</caption>
            <thead><tr><th scope="col" class="t-label">Stage</th><th scope="col" class="t-label">In</th><th scope="col" class="t-label">Passed</th><th scope="col" class="t-label">Dropped</th><th scope="col" class="t-label">Waiting now</th><th scope="col" class="t-label st">State</th></tr></thead>
            <tbody>
              {#each FLOW as f (f.key)}
                {@const s = by(f.key)}
                {#if s}
                  <tr data-week-row={f.key} data-paused={s.paused ? '' : undefined}>
                    <th scope="row"><a href={stepOf(f.key).path}>{s.label}</a></th>
                    <td class="t-data">{s.week.in}<span class="t-caption w">{s.words.in}</span></td>
                    <td class="t-data">{s.week.passed ?? ''}{#if s.week.passed !== null}<span class="t-caption w">{s.words.passed}</span>{/if}</td>
                    <td class="t-data">{s.week.dropped ?? ''}{#if s.week.dropped !== null}<span class="t-caption w">{s.words.dropped}</span>{/if}</td>
                    <td class="t-data">{s.waiting ?? ''}</td>
                    <td class="t-secondary st">{stateWord(s).word}</td>
                  </tr>
                {/if}
              {/each}
            </tbody>
          </table>
        {:else}<Skeleton lines={6} />{/if}
      </section>

      <section aria-labelledby="rec-h" class="block" {@attach rise(2)}>
        <BlockHead id="rec-h" label="Library" meta="the full lists and the records behind each stage" />
        <ul class="recs">
          {#each records as r (r.id)}
            <li><a class="rec fx-card" href={r.path}><span class="rn">{r.navLabel ?? r.label}</span>{#if counts.current[r.id]}<span class="t-data rc">{counts.current[r.id]}</span>{/if}</a></li>
          {/each}
        </ul>
      </section>
    </div>
  {/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Stage" />{/snippet}
</Screen>

<style>
  .top { display: grid; gap: var(--size-8); }
  .rail { margin-top: var(--size-4); }
  .stack { display: grid; gap: var(--size-12); }
  .needs { margin: var(--size-2) 0 0; padding: 0; list-style: none; }
  .need { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: baseline; gap: var(--size-3); padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); }
  .mark { width: 8px; height: 8px; border-radius: var(--radius-pill); background: var(--fg); translate: 0 -1px; }
  [data-tone="warn"] .mark { background: var(--fg-warning); }
  .txt { text-wrap: pretty; }
  .u { color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; }
  .week { width: 100%; margin-top: var(--size-2); border-collapse: collapse; }
  .week th, .week td { padding: var(--size-2) var(--size-3) var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); text-align: right; font-weight: 400; white-space: nowrap; }
  .week thead th { color: var(--fg-muted); border-bottom: 1px solid var(--fg); }
  .week th:first-child, .week td.st, .week th.st { text-align: left; }
  .week tbody th a { color: var(--fg); font-weight: 500; text-decoration: none; }
  @media (hover: hover) { .week tbody th a:hover { text-decoration: underline 1px; text-underline-offset: 3px; } }
  .week td { font-weight: 500; }
  .week .w { margin-left: 0.35em; color: var(--fg-muted); font-weight: 400; }
  .week tbody th { font-size: var(--text-body); letter-spacing: 0; text-transform: none; }
  .week [data-paused] .st { color: var(--fg-warning-strong); }
  .recs { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-4); margin: var(--size-4) 0 0; padding: 0; list-style: none; }
  .rec { display: flex; align-items: baseline; justify-content: space-between; gap: var(--size-3); padding: var(--size-3) var(--size-4); border-radius: var(--radius-md); color: var(--fg); text-decoration: none; }
  .rn { font-weight: 500; }
  .rc { color: var(--fg-muted); }
  @media (width < 1024px) { .recs { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  @media (width < 640px) {
    .week .w, .week th.st, .week td.st { display: none; }
    .week th, .week td { padding-right: var(--size-2); }
  }
  @media (prefers-reduced-motion: no-preference) {
    .block:global([data-rise="wait"]) { opacity: 0; }
    .block:global([data-rise="in"]) { animation: stg-rise 600ms calc(var(--i) * 80ms) var(--ease-studio) backwards; }
  }
  @keyframes -global-stg-rise { from { opacity: 0; transform: perspective(1200px) translateY(32px) rotateX(6deg); } }
</style>
