<script lang="ts">
  /*
    Lead (22 Oct 2026; core/internal/lead, migration 0060; the AI audit, section 4). The operator: "when it want to carry
    an action it should propose it for acception or denial, meaning it needs to give reasonable reason why it's proposing
    to do this for asset or perform an action, just to always know what it's doing till i can trust it, it should have
    its own page and also queue the job it wants to run, if it one to do multiple action for same asset or multiple
    same action it should chain it, so I can approve the flow or review it". And: "prompt me to close, don't close
    yourself".
    The lede says what waits for you; beside it the lead's switch with its daily cost (on asks first and states the
    cost). Then the chains waiting for you, each as a flow you approve whole or step by step, reorder, edit or gate for
    review; the chains running (Continue or Stop at a review, Undo where it can); what it watches and why; its track
    record and the trust switch per type (every type starts asking you); the history (done, denied, expired, with each
    decision); and its own cost against its budget. GET /api/lead, /chains, /watching, /track-record, /cost; the
    decisions POST or PATCH /api/lead/chains/{id} and /api/lead/proposals/{id}; PUT /api/lead/settings switches it.
  */
  import { onMount } from 'svelte';
  import { toast } from 'svelte-sonner';
  import { Screen, Lede, BlockHead, Columns, Skeleton, Inspector, Empty } from '#lib/components';
  import Banner from '#lib/shell/Banner.svelte';
  import LeadChain from '#lib/components/lead/LeadChain.svelte';
  import LeadSwitch from '#lib/components/lead/LeadSwitch.svelte';
  import LeadTrust from '#lib/components/lead/LeadTrust.svelte';
  import { useLead, usePending, useHistory, useWatching, useTrackRecord, useCost, useLeadVerb, useLeadSwitch, useRunNow, useTrust, type LeadVerb } from '#lib/screens/lead/query';
  import { usd, CHAIN_WORD, KIND_WORD, type Chain, type ChainPatch } from '#lib/screens/lead/api';
  import { rise } from '#lib/screens/detail/rise';

  const q = useLead();
  const pend = usePending();
  const hist = useHistory();
  const watchQ = useWatching();
  const trackQ = useTrackRecord();
  const costQ = useCost();
  const verb = useLeadVerb();
  const sw = useLeadSwitch();
  const run = useRunNow();
  const trust = useTrust();
  const h = $derived(q.data);
  const all = $derived(pend.data?.chains ?? []);
  const waiting = $derived(all.filter((c) => c.status === 'pending'));
  const running = $derived(all.filter((c) => c.status !== 'pending'));
  const now = $derived(h ? Date.parse(h.as_of) : Date.now());

  const head = $derived.by(() => {
    if (!h) return '';
    if (!h.config.enabled) return 'The lead is off. It reads nothing and proposes nothing until you turn it on.';
    const n = h.pending_chains;
    if (n) return `${n} ${n === 1 ? 'chain waits' : 'chains wait'} for you to approve, deny or edit.`;
    if (h.running_chains) return `Nothing waits for you; ${h.running_chains} accepted ${h.running_chains === 1 ? 'chain runs' : 'chains run'} through the queue.`;
    return 'Nothing to propose right now.';
  });
  const detail = $derived(h ? `It reads the day at ${h.next_run}, proposes at most ${h.config.max_chains} chains, and runs nothing until you accept. ${h.accept_rate_30d === null
    ? 'No decisions yet.' : `You accepted ${Math.round(h.accept_rate_30d * 100)}% of its last ${h.decided_30d} proposals.`}` : '');

  let busy = $state<Record<string, string>>({});
  let errors = $state<Record<string, string>>({});
  async function act(chain: Chain, key: string, v: LeadVerb, done: string) {
    busy = { ...busy, [chain.id]: key };
    errors = Object.fromEntries(Object.entries(errors).filter(([k]) => k !== chain.id));
    try {
      await verb.mutateAsync(v);
      toast(done);
    } catch (e) {
      errors = { ...errors, [chain.id]: (e as Error).message };
    } finally {
      busy = Object.fromEntries(Object.entries(busy).filter(([k]) => k !== chain.id));
    }
  }
  const handlers = (c: Chain) => ({
    ondecide: (d: 'accept' | 'deny') => act(c, `chain:${d}`, { kind: 'chain', id: c.id, decision: d },
      d === 'accept' ? `${c.title}: accepted. Its steps run through the queue under your budgets.` : `${c.title}: denied. Nothing runs.`),
    onstep: (id: string, d: 'accept' | 'deny') => act(c, `step:${id}:${d}`, { kind: 'step', id, decision: d },
      d === 'accept' ? 'Step accepted.' : 'Step denied; the steps that need it are skipped.'),
    onpatch: (patch: ChainPatch) => act(c, 'patch', { kind: 'patch', id: c.id, patch }, 'Saved.'),
    onreview: (id: string, d: 'continue' | 'stop') => act(c, `review:${id}:${d}`, { kind: 'review', id, decision: d },
      d === 'continue' ? 'Continued: the next step starts.' : 'Stopped here: the steps after it are skipped.'),
    onundo: (id: string) => act(c, `undo:${id}`, { kind: 'undo', id }, 'Undone.'),
  });

  async function onswitch(on: boolean, cost?: number) {
    await sw.mutateAsync({ on, cost });
    toast(on ? `The lead is on: up to ${usd(cost)} a day, and nothing runs until you accept.` : 'The lead is off. Chains you accepted keep their place.');
  }
  async function onrun() {
    try {
      const r = await run.mutateAsync(undefined);
      toast(r.line);
    } catch (e) { toast((e as Error).message); }
  }
  let trusting = $state<string | null>(null);
  async function ontrust(type: string, on: boolean) {
    trusting = type;
    try {
      await trust.mutateAsync({ type, on });
      toast(on ? 'It may now accept that type itself, within its daily cap. You can switch it back here.' : 'That type asks you again.');
    } finally { trusting = null; }
  }

  // /lead#chain-<id> (the bell's link): scroll to the chain once it is on the page
  let jumped = false;
  $effect(() => {
    if (jumped || !all.length || typeof location === 'undefined' || !location.hash.startsWith('#chain-')) return;
    const el = document.getElementById(location.hash.slice(1));
    if (el) { jumped = true; el.scrollIntoView({ block: 'start' }); }
  });
  onMount(() => () => { jumped = true; });

  const costMax = $derived(Math.max(costQ.data?.budget_usd ?? 0.15, ...(costQ.data?.days ?? []).map((d) => d.cost_usd)));
  const dayWord = (d: string) => new Date(`${d}T00:00:00Z`).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' });
