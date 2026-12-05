<!--
  LeadChain: one chain of the lead's proposals as a flow (core/internal/lead; the AI audit, section 4.4). The operator:
  "if it one to do multiple action for same asset or multiple same action it should chain it, so I can approve the
  flow or review it". An asset chain is several actions on one asset in order; a batch is one action across several
  assets, side by side; a single is one step. The flow draws each step as a box joined by a line, with a diamond where
  you asked to review a step's result before the next one; a denied or skipped step is dashed and struck through.
  Under the flow, each step: its plain reason, the evidence (figures from stored rows, each linked), what it would cost
  and which budget pays, the job it would queue (shown, never queued before you accept), and what happens if you deny
  it. While the chain waits: Approve flow and Deny all for the whole chain, and per step Accept, Deny, Move earlier or
  later (dependencies are checked by the core), Review before the next step, and Edit its parameters. While it runs:
  Continue or Stop at a review, and Undo where the core says it can.
  Motion: the flow draws in once, box by box with its lines; nothing moves under reduced motion, the console's Motion
  setting or keyboard arrival.
  Props: chain, now (ms, for the expiry), busy (the key of the verb in flight), halted (accepted steps wait), error,
  ondecide, onstep, onpatch, onreview, onundo.
  Hooks: [data-component="LeadChain"][data-chain][data-kind][data-status], [data-flow] [data-node=<seq>][data-status],
  [data-link][data-gate], [data-step=<seq>], [data-evidence], [data-draft], [data-verb=<name>], [data-edit].
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import Button from '../Button.svelte';
  import { motion } from '#lib/motion.svelte';
  import { KIND_WORD, STEP_WORD, CHAIN_WORD, usd, expiresIn, type Chain, type Step, type ChainPatch } from '#lib/screens/lead/api';

  let { chain, now = Date.now(), busy = null, halted = false, error, ondecide, onstep, onpatch, onreview, onundo }: {
    chain: Chain; now?: number; busy?: string | null; halted?: boolean; error?: string;
    ondecide?: (decision: 'accept' | 'deny') => void; onstep?: (id: string, decision: 'accept' | 'deny') => void;
    onpatch?: (patch: ChainPatch) => void; onreview?: (id: string, decision: 'continue' | 'stop') => void; onundo?: (id: string) => void;
  } = $props();

  let moving = $state(false);
  onMount(() => { moving = !motion.reduced && document.documentElement.dataset.input !== 'keyboard'; });

  const open = $derived(chain.status === 'pending');
  const struck = (s: Step) => s.status === 'denied' || s.status === 'skipped' || s.status === 'expired';
  const parallel = $derived(chain.kind === 'batch');
  const pendingSteps = $derived(chain.steps.filter((s) => s.status === 'pending').length);
  const head = $derived(`${KIND_WORD[chain.kind]}${chain.subject ? ` · ${chain.subject}` : chain.kind === 'batch' ? ` · ${chain.steps.length} assets` : ''}`);
  const meta = $derived([
    open ? expiresIn(chain.expires_at, now) : CHAIN_WORD[chain.status],
    chain.est_cost_usd > 0 ? `about ${usd(chain.est_cost_usd)} if all accepted` : 'no AI cost',
    chain.budgets.length ? `paid from ${chain.budgets.join(' and ')}` : '',
  ].filter(Boolean));
  const label = (s: Step) => `step ${s.seq}: ${s.action_label}${s.target ? `, ${s.target}` : ''}`;

  // Reorder: a step moves only past steps it does not depend on (and that do not depend on it); the core checks too.
  const bySeq = $derived(new Map(chain.steps.map((s) => [s.seq, s])));
  function canSwap(a: Step | undefined, b: Step | undefined) {
    return !!a && !!b && !b.depends_on.includes(a.seq) && !a.depends_on.includes(b.seq);
  }
  function move(s: Step, dir: -1 | 1) {
    const order = [...chain.steps].sort((x, y) => x.seq - y.seq).map((x) => x.id);
    const i = order.indexOf(s.id), j = i + dir;
    if (j < 0 || j >= order.length) return;
    [order[i], order[j]] = [order[j], order[i]];
    onpatch?.({ order });
  }

  // Editing: the parameters a step takes that a person may change in words; ids the core resolved stay as they are.
  const EDITABLE: Record<string, string> = { questions: 'Questions to answer, one per line', reason: 'Reason', entry: 'Entry', invalidation: 'Wrong if', size_pct: 'Suggested size, % of the book' };
  let editing = $state<string | null>(null);
  let draft = $state<Record<string, string>>({});
  const editable = (s: Step) => Object.keys(s.params).filter((k) => k in EDITABLE);
  function startEdit(s: Step) {
    editing = s.id;
    draft = Object.fromEntries(editable(s).map((k) => {
      const v = s.params[k];
      return [k, Array.isArray(v) ? v.join('\n') : v === undefined || v === null ? '' : String(v)];
    }));
  }
  function saveEdit(s: Step) {
    const out: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(draft)) {
      out[k] = k === 'questions' ? v.split('\n').map((x) => x.trim()).filter(Boolean) : k === 'size_pct' ? Number(v) : v.trim();
    }
    onpatch?.({ params: { [s.id]: out } });
    editing = null;
  }
  const show = (v: unknown) => (Array.isArray(v) ? v.join('; ') : v === null || v === undefined || v === '' ? 'n/a' : String(v));
  const PARAM_WORD: Record<string, string> = { questions: 'Questions', reason: 'Reason', list_name: 'List', entry: 'Entry', invalidation: 'Wrong if', size_pct: 'Size, % of book' };
  const shownParams = (s: Step) => Object.entries(s.params).filter(([k]) => k in PARAM_WORD);
  const draftRows = (s: Step) => {
    const j = s.draft_job ?? {};
    return [
      ['Job', String(j.kind ?? 'none')], ['Queued by', 'the lead, after you accept'], ['Budget', s.budget_label ?? 'none'],
      ['Estimated cost', s.est_cost_usd > 0 ? usd(s.est_cost_usd) : 'no AI cost'],
    ];
  };
