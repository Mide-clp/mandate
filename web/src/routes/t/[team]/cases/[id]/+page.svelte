<!-- S08 A problem, looked into. The answer first: the fix, its one number against the limit and the one action. Then
     "Why": three plain reasons with their figures. How the agent got there (its note, the claims and the challenger's
     replies, how sure it is) sits under the disclosure "How the agent checked itself", closed. Tabs: Claims and note,
     Who worked on it, Options, Every step. The panel is closed until a claim or an option is chosen. Every number
     opens its fact. Below: where the problem is among the five stages, and what comes next. -->
<script lang="ts">
  import { page } from '$app/state';
  import { api } from '$lib/api';
  import { getTeam } from '$lib/state/team.svelte';
  import { Resource } from '$lib/state/resource.svelte';
  import { useScreen } from '$lib/ui/screen.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Stage from '$lib/ui/Stage.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Fig from '$lib/ui/Fig.svelte';
  import FactText from '$lib/ui/FactText.svelte';
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import Seats from '$lib/ui/Seats.svelte';
  import Help from '$lib/ui/Help.svelte';
  import { num, pct, usd, usd2, hhmm, hms, day, plural, tokens, approvals } from '$lib/format';
  import { plain, problemTitle } from '$lib/words';
  import { fixOf, sends, gets } from '$lib/fix';
  import { STAGES, stageLine, stageOfStation } from '$lib/problems';
  import { ruleName } from '$lib/words';
  import type { Claim, Plan, PlanFull, ProposalDetail, RunFull } from '$lib/types';
  import '$lib/styles/screens/case.css';

  useScreen('case');
  const team = getTeam();
  const id = page.params.id;
  const run = new Resource(() => api<RunFull>(team.path(`runs/${id}`)));
  const r = $derived(run.data);
  const line = $derived(r?.line ?? team.policy?.lines.find((l) => l.number === r?.line_number) ?? null);
  const plan = $derived((r?.plans.find((p) => p.id === r?.chosen_plan_id) ?? null) as PlanFull | null);
  const prop = $derived(team.proposals.find((p) => p.id === r?.proposal_id) ?? null);
  // A carried-out fix: who carried it out and when, and the check after it (the proposal's events).
  let done = $state<ProposalDetail | null>(null);
  $effect(() => {
    const id = prop?.status === 'executed' ? prop.id : null;
    if (id == null) return void (done = null);
    api<ProposalDetail>(team.path(`proposals/${id}`)).then((d) => (done = d), () => (done = null));
  });
  const carried = $derived.by(() => {
    const e = done?.events.find((x) => x.kind === 'executed');
    if (!e) return null;
    const by = String(e.detail?.by ?? ''), who = team.treasury?.members.find((m) => m.address === by)?.label;
    return { at: e.at, who: who && !/^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(who) ? who : 'a signer' };
  });
  const checkedAgain = $derived(done?.events.find((x) => x.kind === 'checked_again')?.at ?? null);
  const closedFixed = $derived(!!carried && !!checkedAgain && line?.reading?.value != null && line.state !== 'breached');
  // bug 13: the executed fix's detail carries the same fix as the list; either gives the route's minimum
  const fix = $derived(fixOf(plan, done ?? prop));
  const sym = $derived(plan?.sell_symbol ?? null);
  const facts = $derived(r?.facts ?? {});
  // The four parts of the agent, named for what they do (review 1: no analysts, roles or challenger).
  const NAMES: Record<string, string> = { market: 'Market checker', token: 'Token checker', challenger: 'Doubter', memo: 'Note writer' };
  const TOOLS: Record<string, string> = { policy_reading: 'Read the rules', vault_holdings: 'Read the treasury', price_history: 'Price history', market_context: 'Prices across the market', coin_insights: 'Coin insights', pool_depth: 'Pool depth', holders: 'Holders', token_safety: 'Mint and freeze', plans: 'The possible sales' };

  // the state of the look, in the prototype's words
  const st = $derived.by(() => {
    if (!r) return 'loading';
    if (r.status === 'queued') return 'queued';
    if (r.status === 'running') return 'running';
    if (r.status === 'waiting') return 'waiting';
    if (r.status === 'held') return 'held';
    if (r.status === 'failed') return 'failed';
    return r.decision === 'propose' ? 'done' : r.decision === 'decline' ? 'declined' : r.decision === 'escalate' ? 'escalated' : 'done';
  });
  const isDone = $derived(['done', 'held', 'declined', 'escalated'].includes(st));
  const limitTxt = $derived(line ? pct(line.threshold, 0) : '');
  const verdict = $derived.by(() => {
    if (run.loading) return ' ';
    if (run.error || !r) return run.error || 'Mandate could not load this problem just now. Try again in a minute.';
    if (closedFixed && line) return `This problem is fixed. ${sym ?? 'The token'} is now ${pct(line.reading?.value)} of your treasury, within your ${limitTxt} limit.`;
    if (carried) return `Your team carried out the fix at ${hhmm(carried.at)} UTC. Mandate checks the rule again within the hour.`;
    return ({
      done: plan ? `The agent suggests selling some ${plan.sell_symbol} to get back within your ${limitTxt} limit.` : plain(r.memo?.headline),
      queued: 'Mandate will look into this next. Nothing for you to do yet.',
      running: 'Mandate is looking into it. Nothing for you to do yet.',
      waiting: 'Mandate needs a member to approve the AI fees before it looks into this.',
      held: "There is no fix. The agent's note used numbers Mandate could not find a source for, so it stopped.",
      declined: 'There is no fix. The agent decided a sale is too risky right now.',
      escalated: 'Mandate could not pick a fix. Your signers need to decide what to do.',
      failed: 'Mandate could not finish looking into it. Nothing was proposed.'
    } as Record<string, string>)[st] ?? '';
  });

  // claims and their fates
  const attackOf = (c: Claim) => r?.attacks.find((a) => a.claim_id === c.id) ?? null;
  const challengerDone = $derived(!!r?.roles.find((x) => x.role === 'challenger' && x.status === 'done'));
  function fate(c: Claim): { kind: '' | 'warn' | 'ok' | 'ink'; icon: 'cross' | 'alert' | 'check' | 'minus' | 'clock'; text: string } {
    const a = attackOf(c);
    const v = (a?.verdict ?? c.status).toLowerCase();
    if (v === 'refuted' || v === 'dropped' || v === 'thrown_out') return { kind: '', icon: 'cross', text: 'Thrown out' };
    if (v === 'weakened') return { kind: 'warn', icon: 'alert', text: 'Doubted' };
    if (a || v === 'stands') return { kind: 'ok', icon: 'check', text: 'Stands' };
    return challengerDone || isDone ? { kind: 'ink', icon: 'minus', text: 'Not tested by the Doubter' } : { kind: 'ink', icon: 'clock', text: 'Not tested yet' };
  }
  const claims = $derived(r?.claims ?? []);
  const weak = $derived(claims.filter((c) => fate(c).text === 'Doubted').length);
  const thrown = $derived(claims.filter((c) => fate(c).text === 'Thrown out').length);
  let showDropped = $state(true);
  let chk = $state(false);
  let tab = $state('memo');
  let selClaim = $state<number | null>(null);
  let selPlan = $state<number | null>(null);
  let openStep = $state<Set<number>>(new Set());
  let width = $state(800);
  const claimP = $derived(claims.find((c) => c.id === selClaim) ?? null);
  const planP = $derived((r?.plans.find((p) => p.id === selPlan) ?? null) as PlanFull | null);

  // The sales weighed by what they are, never by letter (HANDOFF, Product review 1): the sale down to the limit,
  // the largest one the agent's limits allow, half of that, and doing nothing.
  function planName(p: Plan & { name?: string }): string {
    // The core's name where it agrees with the design; "Full sale" gives way to the designer's words for that sale.
    if (p.name === 'Largest sale allowed') return 'The largest sale your limits allow';
    if (p.name === 'Half of that') return 'Half the largest sale';
    if (p.name === 'Full sale') return p.restores_line ? 'Sell just enough to reach the limit' : 'Sell as much as it takes';
    const ps = r?.plans ?? [], i = ps.findIndex((x) => x.id === p.id);
    if (i <= 0) return p.restores_line ? 'Sell just enough to reach the limit' : 'Sell as much as it takes';
    if (i === ps.length - 1 && Math.abs(p.sell_usd * 2 - ps[i - 1].sell_usd) < 1) return 'Half the largest sale';
    return 'The largest sale your limits allow';
  }

  // the depth figure behind the sale, when the plan cites one
  const depthFact = $derived(plan?.fact_ids?.map((i) => facts[String(i)]).find((f) => f && /depth|liquidity|reserve/i.test(f.label)) ?? null);
  // The reading that opened the problem: the latest stored reading of the rule the run cites (the hourly check now
  // may read differently once the fix is carried out).
  const shareFact = $derived.by(() => {
    const cur = line?.reading?.fact ?? null;
    const label = cur?.label ?? team.policy?.lines.find((l) => l.line_id === line?.line_id)?.reading?.fact?.label;
    const same = label && r ? Object.values(r.facts ?? {}).filter((f) => f && f.label === label && f.unit === line?.unit && f.value != null).sort((x, y) => y.id - x.id) : [];
    return carried ? (same[0] ?? cur) : (cur ?? same[0] ?? null);
  });
  const thenV = $derived(shareFact?.value ?? line?.reading?.value ?? null);

  // Now, After and the limit on one scale
  const band = $derived.by(() => {
    if (!line || thenV == null) return null;
    const max = Math.max(line.gauge.max, thenV, plan?.reading_after ?? 0) || 1;
    const W = 300, x = (v: number) => 8 + (v / max) * (W - 16);
    const after = plan?.reading_after ?? null;
    return { W, x, now: thenV, after: plan?.reading_after ?? null, lim: line.threshold, max, nearLim: after != null && Math.abs(x(line.threshold) - x(after)) < 70 };
  });
  // the five stages
  const stage = $derived(r?.lifecycle ? stageOfStation(r.lifecycle.current) : 2);
  const stopped = $derived(['held', 'declined', 'escalated', 'failed'].includes(st));
  const need = $derived(prop ? Math.max(0, prop.threshold - prop.approvals) : 0);
  const filed = $derived(prop?.status === 'filed' || prop?.status === 'approved');
  const panelKey = $derived(claimP ? 'c' + claimP.id : planP ? 'p' + planP.id : null);
  const roleSteps = (role: string) => (r?.steps_live ?? []).filter((s) => s.role === role);
  let trkW = $state(400);
  const TW = $derived(Math.max(200, trkW));
  const gap = $derived((TW - 16) / 4);
  function toggleStep(i: number) {
    const n = new Set(openStep);
    if (n.has(i)) n.delete(i);
    else n.add(i);
    openStep = n;
  }