</script>

<Screen id="lead" title="Lead" mastMeta={h ? `${h.pending_chains} waiting` : undefined}>
  {#snippet decision()}
    <Columns>
      {#snippet main()}
        {#if h}
          <div class="lede" data-lead-lede>
            <Lede kicker="Proposes, never acts" figure={h.pending_chains} {head} {detail} />
            {#if h.halted}<Banner kind="paused" text={h.held ?? 'Everything is stopped or paused.'} />{/if}
          </div>
        {:else if q.isError}
          <Banner kind="unavailable" heading="Mandate is not answering." text={`GET /api/lead: ${(q.error as Error).message}.`} action={{ label: 'Retry', onclick: () => q.refetch() }} />
        {:else}<Skeleton lines={3} />{/if}
      {/snippet}
      {#snippet side()}<LeadSwitch header={h} switching={sw.isPending} running={run.isPending} {onswitch} {onrun} />{/snippet}
    </Columns>
  {/snippet}
  {#snippet note()}
    {#if h?.last_run?.missing?.length}
      <p class="t-caption miss" data-lead-missing>What the last reading could not see: {h.last_run.missing.join('; ')}.</p>
    {/if}
  {/snippet}
  {#snippet list()}
    <div class="stack">
      <section aria-labelledby="ld-wait-h" data-group="waiting">
        <BlockHead id="ld-wait-h" label="Waiting for you" meta={`${waiting.length} · approve a flow whole, or step by step`} />
        {#if pend.data && waiting.length}
          <ol class="chains">
            {#each waiting as c (c.id)}<li><LeadChain chain={c} {now} busy={busy[c.id] ?? null} error={errors[c.id]} halted={h?.halted} {...handlers(c)} /></li>{/each}
          </ol>
        {:else if pend.data && h}
          <Empty status="success" count={0} type="first-use" screen="lead.waiting" replacesHeading
            heading={h.config.enabled ? 'Nothing to propose right now.' : 'The lead is off.'}
            line={h.config.enabled ? `It reads the day at ${h.next_run}. "Nothing to propose" is a good answer: it spends nothing and asks nothing.` : 'Turn it on beside the lede. It then reads the day once at its time and proposes at most a few chains; nothing runs until you accept.'} />
        {:else if pend.isError}
          <p class="t-secondary none">The chains cannot be read right now: {(pend.error as Error).message}</p>
        {:else}<Skeleton lines={6} />{/if}
      </section>

      {#if running.length}
        <section aria-labelledby="ld-run-h" data-group="running" {@attach rise(1)}>
          <BlockHead id="ld-run-h" label="Accepted and running" meta={`${running.length} · through the queue, under your budgets`} />
          <ol class="chains">
            {#each running as c (c.id)}<li><LeadChain chain={c} {now} busy={busy[c.id] ?? null} error={errors[c.id]} halted={h?.halted} onreview={handlers(c).onreview} onundo={handlers(c).onundo} /></li>{/each}
          </ol>
        </section>
      {/if}

      <section aria-labelledby="ld-watch-h" data-group="watching" {@attach rise(2)}>
        <BlockHead id="ld-watch-h" label="What it is watching" meta={`${watchQ.data?.watching.length ?? 0} · and why`} />
        {#if watchQ.data?.watching.length}
          <ul class="watch">
            {#each watchQ.data.watching as w (w.subject_id ?? w.theme_id)}
              <li data-watch={w.label}>
                <a class="u name" href={w.subject_id ? `/research/coin/${w.subject_id}` : `/research/themes/${w.theme_id}`}>{w.label}</a>
                <span class="t-secondary">{w.why}</span>
                <span class="t-caption since" data-mask>since {dayWord(w.since.slice(0, 10))}</span>
              </li>
            {/each}
          </ul>
        {:else}<p class="t-secondary none">Nothing yet. It notes here what it keeps an eye on between readings.</p>{/if}
      </section>

      <section aria-labelledby="ld-trust-h" data-group="trust" {@attach rise(3)}>
        <BlockHead id="ld-trust-h" label="Track record and trust" meta={trackQ.data ? `bar: ${trackQ.data.threshold.min_days} days, ${trackQ.data.threshold.min_proposals} decided, ${trackQ.data.threshold.min_accept_pct}% accepted` : undefined} />
        <LeadTrust types={trackQ.data?.types} busy={trusting} {ontrust} />
      </section>

      <section aria-labelledby="ld-hist-h" data-group="history" {@attach rise(4)}>
        <BlockHead id="ld-hist-h" label="History" meta={`${hist.data?.chains.length ?? 0} · done, denied and expired`} />
        {#if hist.data?.chains.length}
          <ul class="hist">
            {#each hist.data.chains as c (c.id)}
              <li data-history={c.id} data-status={c.status}>
                <span class="t-label hk">{KIND_WORD[c.kind]}</span>
                <span class="ht">{c.title}</span>
                <span class="t-secondary hs">{CHAIN_WORD[c.status]}{c.decided_by ? ` by ${c.decided_by === 'you' ? 'you' : c.decided_by === 'lead' ? 'the lead, under your trust' : 'expiry'}` : ''}{c.decision_note ? `: ${c.decision_note}` : ''}</span>
                {#if c.steps[0]?.result_line}<span class="t-caption hr">{c.steps[0].result_line}</span>{/if}
                {#if c.steps[0]?.outcome?.line}<span class="t-caption hr">Outcome: {c.steps[0].outcome.line}</span>{/if}
                <details class="disc"><summary class="t-caption">Why it proposed it</summary><p class="t-secondary">{c.reason}</p></details>
              </li>
            {/each}
          </ul>
        {:else}<p class="t-secondary none">No decided chain yet.</p>{/if}
      </section>

      <section aria-labelledby="ld-cost-h" data-group="cost" {@attach rise(5)}>
        <BlockHead id="ld-cost-h" label="Its own cost" meta={costQ.data?.line} />
        {#if costQ.data?.days.length}
          <ol class="bars" aria-label="The lead's own AI cost per day, against its daily budget">
            {#each costQ.data.days as d (d.day)}
              <li data-cost-day={d.day}><span class="t-caption bd">{dayWord(d.day)}</span><span class="bar" aria-hidden="true"><span class="fill" style:--w={`${Math.round((d.cost_usd / costMax) * 100)}%`}></span></span><span class="t-data bv">{usd(d.cost_usd)}</span></li>
            {/each}
          </ol>
        {:else}<p class="t-secondary none">It has spent nothing yet.</p>{/if}
      </section>
    </div>
  {/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Chain" />{/snippet}
</Screen>

<style>
  .lede { display: grid; gap: var(--size-3); }
  .miss { margin: 0; color: var(--fg-muted); }
  .stack { display: grid; gap: var(--size-10); }
  .chains { display: grid; gap: var(--size-6); margin: var(--size-3) 0 0; padding: 0; list-style: none; }
  .none { margin: var(--size-3) 0 0; color: var(--fg-muted); }
  .watch, .hist { display: grid; gap: var(--size-3); margin: var(--size-3) 0 0; padding: 0; list-style: none; }
  .watch li { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--size-1) var(--size-3); padding-left: var(--size-2); border-left: 2px solid var(--fg); }
  .name { font-weight: 500; }
  .u { color: inherit; text-decoration: underline 1px; text-underline-offset: 3px; }
  .since, .hk, .hr { color: var(--fg-muted); }
  .hist li { display: grid; gap: 2px; padding-bottom: var(--size-3); border-bottom: 1px solid var(--border-subtle); }
  .hist li[data-status="denied"] .ht, .hist li[data-status="expired"] .ht { text-decoration: line-through 1px; }
  .ht { font-weight: 500; }
  .disc summary { cursor: pointer; width: fit-content; }
  .disc p { margin: var(--size-1) 0 0; max-width: 72ch; }
  .bars { display: grid; gap: var(--size-2); margin: var(--size-3) 0 0; padding: 0; list-style: none; max-width: 520px; }
  .bars li { display: grid; grid-template-columns: 64px minmax(0, 1fr) 56px; align-items: center; gap: var(--size-3); }
  .bar { height: 8px; box-shadow: inset 0 0 0 1px var(--border-strong); }
  .fill { display: block; width: var(--w); height: 100%; background: var(--fg); }
  .bv { text-align: right; }
</style>