</script>

<article class="chain" id={`chain-${chain.id}`} data-component="LeadChain" data-chain={chain.id} data-kind={chain.kind} data-status={chain.status}
  data-moving={moving ? '' : undefined} aria-labelledby={`lc-${chain.id}-h`}>
  <header class="head">
    <p class="t-label kick">{head}{#if chain.auto_accepted}<span class="auto" data-auto>Accepted automatically</span>{/if}</p>
    <h3 class="title" id={`lc-${chain.id}-h`}>{chain.title}</h3>
    <p class="t-secondary meta"><span data-mask>{meta[0]}</span>{#each meta.slice(1) as m (m)}<span>&nbsp;· {m}</span>{/each}</p>
  </header>
  <p class="reason">{chain.reason}</p>

  <ol class="flow" data-flow={chain.kind} data-parallel={parallel ? '' : undefined} aria-label={`The flow: ${chain.steps.length} ${chain.steps.length === 1 ? 'step' : 'steps'}${parallel ? ', side by side' : ', in order'}`}>
    {#each chain.steps as s, i (s.id)}
      <li class="node" data-node={s.seq} data-status={s.status} data-struck={struck(s) ? '' : undefined} style:--i={i}>
        <span class="t-micro n">{s.seq}</span>
        <span class="act">{s.action_label}</span>
        {#if s.target}<span class="t-secondary tgt">{s.target}</span>{/if}
        <span class="t-caption st">{STEP_WORD[s.status]}{s.est_cost_usd > 0 ? ` · ${usd(s.est_cost_usd)}` : ''}</span>
        {#if s.depends_on.length && !parallel}<span class="t-caption dep">after step {s.depends_on.join(' and ')}</span>{/if}
      </li>
      {#if i < chain.steps.length - 1 && !parallel}
        <li class="link" aria-hidden="true" data-link={s.seq} data-gate={s.review_gate ? '' : undefined} style:--i={i}>
          <span class="line"></span>{#if s.review_gate}<span class="gate"></span><span class="t-micro gw">review</span>{/if}
        </li>
      {/if}
    {/each}
  </ol>
  {#if parallel}<p class="t-caption pnote">Side by side: each runs on its own within its budget and your daily cap; a denied one is skipped and the others still run.</p>{/if}
  {#if halted && !open && (chain.status === 'running' || chain.status === 'accepted' || chain.status === 'partly_accepted')}
    <p class="t-secondary held" data-held>Accepted. Everything is stopped or paused, so its steps wait and start when you resume.</p>
  {/if}

  <div class="steps">
    {#each chain.steps as s (s.id)}
      <section class="step" data-step={s.seq} data-status={s.status} aria-label={`Step ${s.seq}`}>
        <h4 class="sh"><span class="t-micro n">{s.seq}</span> {s.action_label}{#if s.target}<span class="t-secondary"> · {s.target}</span>{/if}</h4>
        <p class="why">{s.reason}</p>
        {#if shownParams(s).length}
          <dl class="params">
            {#each shownParams(s) as [k, v] (k)}<div><dt class="t-caption">{PARAM_WORD[k]}</dt><dd>{show(v)}</dd></div>{/each}
          </dl>
        {/if}
        <details class="disc" data-evidence>
          <summary class="t-secondary">Evidence ({s.evidence.length})</summary>
          <ul class="ev">
            {#each s.evidence as e (e.ref)}
              <li><span class="t-micro ek">{e.kind.replace(/_/g, ' ')}</span> {#if e.href}<a class="u" href={e.href}>{e.figure}</a>{:else}{e.figure}{/if}</li>
            {/each}
          </ul>
        </details>
        <details class="disc" data-draft>
          <summary class="t-secondary">Draft job{s.draft_job ? '' : ': none, it acts at once'}</summary>
          <dl class="params">
            {#each draftRows(s) as [k, v] (k)}<div><dt class="t-caption">{k}</dt><dd>{v}</dd></div>{/each}
          </dl>
          <p class="t-caption">Shown, not queued: nothing runs until you accept.</p>
        </details>
        <p class="t-secondary deny"><span class="t-label dl">If denied</span> {s.if_denied}</p>
        {#if s.result_line}<p class="t-secondary result" data-result>{s.result_line}</p>{/if}
        {#if s.outcome?.line}<p class="t-caption outcome" data-outcome={s.outcome.grade}>Outcome: {s.outcome.line}</p>{/if}

        {#if editing === s.id}
          <form class="edit" data-edit={s.seq} onsubmit={(e) => { e.preventDefault(); saveEdit(s); }}>
            {#each editable(s) as k (k)}
              <label class="field"><span class="t-caption">{EDITABLE[k]}</span>
                {#if k === 'questions'}<textarea rows="3" bind:value={draft[k]}></textarea>{:else}<input type={k === 'size_pct' ? 'number' : 'text'} step="0.1" bind:value={draft[k]} />{/if}
              </label>
            {/each}
            <span class="verbs">
              <Button size="sm" variant="primary" type="submit" data-verb="save">Save the edit</Button>
              <Button size="sm" variant="ghost" onclick={() => (editing = null)}>Cancel</Button>
            </span>
          </form>
        {/if}

        <div class="verbs">
          {#if open && s.status === 'pending'}
            {#if onstep}
              <Button size="sm" variant="neutral" glyph="check" data-verb="accept-step" aria-label={`Accept ${label(s)}`} pending={busy === `step:${s.id}:accept`} pendingLabel="Accepting..." onclick={() => onstep?.(s.id, 'accept')}>Accept</Button>
              <Button size="sm" variant="neutral" glyph="x" data-verb="deny-step" aria-label={`Deny ${label(s)}`} pending={busy === `step:${s.id}:deny`} pendingLabel="Denying..." onclick={() => onstep?.(s.id, 'deny')}>Deny</Button>
            {/if}
            {#if onpatch}
              {#if chain.steps.length > 1}
                <Button size="sm" variant="ghost" glyph="arrow-up" data-verb="earlier" aria-label={`Move ${label(s)} earlier`} unavailable={canSwap(bySeq.get(s.seq - 1), s) ? undefined : 'It cannot come before the step it depends on, or it is first.'} onclick={() => move(s, -1)}>Earlier</Button>
                <Button size="sm" variant="ghost" glyph="arrow-down" data-verb="later" aria-label={`Move ${label(s)} later`} unavailable={canSwap(s, bySeq.get(s.seq + 1)) ? undefined : 'A later step depends on it, or it is last.'} onclick={() => move(s, 1)}>Later</Button>
              {/if}
              <label class="gatebox t-secondary" data-verb="gate">
                <input type="checkbox" checked={s.review_gate} onchange={(e) => onpatch?.({ review_gates: { [s.id]: (e.currentTarget as HTMLInputElement).checked } })} />
                Review the result before the next step
              </label>
              {#if editable(s).length && editing !== s.id}<Button size="sm" variant="ghost" glyph="sliders-horizontal" data-verb="edit" aria-label={`Edit ${label(s)}`} onclick={() => startEdit(s)}>Edit</Button>{/if}
            {/if}
          {:else if s.status === 'waiting_review' && onreview}
            <Button size="sm" variant="primary" glyph="play" data-verb="continue" aria-label={`Continue after ${label(s)}`} pending={busy === `review:${s.id}:continue`} pendingLabel="Continuing..." onclick={() => onreview?.(s.id, 'continue')}>Continue</Button>
            <Button size="sm" variant="neutral" glyph="square" data-verb="stop" aria-label={`Stop the chain after ${label(s)}`} pending={busy === `review:${s.id}:stop`} pendingLabel="Stopping..." onclick={() => onreview?.(s.id, 'stop')}>Stop here</Button>
          {/if}
          {#if s.can_undo && onundo}
            <Button size="sm" variant="ghost" glyph="rotate-cw" data-verb="undo" aria-label={`Undo ${label(s)}`} pending={busy === `undo:${s.id}`} pendingLabel="Undoing..." onclick={() => onundo?.(s.id)}>Undo</Button>
          {/if}
        </div>
      </section>
    {/each}
  </div>

  {#if error}<p class="t-secondary err" role="alert" data-chain-error>{error}</p>{/if}
  {#if open && ondecide}
    <footer class="foot">
      <Button variant="primary" glyph="check" data-verb="approve-flow" pending={busy === 'chain:accept'} pendingLabel="Approving..." onclick={() => ondecide?.('accept')}>
        {pendingSteps === chain.steps.length ? 'Approve flow' : `Approve the ${pendingSteps} waiting`}
      </Button>
      <Button variant="neutral" glyph="x" data-verb="deny-all" pending={busy === 'chain:deny'} pendingLabel="Denying..." onclick={() => ondecide?.('deny')}>Deny all</Button>
      <span class="t-caption fnote">Nothing runs until you accept; a denied step skips the steps that need it.</span>
    </footer>
  {/if}
</article>

<style>
  .chain { display: grid; gap: var(--size-4); padding: var(--size-5); border: 1px solid var(--fg); border-radius: var(--radius-md); background: var(--bg-app); box-shadow: 4px 4px 0 var(--card-shadow); min-width: 0; scroll-margin-top: var(--size-16); }
  .chain[data-status="denied"], .chain[data-status="expired"], .chain[data-status="cancelled"] { box-shadow: none; border-style: dashed; }
  .head { display: grid; gap: var(--size-1); }
  .kick { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); margin: 0; color: var(--fg-muted); }
  .auto { padding: 2px 6px; border-radius: var(--radius-pill); box-shadow: inset 0 0 0 1px var(--border-info); color: var(--fg-info-strong); }
  .title { margin: 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); font-weight: 500; letter-spacing: var(--tracking-h2); overflow-wrap: anywhere; }
  .meta { margin: 0; color: var(--fg-muted); }
  .reason { margin: 0; max-width: 72ch; text-wrap: pretty; }

  .flow { display: flex; flex-wrap: wrap; align-items: stretch; gap: var(--size-2) 0; margin: 0; padding: 0; list-style: none; }
  .flow[data-parallel] { display: grid; grid-template-columns: repeat(auto-fill, minmax(180px, 1fr)); gap: var(--size-3); }
  .node { display: grid; align-content: start; gap: 2px; min-width: 150px; max-width: 240px; padding: var(--size-3); border: 1px solid var(--fg); border-radius: var(--radius-md); background: var(--bg-app); }
  .flow[data-parallel] .node { max-width: none; }
  .node[data-struck] { border-style: dashed; color: var(--fg-muted); }
  .node[data-struck] .act { text-decoration: line-through 1px; }
  .node[data-status="done"] { background: var(--bg-subtle); }
  .node[data-status="waiting_review"], .node[data-status="running"], .node[data-status="queued"] { box-shadow: inset 3px 0 0 var(--fg); }
  .n { display: inline-grid; place-items: center; width: 20px; height: 20px; border-radius: var(--radius-pill); background: var(--fg); color: var(--bg-app); }
  .act { font-weight: 500; }
  .tgt { overflow-wrap: anywhere; }
  .st, .dep { color: var(--fg-muted); }
  .link { position: relative; display: flex; align-items: center; justify-content: center; width: 56px; flex: 0 0 56px; }
  .line { position: absolute; left: 0; right: 0; top: calc(50% - 1px); height: 0; border-top: 2px solid var(--fg); transform-origin: left center; }
  .gate { position: relative; width: 14px; height: 14px; background: var(--bg-app); box-shadow: inset 0 0 0 2px var(--fg); rotate: 45deg; }
  .gw { position: absolute; top: calc(50% + 10px); color: var(--fg-muted); }
  @media (width < 700px) {
    .flow:not([data-parallel]) { flex-direction: column; }
    .node { max-width: none; }
    .link { width: auto; height: 32px; flex-basis: 32px; }
    .line { left: calc(50% - 1px); right: auto; top: 0; bottom: 0; height: auto; width: 0; border-top: 0; border-left: 2px solid var(--fg); transform-origin: center top; }
    .gw { top: auto; left: calc(50% + 12px); }
  }
  .pnote, .held { margin: 0; color: var(--fg-muted); }

  .steps { display: grid; gap: var(--size-4); }
  .step { display: grid; gap: var(--size-2); padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); min-width: 0; }
  .sh { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); margin: 0; font-size: var(--text-body); line-height: var(--text-body-lh); font-weight: 500; }
  .why { margin: 0; max-width: 72ch; text-wrap: pretty; }
  .params { display: flex; flex-wrap: wrap; gap: var(--size-1) var(--size-5); margin: 0; }
  .params div { display: grid; gap: 1px; }
  .params dt { color: var(--fg-muted); }
  .params dd { margin: 0; overflow-wrap: anywhere; }
  .disc summary { cursor: pointer; width: fit-content; }
  .disc summary:hover, .disc summary:focus-visible { text-decoration: underline 1px; text-underline-offset: 4px; }
  .ev { display: grid; gap: var(--size-1); margin: var(--size-2) 0 0; padding: 0; list-style: none; }
  .ev li { padding-left: var(--size-2); border-left: 2px solid var(--fg); text-wrap: pretty; }
  .ek { color: var(--fg-muted); text-transform: uppercase; }
  .u { color: inherit; text-decoration: underline 1px; text-underline-offset: 3px; }
  .deny, .result, .outcome { margin: 0; }
  .dl { margin-right: var(--size-1); color: var(--fg-muted); }
  .result { padding-left: var(--size-2); border-left: 2px solid var(--fg); color: var(--fg); }
  .outcome { color: var(--fg-muted); }
  .edit { display: grid; gap: var(--size-2); max-width: 520px; }
  .field { display: grid; gap: 2px; }
  .field textarea, .field input { padding: var(--size-2); border: 1px solid var(--border-strong); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; }
  .verbs { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); }
  .gatebox { display: inline-flex; align-items: center; gap: var(--size-1); cursor: pointer; }
  .err { margin: 0; color: var(--fg-danger-strong); }
  .foot { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); padding-top: var(--size-3); border-top: 1px solid var(--fg); }
  .fnote { color: var(--fg-muted); }

  @media (prefers-reduced-motion: no-preference) {
    .chain[data-moving] .node { animation: lead-node-in 320ms var(--ease-enter) both; animation-delay: calc(min(var(--i), 6) * 140ms); }
    .chain[data-moving] .line { animation: lead-link-draw 220ms var(--ease-enter) both; animation-delay: calc(min(var(--i), 6) * 140ms + 160ms); }
    .chain[data-moving] .gate { animation: lead-gate-in 200ms var(--ease-enter) both; animation-delay: calc(min(var(--i), 6) * 140ms + 300ms); }
  }
  @keyframes -global-lead-node-in { from { opacity: 0; translate: 0 10px; } to { opacity: 1; translate: 0 0; } }
  @keyframes -global-lead-link-draw { from { opacity: 0; scale: 0 1; } to { opacity: 1; scale: 1 1; } }
  @keyframes -global-lead-gate-in { from { opacity: 0; scale: 0.4; } to { opacity: 1; scale: 1; } }
  @keyframes -global-lead-link-drop { from { opacity: 0; scale: 1 0; } to { opacity: 1; scale: 1 1; } }
  @media (prefers-reduced-motion: no-preference) and (width < 700px) {
    .chain[data-moving] .line { animation-name: lead-link-drop; }
  }
</style>