</script>

<Screen title={line ? `Problem · ${problemTitle(line, sym)}` : 'Problem'} {verdict} {panelKey} panelTitle={claimP ? `Finding ${claims.indexOf(claimP) + 1}` : planP ? planName(planP) : ''} panel={panelKey ? panelBody : undefined} onclose={() => { selClaim = null; selPlan = null; }}>
  {#if run.loading}<section class="stage"><div class="stage-body"><Loading rows={6} label="Loading the problem" /></div></section>
  {:else if r}
    <section class="ans sheet" aria-label="The answer">
      <div class="ans-l">
        {#if st === 'done' && fix}
          <div class="lab">The fix<Help label="The fix" /></div><div class="big">{tokens(fix.sellAmount)} {fix.sell}</div><p class="ans-t">{fix.kind === 'swap' ? `${sends(fix)} ${gets(fix)}.` : `${sends(fix)} to the trading account, to be sold there.`}{#if !fix.restores && fix.steps > 1}{` The first of ${fix.steps} steps.`}{/if}</p>
        {:else if st === 'running' || st === 'queued'}<div class="lab">{st === 'running' ? 'Looking into it' : 'Looked into next'}</div><p class="ans-t">Mandate is looking at {sym ? `${sym}'s` : "the token's"} price, how easily it can be sold and who holds it. It also tests whether doing nothing would be better. You get a message when there is a fix to sign.</p>
        {:else if st === 'waiting'}<div class="lab">Waiting for your go-ahead</div><p class="ans-t">{plain(r.sentence)}</p>
        {:else if st === 'failed'}<div class="lab">Spent</div><div class="big">{usd2(r.cost_usd)}</div><p class="ans-t">{plain(r.error ?? r.sentence)}</p>
        {:else}<div class="lab">{st === 'escalated' ? 'For a person' : 'No fix'}</div><p class="ans-t">{plain(r.memo?.headline ?? r.sentence)}</p>{/if}
      </div>
      {#if st === 'done' && band}
        <div class="ans-m">
          <svg viewBox="0 0 {band.W} 60" width={band.W} height="60" role="img" aria-label="{sym ?? 'The token'} is {pct(band.now)} of the treasury now{band.after != null ? ` and would be ${pct(band.after)} after the sale` : ''}. Your limit is {limitTxt}.">
            <rect x="8" y="21" width={(band.x(band.max) - 8).toFixed(1)} height="10" rx="5" class="z-br" /><rect x="8" y="21" width={(band.x(band.lim) - 8).toFixed(1)} height="10" rx="5" class="z-ok" />
            {#if band.after != null}<rect x={band.x(Math.min(band.after, band.now)).toFixed(1)} y="24.5" width={Math.abs(band.x(band.now) - band.x(band.after)).toFixed(1)} height="3" rx="1.5" class="i-e" />{/if}
            <line x1={Math.round(band.x(band.lim)) + 0.5} y1="14" x2={Math.round(band.x(band.lim)) + 0.5} y2="38" class="l-s" stroke-dasharray="3 3" />
            <circle cx={band.x(band.now).toFixed(1)} cy="26" r="7" class="i-b" />{#if band.after != null}<circle cx={band.x(band.after).toFixed(1)} cy="26" r="7" class={band.after > band.lim ? 'i-w' : 'i-a'} />{/if}
            <text x={band.x(band.now)} y="10" class="tm ts" text-anchor="middle">{carried ? 'Before the fix' : 'Now'} {pct(band.now)}</text>
            {#if band.after != null && !band.nearLim}{@const close = Math.abs(band.x(band.now) - band.x(band.after)) < 80}<text x={close ? band.x(band.after) + 10 : band.x(band.after) - 4} y={close ? 55 : 10} class="tm ta" text-anchor={close ? 'start' : 'end'}>After {pct(band.after)}</text>{/if}
            <text x={band.x(band.lim)} y="55" class="tm" text-anchor="middle">{band.nearLim && band.after != null ? `Your limit ${limitTxt} · after ${pct(band.after)}` : `Your limit ${limitTxt}`}</text>
          </svg>
        </div>
      {/if}
      <div class="ans-r">
        {#if st === 'done' && r.proposal_id}
          <a class="btn lg" href="/t/{team.id}/cases/{r.id}/proposal">{filed ? 'See the fix to sign' : 'See the fix'}<Icon name="right" /></a>
          {#if filed && prop}<p class="sigl"><Seats signed={prop.approvals} need={prop.threshold} /><span>{approvals(prop.approvals, team.treasury?.signers ?? 0, prop.threshold, prop.approvals >= prop.threshold)}</span></p>
          {:else if carried}<p class="sigl"><span>{carried.who === 'a signer' ? 'A signer' : carried.who} carried it out at {hhmm(carried.at)} UTC.</span></p>
          {:else if prop}<p class="sigl"><span>{plain(prop.sentence)}</span></p>{/if}
        {:else if st !== 'running' && st !== 'queued' && st !== 'waiting'}<button class="btn" onclick={() => { chk = true; document.getElementById('why')?.scrollIntoView({ block: 'start' }); }}>Read the note<Icon name="down" /></button>{/if}
      </div>
    </section>

    <div class="why-h" id="why"><h2>Why<Help label="Why" /></h2>
      {#if st === 'done' && line && plan}
        <ul class="reasons">
          <li><b>{plan.sell_symbol} {carried ? 'was' : 'is'} {#if shareFact}<Fig id={shareFact.id} text={pct(thenV)} />{:else}{pct(thenV)}{/if} of your treasury.</b> Your limit is {limitTxt}.{line.consecutive_checks > 1 ? ` ${plan.sell_symbol} ${carried ? 'was' : 'has been'} over it on ${line.consecutive_checks} checks in a row.` : ''}</li>
          {#if plan.pool_share != null}<li><b>You can sell this much without hurting the price.</b> The sale is {pct(plan.pool_share)} of the biggest market for {plan.sell_symbol}{#if depthFact}, which holds <Fig id={depthFact.id} text={depthFact.display} />{/if}.{plan.price_impact_pct != null ? ` It would push the price down about ${pct(plan.price_impact_pct / 100)}.` : ''}</li>{/if}
          <li><b>Selling {tokens(plan.sell_amount)} {plan.sell_symbol} brings it to {pct(plan.reading_after)}.</b> {plan.restores_line ? 'That is within your limit.' : `That is still over your limit. This is step ${plan.step ?? 1} of ${plan.steps}, and Mandate proposes one step at a time.`}</li>
        </ul>
      {:else}<p>{isDone ? "The agent's note below says why there is no fix." : 'There are no reasons yet. They appear here when Mandate has finished looking into it.'}</p>{/if}
    </div>

    <Stage tabs={[{ id: 'memo', label: 'What the agent found' }, { id: 'team', label: 'Who checked it' }, ...(isDone || st === 'failed' ? [{ id: 'plans', label: 'Sales it compared' }] : []), { id: 'steps', label: 'Every step' }]} bind:tab tools={[{ id: 'drop', label: 'Show findings thrown out', key: 'D', icon: 'eye', show: thrown > 0, pressed: showDropped, onclick: () => (showDropped = !showDropped) }]} ontab={() => { selClaim = null; selPlan = null; }} label="The problem" foot="{line?.checked_at ? `Checked ${hhmm(line.checked_at)} · ` : ''}Times are UTC · Data by CoinGecko API">
      <div bind:clientWidth={width}>
        {#if tab === 'memo'}
          {#if isDone}
            <details class="checked" bind:open={chk}><summary><Icon name="down" />How the agent checked its own work <span class="faint">{st === 'done' ? 'Its note and ' : ''}{plural(claims.length, 'finding', 'findings')}. {weak} {weak === 1 ? 'was' : 'were'} doubted and {thrown} thrown out.</span></summary>
              {@render note()}{@render hearing()}
            </details>
          {:else}{@render hearing()}{/if}
        {:else if tab === 'team'}
          <div class="tray">
            {#each r.roles as x (x.role)}
              <div class="kc"><span class="ic"><Icon name={x.role === 'challenger' ? 'alert' : x.role === 'memo' ? 'pen' : 'robot'} /></span><div class="lab">{NAMES[x.role] ?? x.label}</div><div class="kv2">{usd2(x.cost_usd)}</div>
                <p>{x.status === 'done' ? (x.role === 'memo' ? 'Wrote the note, using only findings that were not thrown out.' : x.role === 'challenger' ? 'Tried to knock down every finding.' : plural(claims.filter((c) => c.role === x.role).length, 'finding', 'findings') + '.') : x.status === 'failed' ? 'Did not finish.' : x.status === 'running' ? 'Working.' : 'Not started.'}</p>
                <div class="chips"><StatusPill text={x.status === 'done' ? 'Done' : x.status === 'failed' ? 'Did not finish' : x.status === 'running' ? 'Working' : 'Not started'} kind={x.status === 'done' ? 'ok' : x.status === 'failed' ? 'warn' : 'ink'} help={false} />{#if x.status === 'done' || x.status === 'failed'}<span class="faint">{plural(Math.round(x.wall_seconds), 'second', 'seconds')}</span>{/if}</div></div>
            {/each}
          </div>
          <p class="note-s">The agent has four parts. None of them can sign or move money. AI fees so far: {usd2(r.cost_usd)}.</p>
        {:else if tab === 'plans'}
          <div class="opt-h"><span>Choice<Help label="Choice" /></span><span>What it sells</span><span>{sym ?? 'Token'} after the sale</span></div>
          <div class="opts">
            {#each r.plans as p (p.id)}
              {@const pp = p as PlanFull}
              <div class="opt pick" role="button" tabindex="0" aria-pressed={selPlan === p.id} onclick={() => (selPlan = selPlan === p.id ? null : p.id)} onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (selPlan = selPlan === p.id ? null : p.id, e.preventDefault())}>
                <div class="om"><div class="on"><b>{planName(p)}</b>Sell {tokens(p.sell_amount)} {p.sell_symbol}</div><StatusPill text={p.id === r.chosen_plan_id ? 'Chosen' : 'Not chosen'} kind={p.id === r.chosen_plan_id ? 'ok' : 'ink'} icon={p.id === r.chosen_plan_id ? 'check' : 'minus'} help={false} />{#if !p.within_caps && pp.refused_reason}<p>{plain(pp.refused_reason)}</p>{/if}</div>
                <div class="oc"><p>Sells <b>{usd(p.sell_usd)}</b> of {p.sell_symbol}.{pp.price_impact_pct != null ? ` The sale itself would push ${p.sell_symbol}'s price down about ${pct(pp.price_impact_pct / 100)}.` : ''}</p></div>
                <div class="oc"><p><b>{pct(p.reading_after)}</b>{line && p.reading_after > line.threshold ? ', still over your limit' : ', within your limit'}</p></div>
              </div>
            {/each}
          </div>
          <div class="opt"><div class="om"><div class="on"><b>Do nothing</b>Sell nothing</div><StatusPill text={r.decision === 'decline' ? 'Chosen' : 'Not chosen'} kind={r.decision === 'decline' ? 'ok' : 'ink'} icon={r.decision === 'decline' ? 'check' : 'minus'} help={false} /></div>
              <div class="oc"><p>"{line ? ruleName(line) : 'The rule'}" stays broken. Mandate later compares every fix with this choice.</p></div>
              <div class="oc"><p><b>{line?.reading?.value != null ? pct(line.reading.value) : ''}</b>, still over your limit</p></div></div>
          <p class="note-s">Mandate works out these sales from prices and how much can be sold. The agent may pick one or propose nothing. It cannot change the amounts.</p>
        {:else}
          <div class="steps">
            {#each ['market', 'token', 'challenger', 'memo'] as role (role)}
              {@const ss = roleSteps(role)}
              {@const ro = r.roles.find((x) => x.role === role)}
              <div class="sg"><div class="sgh"><b>{NAMES[role]}</b><span>{plural(ss.length, 'step', 'steps')}{ro && ss.length ? ` · ${plural(Math.round(ro.wall_seconds), 'second', 'seconds')} · ${usd2(ro.cost_usd)}` : ''}</span></div>
                {#if ss.length}
                  {#each ss as s (s.id)}
                    <div class="srow pick" tabindex="0" role="button" aria-expanded={openStep.has(s.id)} onclick={() => toggleStep(s.id)} onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (toggleStep(s.id), e.preventDefault())}>
                      <span class="t">{hms(s.started_at)}</span><span class="d">{TOOLS[s.tool] ?? s.tool.replace(/_/g, ' ')}{#if !s.ok} <StatusPill text={s.refused_reason ? 'Refused' : 'No answer'} kind="warn" help={false} />{/if}</span><span class="r">{(s.ms / 1000).toFixed(1)} seconds</span><span class="r"></span><span class="cv"><Icon name={openStep.has(s.id) ? 'up' : 'down'} /></span>
                    </div>
                    {#if openStep.has(s.id)}<div class="sx"><p>{plain(s.refused_reason ?? s.result_excerpt ?? 'Mandate has no record of the answer.')}</p></div>{/if}
                  {/each}
                {:else}<div class="srow"><span class="t"></span><span class="d faint">{ro?.status === 'failed' ? 'Did not finish.' : 'Not started.'}</span></div>{/if}
              </div>
            {/each}
          </div>
          <p class="note-s">Select a step to see what the agent looked at.</p>
        {/if}
      </div>
    </Stage>

    <div class="below"><div class="below-case">
      <section class="sheet" aria-label="Where this problem is"><div class="bar"><span>Where this problem is<Help label="Where this problem is" /></span>{#if line?.since}<span class="mono">Found {day(line.since)}</span>{/if}</div><div class="pad"><div bind:clientWidth={trkW}>
        <svg viewBox="0 0 {TW} 44" width={TW} height="44" role="img" aria-label="Stages: {STAGES.join(', ')}. This problem is at: {STAGES[stage - 1]}" style="max-width:100%">
          <rect x="8" y="10" width={TW - 16} height="4" rx="2" class="z-st" /><rect x="8" y="10" width={(stage - 1) * gap} height="4" rx="2" class="i-a" />
          {#each STAGES as t, i (i)}
            {@const k = i + 1}
            <circle cx={8 + i * gap} cy="12" r={k === stage ? 7 : 5} class={k === stage ? (filed ? 'i-p breathe' : stopped ? (st === 'failed' ? 'i-b' : 'i-w') : 'i-a') : k < stage ? 'i-a' : 'z-fd'} style={k > stage ? 'stroke:var(--rule)' : ''} />
            {#if TW >= 480 || k === stage}<text x={8 + i * gap} y="38" class="tm{k === stage ? ' tb' : ''}" text-anchor={i === 0 ? 'start' : i === 4 ? 'end' : 'middle'} style={k > stage ? 'fill:var(--ink-faint)' : ''}>{t}</text>{/if}
          {/each}
        </svg>
        <div class="trk-l"><span>{stageLine(stage)}{stopped ? ', stopped here' : ''}</span>{#if filed && need}<StatusPill text="Waiting for {need} more signature{need === 1 ? '' : 's'}" kind="pen" icon="pen" />{:else if prop?.status === 'not_filed'}<StatusPill text="Not proposed" kind="ink" icon="minus" help={false} />{/if}</div>
      </div></div></section>
      <section class="sheet" aria-label="Next"><div class="bar"><span>Next<Help label="Next" /></span></div><div class="pad" style="display:grid;gap:12px">
        {#if filed}<p class="muted">The fix needs {need} more signature{need === 1 ? '' : 's'}. Your signers approve or reject it in Squads, never in Mandate.</p><div><a class="btn alt" href="/t/{team.id}/cases/{r.id}/proposal">See the fix to sign</a></div>
        {:else if prop?.status === 'not_filed'}<p class="muted">Mandate worked out a fix but did not put it in Squads. {plain(prop.sentence)} Nothing was signed or sold.</p><div><a class="btn alt" href="/t/{team.id}/cases">All problems</a></div>
        {:else if carried}<p class="muted">{carried.who === 'a signer' ? 'A signer' : carried.who} carried out the fix at {hhmm(carried.at)} UTC.{closedFixed ? ` At the next check ${sym ?? 'the token'} was ${pct(line?.reading?.value)}, within your limit, so this problem is closed.` : ' Mandate checks the rule again within the hour.'}</p><div><a class="btn alt" href="/t/{team.id}/cases">All problems</a></div>
        {:else}<p class="muted">{plain(r.sentence)}</p><div><a class="btn alt" href="/t/{team.id}/cases">All problems</a></div>{/if}
      </div></section>
    </div></div>
  {/if}
</Screen>

{#snippet note()}
  {#if r?.memo}
    <div class="memo"><div class="memo-h"><h3>The agent's note<Help label="The agent's note" /></h3><span>Written {r.finished_at ? `at ${hhmm(r.finished_at)} UTC, ` : ''}using only the findings that were not thrown out</span></div>
      <div class="memo-g">{#each r.memo.paragraphs as p, i (i)}<div class="para"><span class="pn">{i + 1}</span><div><h3>{p.heading}</h3><p><FactText text={p.text} {facts} /></p></div></div>{/each}</div>
      {#if r.number_check}
        {#if r.number_check.ok}<div class="ncheck"><StatusPill text="Numbers checked" kind="ok" icon="check" /><span>Mandate checked all {r.number_check.checked} numbers in this note against their sources. They all match.</span></div>
        {:else}<div class="ncheck bad"><StatusPill text="Numbers without a source" icon="cross" help={false} /><div><b>{r.number_check.unsourced.length} numbers in the note have no source.</b> The agent stopped and proposed nothing.<ul>{#each r.number_check.unsourced as u (u)}<li>"{u}" has no source.</li>{/each}</ul></div></div>{/if}
      {/if}
      {#if r.memo.gaps?.length}<p class="note-s">{r.memo.gaps.map((g) => plain(g)).join(' ')}</p>{/if}
    </div>
  {/if}
{/snippet}

{#snippet hearing()}
  {@const scored = r?.score_total != null}
  <div class="sure" role="img" aria-label={scored ? `How sure the agent is: ${Math.round(r?.score_total ?? 0)} out of 100.` : 'Not known yet'}>
    <div><div class="lab">How sure the agent is<Help label="How sure the agent is" /></div><div class="sv">{#if scored}{Math.round(r?.score_total ?? 0)}<small> out of 100</small>{:else}<small>Not known yet</small>{/if}</div></div>
    <div class="sb"><svg viewBox="0 0 260 12" width="260" height="12" aria-hidden="true"><rect x="0" y="1" width="260" height="10" rx="5" class="z-st" />{#if scored}<rect x="0" y="1" width={(Math.min(100, r?.score_total ?? 0) / 100) * 260} height="10" rx="5" class="i-a" />{/if}</svg>
      <p>{scored ? `${weak} ${weak === 1 ? 'finding was' : 'findings were'} doubted and ${thrown} thrown out.${challengerDone ? '' : ' The Doubter did not finish, so no finding was tested.'}` : 'Shown once the Doubter has tested every finding.'}</p></div>
  </div>
  <div class="claims">
    {#each ['market', 'token'] as role (role)}
      {@const l = claims.filter((c) => c.role === role && (showDropped || fate(c).text !== 'Thrown out'))}
      {#if l.length}
        <div class="grp">{NAMES[role]} <span>{plural(l.length, 'finding', 'findings')}</span></div>
        {#each l as c (c.id)}
          {@const f = fate(c)}
          {@const a = attackOf(c)}
          <div class="cl pick" class:drop={f.text === 'Thrown out'} role="button" tabindex="0" aria-pressed={selClaim === c.id} aria-label="Finding {claims.indexOf(c) + 1}, {NAMES[c.role]?.toLowerCase()}. {f.text}" onclick={(e) => !(e.target as Element).closest('.fig') && (selClaim = selClaim === c.id ? null : c.id)} onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && !(e.target as Element).closest('.fig') && (selClaim = selClaim === c.id ? null : c.id, e.preventDefault())}>
            <span class="n">{claims.indexOf(c) + 1}</span><div class="tx"><p class="ct"><FactText text={c.text} {facts} /></p>{#if a}<p class="rep"><span>The Doubter:</span> <FactText text={a.reason} {facts} /></p>{/if}</div><span class="fg"></span><span class="pl"><StatusPill text={f.text} kind={f.kind} icon={f.icon} help={false} /></span>
          </div>
        {/each}
      {/if}
    {/each}
    {#if !claims.length}<p class="muted">{st === 'running' ? 'The findings are still being written.' : st === 'queued' ? 'No findings yet. Mandate has not started.' : 'No findings were written.'}</p>{/if}
  </div>
{/snippet}

{#snippet panelBody()}
  {#if claimP}
    {@const f = fate(claimP)}
    {@const a = attackOf(claimP)}
    <div><div class="lab">{NAMES[claimP.role] ?? 'The agent'}</div><p class="say" style="font-size:17px;line-height:1.4;margin-top:4px;{f.text === 'Thrown out' ? 'text-decoration:line-through;text-decoration-color:var(--stamp)' : ''}"><FactText text={claimP.text} {facts} /></p></div>
    <div><StatusPill text={f.text} kind={f.kind} icon={f.icon} /></div>
    {#if a}<div class="pq"><div class="lab">What the Doubter said</div><p><FactText text={a.reason} {facts} /></p></div>{/if}
    <div><div class="lab">Numbers under it</div>
      {#if claimP.fact_ids.length}<dl class="kv" style="margin-top:4px">{#each claimP.fact_ids as fid (fid)}<dt>{facts[String(fid)]?.label ?? 'A number Mandate kept'}</dt><dd><Fig id={fid} text={facts[String(fid)]?.display ?? 'Open'} /></dd>{/each}</dl>
      {:else}<p class="muted" style="margin-top:4px">None. No number Mandate kept supports it.</p>{/if}</div>
    <button class="btn alt sm" onclick={() => (selClaim = null)}><Icon name="left" />Back</button>
  {:else if planP}
    <p class="say">{plain(planP.sentence).replace(/ in pool [1-9A-HJ-NP-Za-km-z]{32,44}/, ' in its biggest market')}</p>
    <dl class="kv"><dt>Sells</dt><dd>{tokens(planP.sell_amount)} {planP.sell_symbol} ({usd(planP.sell_usd)})</dd>{#if planP.pool_share != null}<dt>Share of the biggest market for {planP.sell_symbol}</dt><dd>{pct(planP.pool_share)}</dd>{/if}{#if planP.price_impact_pct != null}<dt>Pushes the price down about</dt><dd>{pct(planP.price_impact_pct / 100)}</dd>{/if}{#if planP.volume_share != null}<dt>Share of a day's trading</dt><dd>{pct(planP.volume_share)}</dd>{/if}<dt>{planP.sell_symbol} share after</dt><dd>{pct(planP.reading_after)} (limit {limitTxt})</dd></dl>
  {/if}
{/snippet}
