<!--
  ResearchBlock: what the research concluded, or what it would take to get it (the asset page's fifth question).
  Researched: four figures across (the verdict on value, the call against its benchmark with the time frame, the
  evidence score of 100 with its history, the chance it is right), the thesis in two sentences, the bear, base and
  bull scenarios with their chance and implied move against the benchmark over the time frame (a stock's against SPY
  since synthesis_equity v2; a case with no move says "not estimated" and shows the value it assumes when the report
  gives one, never "n/a"), the key risks, what would prove it wrong, and the counts of claims
  and sources with links to the full report below and to the deep dive.
  Not researched: one call to action in the sign-off list's words. Waiting for sign-off: "Sign off for a deep dive"
  with what one usually costs ("usually about $0.13, at most $0.84") and Not worth it; turned down: who and when, with
  Send back and Research this; a deep dive on its way: where it is, with a link; otherwise Research this with the
  cost. Every verb asks first (the page owns the confirm dialogs); this block only calls back.
  Props: report, out (the researcher's output), value (value axis), history (score history), claims, sources,
  bundleId, finding, name, pending (the verb in flight), kind (a stock measures its call against SPY), onverb.
  Hooks: [data-component="ResearchBlock"], [data-research-state], [data-research-figure={key}], [data-scenario={name}],
  [data-research-verb={verb}].
-->
<script lang="ts" module>
  export type ResearchVerb = 'signoff' | 'reject' | 'reopen' | 'research';
</script>

<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import { Sparkline } from '#lib/components';
  import type { FullReport, RunOutput, SubjectFinding } from './api';
  import { callShort, chanceText, scoreText, firstSentence, when, plural, cap, defaultBenchmark } from './copy';
  import { wrongIf } from './subject';
  import { pct } from '#lib/screens/watchlist/words';

  type Scenario = { name: string; probability: number | null; implied_change_pct: number | null; implied_value: string; assumption: string };
  let { report, out, value, history = [], claims = 0, sources = 0, bundleId = null, finding, name, pending = null, kind = null, onverb }: {
    report: FullReport | null; out: RunOutput | null; value: { score: number; word: string; band: string } | null; history?: (number | null)[];
    claims?: number; sources?: number; bundleId?: string | null; finding: SubjectFinding | null; name: string; pending?: ResearchVerb | null;
    /** The asset's kind: a stock's call is measured against SPY when the report names no benchmark. */
    kind?: string | null;
    onverb: (v: ResearchVerb) => void;
  } = $props();

  const twoSentences = (t: string | null | undefined) => {
    if (!t) return '';
    const m = t.trim().match(/^(.+?[.!?])(\s+.+?[.!?])?(\s|$)/);
    return m ? (m[1] + (m[2] ?? '')).trim() : t.trim();
  };
  const scenarios = $derived.by((): Scenario[] => {
    const raw = (out as { scenarios?: unknown } | null)?.scenarios;
    if (!Array.isArray(raw)) return [];
    const order = ['bear', 'base', 'bull'];
    return raw.filter((x): x is Record<string, unknown> => !!x && typeof x === 'object')
      .map((x) => ({ name: String(x.name ?? ''), probability: typeof x.probability === 'number' ? x.probability : null,
        implied_change_pct: typeof x.implied_change_pct === 'number' ? x.implied_change_pct : null,
        implied_value: typeof x.implied_value === 'string' ? x.implied_value.trim() : '', assumption: String(x.assumption ?? '') }))
      .filter((x) => x.name).sort((a, b) => order.indexOf(a.name) - order.indexOf(b.name));
  });
  const invalidation = $derived.by(() => {
    const i = (out as { invalidation?: unknown } | null)?.invalidation;
    return typeof i === 'string' && i.trim() ? i.trim() : wrongIf(report, []);
  });
  const benchmark = $derived(((out as { benchmark?: unknown } | null)?.benchmark as string | undefined) || defaultBenchmark(kind));
  const call = $derived(callShort(out?.direction, benchmark));
  const risks = $derived((report?.risks ?? []).slice(0, 3));
  const anyMove = $derived(scenarios.some((x) => x.implied_change_pct !== null));
  const moveNote = $derived(anyMove
    ? `Move: the rough change against ${benchmark}${out?.horizon_days ? ` over ${out.horizon_days} days` : ''} if the case plays out.`
    : `This report put no number on its cases' moves against ${benchmark}.`);
  const sigState = $derived(finding?.signoff.state ?? 'none');
  const state = $derived(report ? 'researched' : finding?.research.running ? 'running' : sigState === 'waiting' ? 'waiting' : sigState === 'rejected' ? 'rejected' : 'none');
  const cost = $derived(finding?.estimate.text && finding.estimate.text !== 'not sized yet' ? finding.estimate.text : '');
  const verdict = $derived(value ? cap(value.word) : out?.direction ? callShort(out.direction, benchmark) : 'No verdict');
</script>

<div class="research" data-component="ResearchBlock" data-research-state={state}>
  {#if report}
    <dl class="figures">
      <div data-research-figure="verdict"><dt class="t-label">Verdict</dt><dd class="t-heading">{verdict}</dd><dd class="t-caption sub">{value ? `value ${Math.round(value.score)} of 100` : 'the value axis was not scored'}</dd></div>
      <div data-research-figure="call"><dt class="t-label">Relative rating</dt><dd class="t-heading">{call}</dd><dd class="t-caption sub">{out?.horizon_days ? `within ${out.horizon_days} days` : 'no time frame given'}</dd></div>
      <div data-research-figure="score"><dt class="t-label">Evidence strength</dt>
        <dd class="t-heading score"><span class="t-data num">{scoreText(report.score_total)}</span><span class="t-caption of">/100</span><Sparkline points={history} key={`asset-${report.subject_id}`} first="first report" /></dd>
        <dd class="t-caption sub">{report.score_version ?? 'unversioned'}</dd></div>
      <div data-research-figure="chance"><dt class="t-label">Confidence</dt><dd class="t-heading">{chanceText(report.confidence)}</dd><dd class="t-caption sub">the researcher's own estimate</dd></div>
    </dl>
    {#if report.thesis}<p class="t-body thesis">{twoSentences(report.thesis)}</p>{/if}
    {#if scenarios.length}
      <div class="scen" role="table" aria-label="Scenarios">
        <div role="row" class="srow head"><span role="columnheader" class="t-label">Case</span><span role="columnheader" class="t-label r">Chance</span><span role="columnheader" class="t-label r">Move vs {benchmark}</span><span role="columnheader" class="t-label">What it assumes</span></div>
        {#each scenarios as sc (sc.name)}
          <div role="row" class="srow" data-scenario={sc.name}>
            <span role="cell" class="t-secondary nm">{cap(sc.name)}</span>
            <span role="cell" class="t-data r">{sc.probability === null ? 'n/a' : `${Math.round(sc.probability * 100)}%`}</span>
            <span role="cell" class="r mv {sc.implied_change_pct === null ? 't-caption' : 't-data'}" data-move data-dir={sc.implied_change_pct === null ? 'none' : sc.implied_change_pct > 0 ? 'up' : 'down'}>{sc.implied_change_pct === null ? 'not estimated' : pct(sc.implied_change_pct)}</span>
            <span role="cell" class="t-secondary as">{sc.assumption}{#if sc.implied_value}<span class="iv" data-implied-value>Value it assumes: {sc.implied_value}</span>{/if}</span>
          </div>
        {/each}
      </div>
      <p class="t-caption sub mvnote" data-move-note>{moveNote}</p>
    {/if}
    <div class="two">
      {#if risks.length}
        <div><p class="t-label k">Key risks</p><ul class="notes">{#each risks as r, i (i)}<li class="t-secondary"><Glyph name="triangle-alert" />{firstSentence(r) || r}</li>{/each}</ul></div>
      {/if}
      {#if invalidation}
        <div><p class="t-label k">Invalidation</p><p class="t-secondary">{invalidation}</p></div>
      {/if}
    </div>
    <p class="t-secondary foot">
      <span>{plural(claims, 'claim')} from {plural(sources, 'source')} · researched {when(report.created_at, false)}</span>
      <a class="link" href="#report">Read the full report</a>
      {#if bundleId}<a class="link" href={`/research/deep-dive/${encodeURIComponent(bundleId)}`}>Open the deep dive</a>{/if}
    </p>
  {:else}
    <div class="cta">
      {#if state === 'running'}
        <p class="t-body"><strong>A deep dive is on its way.</strong> It is {finding?.research.job_status === 'running' || finding?.research.bundle_status === 'running' ? 'running now' : 'queued'}; the report lands here when it finishes.</p>
        <p class="t-secondary">{#if finding?.research.bundle_id}<a class="link" href={`/research/deep-dive/${encodeURIComponent(finding.research.bundle_id)}`}>Follow the deep dive</a>{:else}<a class="link" href="/research/admin/queue">See the queue</a>{/if}</p>
      {:else if state === 'waiting'}
        <p class="t-body"><strong>Not researched yet.</strong> Its initial screen rated it {finding?.scout?.rating ?? 'high'}, so it waits for your approval before a deep dive spends anything.</p>
        <div class="verbs">
          <Button variant="primary" glyph="flask-conical" allowWhilePaused pending={pending === 'signoff'} pendingLabel="Queuing..." data-research-verb="signoff" onclick={() => onverb('signoff')}>Approve research</Button>
          {#if cost}<span class="t-secondary cost" data-research-cost>{cost}</span>{/if}
          <Button variant="neutral" glyph="ban" pending={pending === 'reject'} pendingLabel="Turning down..." data-research-verb="reject" onclick={() => onverb('reject')}>Pass</Button>
        </div>
      {:else if state === 'rejected'}
        <p class="t-body"><strong>Not researched: you turned it down</strong>{finding?.signoff.decided_at ? ` on ${when(finding.signoff.decided_at, false)}` : ''}. Nothing was spent.</p>
        <div class="verbs">
          <Button variant="neutral" glyph="rotate-cw" pending={pending === 'reopen'} pendingLabel="Sending back..." data-research-verb="reopen" onclick={() => onverb('reopen')}>Send back to approvals</Button>
          <Button variant="ghost" glyph="flask-conical" pending={pending === 'signoff'} pendingLabel="Queuing..." data-research-verb="signoff" onclick={() => onverb('signoff')}>Research this</Button>
          {#if cost}<span class="t-secondary cost" data-research-cost>{cost}</span>{/if}
        </div>
      {:else}
        <p class="t-body"><strong>Not researched yet.</strong> A deep dive reads {name}'s sources, argues the case against itself and writes a report with its evidence strength, a verdict and its scenarios.</p>
        <div class="verbs">
          <Button variant="primary" glyph="flask-conical" pending={pending === 'research'} pendingLabel="Queuing..." data-research-verb="research" onclick={() => onverb('research')}>Research this</Button>
          {#if cost}<span class="t-secondary cost" data-research-cost>{cost}</span>{/if}
        </div>
      {/if}
    </div>
  {/if}
</div>

<style>
  .research { display: grid; gap: var(--size-5); }
  .figures { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--size-4); margin: 0; }
  @media (width >= 1280px) { .figures { grid-template-columns: repeat(4, minmax(0, 1fr)); } }
  .figures div { display: grid; gap: 2px; align-content: start; padding-top: var(--size-2); border-top: 1px solid var(--border-subtle); }
  .figures dt { color: var(--fg-muted); }
  .figures dd { margin: 0; }
  .score { display: flex; align-items: baseline; gap: var(--size-1); }
  .score .num { font-size: var(--text-h2); line-height: var(--text-h2-lh); }
  .score :global([data-component="Sparkline"]) { margin-left: var(--size-2); align-self: center; }
  .of, .sub { color: var(--fg-muted); }
  .thesis { margin: 0; max-width: 72ch; text-wrap: pretty; }
  .scen { display: grid; border-top: 1px solid var(--border-subtle); }
  .srow { display: grid; grid-template-columns: 64px 64px 104px minmax(0, 1fr); gap: var(--size-3); align-items: baseline; padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .srow.head span { color: var(--fg-muted); }
  .r { text-align: right; }
  .nm { font-weight: 500; }
  .mv[data-dir="up"] { color: var(--fg-success); }
  .mv[data-dir="down"] { color: var(--fg-danger); }
  .mv[data-dir="none"] { color: var(--fg-muted); }
  .iv { display: block; margin-top: 2px; color: var(--fg-muted); }
  .mvnote { margin: calc(-1 * var(--size-3)) 0 0; }
  .as { color: var(--fg); }
  .two { display: grid; gap: var(--size-4); }
  @media (width >= 1024px) { .two { grid-template-columns: 1fr 1fr; gap: var(--size-6); } }
  .two p { margin: 0; }
  .k { color: var(--fg-muted); margin: 0 0 var(--size-1); }
  .notes { display: grid; gap: var(--size-2); margin: 0; padding: 0; }
  .notes li { display: grid; grid-template-columns: 16px minmax(0, 1fr); gap: var(--size-2); }
  .notes :global(svg) { margin-top: 2px; color: var(--fg-warning); }
  .foot { display: flex; flex-wrap: wrap; gap: var(--size-2) var(--size-4); margin: 0; color: var(--fg-muted); }
  .foot span { margin-right: auto; }
  .foot a { color: var(--fg); }
  .cta { display: grid; gap: var(--size-3); padding: var(--size-4); border: 1px solid var(--border); border-radius: var(--radius-lg); background: var(--bg-subtle); }
  .cta p { margin: 0; max-width: 72ch; }
  .verbs { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); }
  .cost { color: var(--fg-muted); }
  @media (width < 640px) {
    .srow { grid-template-columns: 56px 48px minmax(0, 1fr); }
    .srow .as { grid-column: 1 / -1; }
    .srow.head span:last-child { display: none; }
  }
</style>
