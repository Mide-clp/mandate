<!--
  ThesisCard: an asset's monitored thesis, or the lack of one and why. The same card on the asset page and in the watchlist's coin panel.
  A standing thesis: its state as a chip (Thesis intact, tripping, broken), which version and for which scope, the
  claim, the research's stance in the engine's own words, the whole argument one click away, each condition that
  would prove it wrong with its live state (the theme Checklist: holding, tripping, breached, cannot check, not
  checked yet) and when it was last checked, and the nightly check's next time. A proposed version waits under it
  with Accept and Reject; with nothing standing it leads. Version history opens on request. With no thesis, the one
  plain reason (no thesis yet, building now, the last build failed, not on any list) and, where the core allows,
  Build with what it costs and which budget pays.
  Out of date: a standing version newer research disagrees with says so in one line under its chip ("Out of date:
  the 13 Oct research disagrees (overvalued vs hold); rebuild to refresh"), why on request, and Build again, which
  writes a proposed successor for that version's scope; the accepted version stands until the user accepts the
  new one. Another scope's version beside it says the same. A version a build wrote over an earlier one lists what
  changed since it ("What changed since v2"), open on a proposed version, on request on a standing one.
  Compact (the coin panel): the claim, the stance, the out of date line, one line per condition, the decision
  buttons, and a link to the asset page for the rest; a build is started there.
  A held asset's trade thesis comes first (one locked thesis per trade): "Trade thesis, locked
  [date]", its state, the claim it froze and each locked condition with its state; a broken one says close the
  position from the book (nothing closes on its own). The standing version follows as the Research view when it is
  another version; when it is the locked one, its claim and conditions are not repeated.
  Each condition shows what it compared: what it measures, the rule, the latest reading and when, the reading at lock, the gap and the streak
  (Figures). A faulty locked condition (migration 0046) says "Faulty condition, not counted" with why, and links to
  the book, where it can be dropped from the lock.
  Props: view (GET /api/subjects/{id}/thesis), pending, error, onretry, compact, href (the asset page's thesis),
  busy ('accept' | 'reject' | 'build' | 'rebuild' | null), onaccept(version), onreject(version), onbuild(),
  onrebuild(version), headingLevel (3 or 4).
  Hooks: [data-component="ThesisCard"][data-thesis-state], [data-thesis-status], [data-thesis-claim], [data-thesis-stance],
  [data-thesis-checks], [data-thesis-proposed], [data-thesis-accept], [data-thesis-reject], [data-thesis-why],
  [data-thesis-build], [data-thesis-cost], [data-thesis-history], [data-thesis-version], [data-thesis-cond],
  [data-thesis-stale={version id}], [data-thesis-stale-why], [data-thesis-build-again={version id}], [data-thesis-changed],
  [data-thesis-trade={lock id}][data-lock-state], [data-trade-cond], [data-trade-exit], [data-thesis-research-view],
  [data-trade-drop={predicate id}].
-->
<script lang="ts">
  // Building a thesis and what a build costs against the day's limit are for admin wallets.
  import { who } from '#lib/mandate/me.svelte';
  import Chip from '../Chip.svelte';
  import Button from '../Button.svelte';
  import Skeleton from '../Skeleton.svelte';
  import Glyph from '../Glyph.svelte';
  import Checklist from '../themes/Checklist.svelte';
  import Figures from './Figures.svelte';
  import type { ThesisView, ThesisVersion } from '#lib/screens/thesis/api';
  import { TONE, statusLine, stanceLine, statusWord, versionWhy, day, when, tally } from '#lib/screens/thesis/words';
  import { lockSummary, LOCK_TONE } from '#lib/screens/portfolio/trade';

  let { view, pending = false, error, onretry, compact = false, href, busy = null, onaccept, onreject, onbuild, onrebuild, headingLevel = 3, name }: {
    view: ThesisView | null | undefined; pending?: boolean; error?: string; onretry?: () => void; compact?: boolean; href?: string;
    busy?: 'accept' | 'reject' | 'build' | 'rebuild' | null; onaccept?: (v: ThesisVersion) => void; onreject?: (v: ThesisVersion) => void; onbuild?: () => void;
    onrebuild?: (v: ThesisVersion) => void; headingLevel?: 3 | 4; name?: string;
  } = $props();

  const cur = $derived(view?.current ?? null);
  const trade = $derived(who.admin ? view?.trade ?? null : null);
  const coin = $derived(name || 'this coin');
  // People read a thesis that has had no check yet as its first check's time, never as a doubt note.
  const firstCheck = $derived(view?.next_check_at && when(view.next_check_at) ? `First check ${when(view.next_check_at)}` : 'First check tonight');
  const invalidation = $derived(who.admin ? 'Invalidation' : 'What would prove this wrong');
  const whyPlain = $derived.by(() => {
    if (!view) return '';
    if (view.state === 'building') return `The thesis for ${coin} is being written.`;
    if (view.state === 'failed') return `Mandate could not write a thesis for ${coin} this time. It will try again after the next research.`;
    if (view.state === 'unlisted') return 'No thesis yet. Add this coin to your list to get one.';
    if (view.state === 'not_applicable') return 'This kind of coin gets no thesis.';
    return 'No thesis yet. A thesis is written after a deep dive on this coin.';
  });
  // the standing version is the locked one: its claim and conditions are the trade's, shown once
  const sameAsTrade = $derived(!!trade && !!cur && cur.id === trade.thesis_id);
  const research = $derived(trade ? (view?.research ?? null) : null);
  const others = $derived((view?.others ?? []).filter((o) => o.id !== research?.id));
  // the standing version is already shown above (the trade's, or the research view): no second copy of its claim
  const hideCur = $derived(sameAsTrade || (!!research && cur?.id === research.id));
  const prop = $derived(view?.proposed ?? null);
  const build = $derived(view?.build ?? null);
  const rebuilding = $derived(!!cur && (build?.status === 'queued' || build?.status === 'running'));
  const rebuildFailed = $derived(!!cur && build?.status === 'failed' && Date.parse(build.created_at) > Date.parse(cur.created_at));
  const hTag = $derived(`h${headingLevel}`);
  // the conditions' own tone under the chip: an out of date version's conditions may all hold
  const statusTone = $derived.by(() => {
    if (!cur || !view) return 'neutral';
    if (view.state !== 'stale') return TONE[view.state];
    const t = tally(cur.predicates);
    return t.breached || t.tripping ? 'warn' : 'ok';
  });
  let historyOpen = $state(false);
  const STATE_WORD: Record<string, string> = { holding: 'Intact', tripping: 'At risk', breached: 'Broken', unevaluable: 'Cannot be checked' };
  const condWord = (p: { state: string; last_checked_at: string | null }) => (p.state === 'holding' && !p.last_checked_at ? (who.admin ? 'Not checked yet' : firstCheck) : STATE_WORD[p.state] ?? p.state);
</script>

{#snippet conditions(v: ThesisVersion)}
  {#if compact}
    <ul class="conds">
      {#each v.predicates ?? [] as p (p.predicate_id)}
        <li data-thesis-cond={p.predicate_id} data-state={p.state}><span class="claim-s">{p.claim}</span><span class="t-label cw">{condWord(p)}</span>
          {#if p.reading}<div class="fig-row"><Figures reading={p.reading} faulty={p.faulty} compact /></div>{/if}</li>
      {/each}
    </ul>
  {:else if v.predicates?.length}
    <Checklist predicates={v.predicates} />
  {:else}
    <p class="t-secondary muted">No conditions on file for this version.</p>
  {/if}
{/snippet}

{#snippet stale(v: ThesisVersion)}
  {#if v.stale}
    <div class="stale" data-thesis-stale={v.id}>
      <p class="stale-line"><Glyph name="triangle-alert" /><span>{v.stale.sentence}</span></p>
      {#if !compact}
        <details class="body" data-thesis-stale-why><summary class="t-secondary">Why it is out of date</summary>
          <ul class="t-secondary prose list">{#each v.stale.reasons as r, i (i)}<li>{r.text}</li>{/each}</ul>
        </details>
        {#if v.can_rebuild && onrebuild && who.admin}
          <p class="t-secondary cost">Build again writes a proposed version {v.version + 1} for {v.scope} from the newest research; version {v.version} stands until you accept it. A build costs <b>{view?.estimate.text}</b>.</p>
          <div class="acts"><Button variant="primary" size="sm" glyph="rotate-cw" data-thesis-build-again={v.id} pending={busy === 'rebuild'} pendingLabel="Queuing..." onclick={() => onrebuild?.(v)}>Build again</Button></div>
        {/if}
      {/if}
    </div>
  {/if}
{/snippet}

{#snippet changed(v: ThesisVersion, open: boolean)}
  {#if v.what_changed?.lines.length && !compact}
    {#if open}
      <div class="changed" data-thesis-changed={v.id}>
        <p class="t-label sub">{who.admin ? `What changed since v${v.what_changed.since_version}` : 'What changed since the last version'}</p>
        <ul class="t-secondary list">{#each v.what_changed.lines as l, i (i)}<li>{l}</li>{/each}</ul>
      </div>
    {:else}
      <details class="body" data-thesis-changed={v.id}><summary class="t-secondary">{who.admin ? `What changed since v${v.what_changed.since_version}` : 'What changed since the last version'}</summary>
        <ul class="t-secondary prose list">{#each v.what_changed.lines as l, i (i)}<li>{l}</li>{/each}</ul>
      </details>
    {/if}
  {/if}
{/snippet}

{#snippet decide(v: ThesisVersion)}
  <div class="acts">
    <Button variant="primary" size="sm" glyph="check" data-thesis-accept pending={busy === 'accept'} pendingLabel="Accepting..." onclick={() => onaccept?.(v)}>Accept version {v.version}</Button>
    <Button variant="neutral" size="sm" glyph="x" data-thesis-reject pending={busy === 'reject'} pendingLabel="Rejecting..." onclick={() => onreject?.(v)}>Reject it</Button>
  </div>
{/snippet}

<div class="card" class:compact data-component="ThesisCard" data-thesis-state={view?.state ?? (pending ? 'pending' : 'error')}>
  {#if pending && !view}
    <Skeleton lines={3} />
  {:else if error && !view}
    <p class="t-secondary muted" role="status">{error}</p>
    {#if onretry}<div><Button variant="neutral" size="sm" glyph="rotate-cw" onclick={onretry}>Retry</Button></div>{/if}
  {:else if view}
    {#if trade}
      <section class="trade" data-thesis-trade={trade.id} data-lock-state={trade.state} aria-label={trade.label}>
        <svelte:element this={hTag} class="t-label lockk"><Glyph name="lock" />{trade.label}</svelte:element>
        <p class="head"><Chip tone={LOCK_TONE[trade.state]}>{trade.word}</Chip><span class="t-secondary muted">{lockSummary(trade)}</span></p>
        <p class="claim" data-trade-claim>{trade.headline}</p>
        {#if trade.state === 'broken'}
          <p class="exitl" data-trade-exit><Glyph name="octagon-alert" /><span>A fatal locked condition failed on two checks in a row: {trade.broken.map((p) => p.claim.replace(/\.$/, '')).join('; ')}. {trade.broken.map((p) => p.reading?.words.line ?? '').filter(Boolean).join(' ')} Close the position from the book; nothing closes on its own.</span></p>
          {#if who.admin}<p><a class="u t-secondary" href={`/research/admin/portfolio?position=${encodeURIComponent(view.subject_id)}`}>Open the position in the book</a></p>{/if}
        {/if}
        <ul class="conds">
          {#each trade.conditions as p (p.predicate_id)}
            <li data-trade-cond={p.predicate_id} data-state={p.state === 'broken' ? 'breached' : p.state}><span class="claim-s">{p.claim}</span><span class="t-label cw">{p.state_line}</span>
              {#if p.reading}<div class="fig-row"><Figures reading={p.reading} faulty={p.faulty_reason} compact={compact} /></div>{/if}
              {#if p.state === 'faulty' && who.admin}<div class="fig-row"><a class="u t-secondary" data-trade-drop={p.predicate_id} href={`/research/admin/portfolio?position=${encodeURIComponent(view.subject_id)}`}>Drop it from the lock, in the book</a></div>{/if}
            </li>
          {/each}
        </ul>
      </section>
    {/if}
    {#if research}
      <section class="research" data-thesis-research-view={research.id} aria-label="Research view">
        <p class="head"><span class="t-label rv">Research view</span><span class="t-secondary muted">version {research.version} for {research.scope}, written {day(research.created_at)}</span></p>
        {@render stale(research)}
        <p class="claim small">{research.headline}</p>
        <p class="status" data-tone={tally(research.predicates).breached || tally(research.predicates).tripping ? 'warn' : 'ok'}>{statusLine(research)}</p>
        <p class="t-secondary stance">{stanceLine(research)} The trade is judged on its locked conditions, not on these.</p>
        {@render conditions(research)}
      </section>
    {/if}
    {#if (cur || prop) && !hideCur}
      <p class="head">
        {#if trade}<span class="t-label rv">{cur?.portfolio_id ? 'Book view' : 'Research view'}</span>{:else}<Chip tone={TONE[view.state]}>{view.word}</Chip>{/if}
        {#if cur}<span class="t-secondary muted">{who.admin ? `version ${cur.version} for ${cur.scope}, written ${day(cur.created_at)}` : `Updated ${day(cur.created_at)}`}</span>{/if}
      </p>
    {/if}

    {#if cur}
      {@render stale(cur)}
      {#if !hideCur}
        <p class="claim" data-thesis-claim>{cur.headline}</p>
        <p class="status" data-thesis-status data-tone={statusTone}>{statusLine(cur)}</p>
      {/if}
      <p class="t-secondary stance" data-thesis-stance>{stanceLine(cur)}</p>
      {#if cur.body && !compact}
        <details class="body"><summary class="t-secondary">Read the whole argument</summary><p class="t-secondary prose">{cur.body}</p></details>
      {/if}
      {@render changed(cur, false)}
      {#if !hideCur}
        <svelte:element this={hTag} class="t-label sub">{invalidation}</svelte:element>
        {@render conditions(cur)}
      {/if}
      <p class="t-secondary checks" data-thesis-checks>
        {#if view.current?.last_checked_at}Last checked <span data-mask>{when(view.current.last_checked_at)}</span>.{:else if who.admin}Not checked yet.{/if}
        {#if view.checks_paused}{who.admin ? 'Checks wait while Portfolio jobs are paused.' : 'Checks are on hold for now.'}{:else if who.admin}Next check <span data-mask>{when(view.next_check_at)}</span>, the nightly pass.{:else}{view.current?.last_checked_at ? 'Next check' : 'First check'} <span data-mask>{when(view.next_check_at)}</span>.{/if}
      </p>
      {#each who.admin ? others : [] as o (o.id)}
        <div class="other" data-thesis-other={o.id}>
          <p class="t-secondary muted">Also standing for {o.scope}: version {o.version}, {statusWord(o.status).toLowerCase()}, written {day(o.created_at)}. {o.headline}</p>
          {@render stale(o)}
        </div>
      {/each}
      {#if rebuilding}<p class="t-secondary muted" data-thesis-rebuild>{#if who.admin}A new version is building ({build?.status}).{build?.held ? ` ${build.held}` : ''}{:else}The thesis for {coin} is being written.{/if}</p>{/if}
      {#if rebuildFailed}<p class="t-secondary warn" data-thesis-rebuild>{#if who.admin}The last rebuild failed: {build?.reason}. This version still stands.{:else}Mandate could not write a thesis for {coin} this time. It will try again after the next research.{/if}</p>{/if}
    {/if}

    {#if prop}
      <section class="proposed" data-thesis-proposed={prop.id} aria-label={who.admin ? `Proposed version ${prop.version}` : 'New thesis'}>
        <p class="t-label kick">{who.admin ? 'Proposed: waiting for you to accept' : `A new thesis for ${coin} is being reviewed.`}</p>
        <p class="claim small" data-thesis-claim={cur ? 'proposed' : undefined}>{prop.headline}</p>
        <p class="t-secondary stance">{stanceLine(prop)}</p>
        {@render changed(prop, true)}
        {#if !cur && prop.body && !compact}
          <details class="body"><summary class="t-secondary">Read the whole argument</summary><p class="t-secondary prose">{prop.body}</p></details>
        {/if}
        {#if !cur}<svelte:element this={hTag} class="t-label sub">{invalidation}</svelte:element>{/if}
        {#if cur && !compact}
          {@const t = tally(prop.predicates)}
          <p class="t-secondary muted">{t.total} condition{t.total === 1 ? '' : 's'} would prove it wrong.</p>
        {:else}
          {@render conditions(prop)}
        {/if}
        {#if who.admin}<p class="t-secondary muted">{cur ? `Accepting it replaces version ${cur.version}, which is kept in the history; rejecting it keeps version ${cur.version}.` : 'Accepting it starts the nightly checks; rejecting it closes it and keeps it in the history.'}</p>{/if}
        {#if trade}<p class="t-secondary muted" data-thesis-trade-note>The trade keeps its locked conditions either way: stricter conditions are accepted into the lock from the position in the book.</p>{/if}
        {#if who.admin}{@render decide(prop)}{/if}
      </section>
    {/if}

    {#if !cur && !prop}
      <p class="why" data-thesis-why data-tone={TONE[view.state]}>
        {#if view.state === 'building'}<span class="live-dot" aria-hidden="true"></span>{:else if view.state === 'failed'}<Glyph name="circle-alert" />{/if}
        <span>{who.admin ? view.why : whyPlain}</span>
      </p>
      {#if view.state === 'building' && build?.held && who.admin}<p class="t-secondary muted" data-thesis-held>{build.held}</p>{/if}
      {#if view.state === 'failed' && build?.offences?.length && !compact && who.admin}
        <details class="body" data-thesis-offences><summary class="t-secondary">What our checks rejected</summary>
          <ul class="t-secondary prose list">{#each build.offences as o, i (i)}<li>{o}</li>{/each}</ul>
        </details>
      {/if}
      {#if view.state === 'none' || view.state === 'unlisted'}
        <p class="t-secondary muted">A thesis is the research's claim with the conditions that would prove it wrong; Mandate checks them every night.</p>
      {/if}
      {#if view.can_build && !compact && who.admin}
        <p class="t-secondary cost" data-thesis-cost>A build costs <b>{view.estimate.text}</b>{view.estimate.typical ? `, from the last ${view.estimate.samples} builds` : ''}. {view.budget.sentence}</p>
        <div class="acts"><Button variant="primary" size="sm" glyph="flask-conical" data-thesis-build pending={busy === 'build'} pendingLabel="Queuing..." onclick={() => onbuild?.()}>{view.build_label}</Button></div>
      {/if}
    {/if}

    {#if view.versions.length && !compact}
      <div class="hist">
        <button type="button" class="u t-secondary" aria-expanded={historyOpen} data-thesis-history onclick={() => (historyOpen = !historyOpen)}>
          {who.admin ? `${historyOpen ? 'Hide' : 'Show'} the version history (${view.versions.length})` : `Earlier versions (${view.versions.length})`}
        </button>
        {#if historyOpen}
          <ol class="versions">
            {#each view.versions as v (v.id)}
              <li data-thesis-version={v.version} data-status={v.status}>
                <span class="t-data vn">{who.admin ? `v${v.version}` : day(v.created_at)}</span>
                <span>{#if who.admin}<b>{statusWord(v.status)}</b>, {v.scope}, written {day(v.created_at)}{v.superseded_at ? `, ended ${day(v.superseded_at)}` : ''}{versionWhy(v) ? `: ${versionWhy(v)}` : ''}.{:else}<b>{v.status === 'superseded' ? 'Replaced' : v.status === 'proposed' ? 'Being reviewed' : statusWord(v.status)}</b>{v.superseded_at ? `, replaced ${day(v.superseded_at)}` : ''}.{/if}
                  <span class="t-secondary muted">{v.headline}</span></span>
              </li>
            {/each}
          </ol>
        {/if}
      </div>
    {/if}

    {#if compact && href}
      <p><a class="u t-secondary" {href}>{!cur && !prop && view.can_build ? 'Build it on the asset page' : 'The whole thesis on the asset page'}</a></p>
    {/if}
  {/if}
</div>

<style>
  .card { display: grid; gap: var(--size-3); }
  .trade { display: grid; gap: var(--size-2); padding-bottom: var(--size-3); border-bottom: 1px solid var(--border-subtle); }
  .lockk { display: inline-flex; align-items: center; gap: 6px; margin: 0; color: var(--fg); }
  .exitl { display: flex; align-items: baseline; gap: var(--size-2); padding: var(--size-2) var(--size-3); border-left: 2px solid var(--solid-danger); background: var(--bg-danger-subtle); color: var(--fg-danger-strong); font-weight: 500; text-wrap: pretty; }
  .exitl :global(.glyph) { flex: none; align-self: center; }
  .rv { color: var(--fg); }
  .research { display: grid; gap: var(--size-2); padding-bottom: var(--size-3); border-bottom: 1px solid var(--border-subtle); }
  p { margin: 0; }
  .head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); }
  .muted { color: var(--fg-muted); }
  .claim { font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); font-weight: 500; text-wrap: pretty; max-width: 60ch; }
  .compact .claim, .claim.small { font-size: var(--text-body); line-height: var(--text-body-lh); letter-spacing: 0; }
  .status { font-weight: 500; }
  .status[data-tone="warn"] { color: var(--fg-warning-strong); }
  .status[data-tone="danger"] { color: var(--fg-danger-strong); }
  .stance { color: var(--fg-muted); }
  .sub { margin: var(--size-2) 0 0; color: var(--fg-muted); }
  .body summary { cursor: pointer; color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; }
  .prose { margin-top: var(--size-2); white-space: pre-line; max-width: 72ch; text-wrap: pretty; }
  .list { padding-left: var(--size-4); display: grid; gap: var(--size-1); }
  .checks { color: var(--fg-muted); }
  .warn { color: var(--fg-warning-strong); }
  .stale { display: grid; gap: var(--size-2); padding: var(--size-2) var(--size-3); border-left: 2px solid var(--fg-warning); }
  .stale-line { display: flex; align-items: baseline; gap: var(--size-2); font-weight: 500; color: var(--fg-warning-strong); text-wrap: pretty; }
  .stale-line :global(.glyph) { flex: none; align-self: center; }
  .other { display: grid; gap: var(--size-2); }
  .changed { display: grid; gap: var(--size-1); }
  .proposed { display: grid; gap: var(--size-2); padding: var(--size-3) var(--size-4); border-left: 2px solid var(--fg-warning); background: var(--bg-warning-subtle); }
  .kick { color: var(--fg-warning-strong); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--size-2); }
  .why { display: flex; align-items: center; gap: var(--size-2); font-weight: 500; text-wrap: pretty; }
  .why[data-tone="danger"] { color: var(--fg-danger-strong); }
  .cost b { color: var(--fg); font-weight: 500; }
  .cost { color: var(--fg-muted); }
  .conds { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--size-1); }
  .conds li { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--size-3); align-items: baseline; padding: 2px 0; border-bottom: 1px solid var(--border-subtle); }
  .cw { color: var(--fg-muted); white-space: nowrap; }
  .conds li[data-state="tripping"] .cw { color: var(--fg-warning-strong); }
  .conds li[data-state="breached"] .cw { color: var(--fg-danger-strong); }
  .conds li[data-state="faulty"] .cw { color: var(--fg-warning-strong); }
  .fig-row { grid-column: 1 / -1; min-width: 0; }
  .claim-s { text-wrap: pretty; }
  .u { padding: 0; border: 0; background: none; color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; cursor: pointer; justify-self: start; }
  .hist { display: grid; gap: var(--size-2); }
  .versions { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--size-2); }
  .versions li { display: grid; grid-template-columns: 3ch minmax(0, 1fr); gap: var(--size-3); align-items: baseline; }
  .vn { color: var(--fg-muted); }
  .versions b { font-weight: 500; }
  .live-dot { flex: none; width: var(--size-2); height: var(--size-2); border-radius: var(--radius-pill); background: var(--fg); }
  @media (prefers-reduced-motion: no-preference) { .live-dot { animation: dot-pulse var(--motion-loop) ease-in-out infinite alternate; } }
</style>
