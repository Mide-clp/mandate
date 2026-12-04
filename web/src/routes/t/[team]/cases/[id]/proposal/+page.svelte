<!-- S09 Fix to sign. Answer first: what the treasury sells for what, and "Open in Squads to approve or reject". The stage is the
     fix: You sell, You get at least, Signatures; the four safety checks as punched holes with one line that opens
     them; the token's share now and after against your limit; if nobody signs; when it expires; and the signature
     row. The agent is out of that row: "Proposed by the agent at 13:21. The agent can never sign." sits above it,
     once. An unsigned slot is a dashed "Not yet signed" box. A swap ("Sell 3,790,000 ORBT for at least 153,960
     USDC") is the design; a transfer to the trading account is the fallback when no route fits. Driven by the
     proposal's fix when the API gives one, otherwise by the chosen plan. -->
<script lang="ts">
  import { page } from '$app/state';
  import { api } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { getTeam } from '$lib/state/team.svelte';
  import { Resource } from '$lib/state/resource.svelte';
  import { useScreen } from '$lib/ui/screen.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Stage from '$lib/ui/Stage.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Fig from '$lib/ui/Fig.svelte';
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import Seats from '$lib/ui/Seats.svelte';
  import Signature from '$lib/ui/Signature.svelte';
  import Help from '$lib/ui/Help.svelte';
  import type { Tool } from '$lib/ui/Rail.svelte';
  import { num, pct, usd, usd2, hhmm, day, short, sig3, tokens, approvals, CARRY_OUT } from '$lib/format';
  import { plain, problemTitle } from '$lib/words';
  import { fixOf, sends, gets } from '$lib/fix';
  import type { GuardCheck, ProposalDetail, RunFull } from '$lib/types';
  import '$lib/styles/screens/proposal.css';

  useScreen('proposal');
  const team = getTeam();
  const runId = page.params.id;
  const run = new Resource(() => api<RunFull>(team.path(`runs/${runId}`)));
  const propId = $derived(run.data?.proposal_id ?? null);
  let prop = $state<ProposalDetail | null>(null);
  let propErr = $state('');
  $effect(() => {
    const id = propId;
    if (id == null) return;
    api<ProposalDetail>(team.path(`proposals/${id}`)).then((p) => (prop = p), (e) => (propErr = String(e?.message ?? e)));
  });
  const r = $derived(run.data);
  const line = $derived(r?.line ?? null);
  const plan = $derived(prop?.plan ?? (r?.plans.find((p) => p.id === r?.chosen_plan_id) as ProposalDetail['plan']) ?? null);
  const fix = $derived(fixOf(plan, prop));
  const loading = $derived(run.loading || (propId != null && !prop && !propErr));
  const status = $derived(prop?.status ?? null);
  const filedAt = $derived(prop?.events.find((e) => e.kind === 'filed')?.at ?? null);
  const filed = $derived(status === 'filed' || status === 'approved' || status === 'executed' || status === 'rejected' || status === 'expired');
  const open = $derived(status === 'filed' || status === 'approved');
  const need = $derived(prop?.threshold ?? team.treasury?.threshold ?? 2);
  const signed = $derived(Math.min(prop?.approvals ?? 0, need));
  const voters = $derived(team.treasury?.signers ?? 0);
  const limitTxt = $derived(line ? pct(line.threshold, 0) : '');
  const facts = $derived(prop?.facts ?? r?.facts ?? {});
  // Once the fix is carried out the hourly check reads the share after it; the chart keeps the reading the fix was
  // sized from (the latest stored reading of the same figure in the run).
  const carriedEv = $derived(prop?.events.find((e) => e.kind === 'executed') ?? null);
  const nameOf = (addr: unknown) => { const l = team.treasury?.members.find((m) => m.address === addr)?.label; return l && !/^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(l) ? l : null; };
  const carriedBy = $derived(carriedEv ? nameOf(carriedEv.detail?.by) : null);
  // who signed, in order (proposal events of kind signed, detail {member, n, of})
  const signers = $derived((prop?.events ?? []).filter((e) => e.kind === 'signed').sort((a, b) => Number(a.detail?.n ?? 0) - Number(b.detail?.n ?? 0)).map((e) => ({ name: nameOf(e.detail?.member), address: e.detail?.member ? short(String(e.detail.member)) : '', at: e.at })));
  const shareFact = $derived.by(() => {
    const cur = line?.reading?.fact ?? null;
    const label = cur?.label ?? team.policy?.lines.find((l) => l.line_id === line?.line_id)?.reading?.fact?.label;
    const same = label && r ? Object.values(r.facts ?? {}).filter((f) => f && f.label === label && f.unit === line?.unit && f.value != null).sort((x, y) => y.id - x.id) : [];
    return carriedEv ? (same[0] ?? cur) : (cur ?? same[0] ?? null);
  });
  const beforeV = $derived(shareFact?.value ?? line?.reading?.value ?? null);
  const fixLine = $derived(fix ? (fix.sentence ? plain(fix.sentence) : `${sends(fix)} ${gets(fix)}`) + '.' : '');
  const squadsUrl = $derived((prop?.squads as { squads_url?: string | null } | undefined)?.squads_url ?? null);

  // the four safety checks, named as the design names them where the meaning is the same
  // named for what each proves (core/internal/guard: 1 the message moves only this, 2 the trial run, 3 the two prices, 4 nothing beside it)
  const CHECK_NAME: Record<string, string> = { inner_inspection: 'The sale does only what it says', simulation: 'The sale was tried out first', price_check: 'The two prices agree', outer_inspection: 'Nothing extra was added' };
  const checks = $derived(prop?.checks ?? []);
  const hole = (c: GuardCheck) => (c.ok === true ? 'done' : c.ok === false ? 'fail' : '');
  const failed = $derived(checks.find((c) => c.ok === false) ?? null);
  const allPassed = $derived(checks.length > 0 && checks.every((c) => c.ok === true));

  const v = $derived.by((): [string, string] => {
    if (loading) return [' ', ''];
    if (run.error || !r) return [run.error || 'Mandate could not load this fix just now. Try again in a minute.', ''];
    if (!fix) return ['There is no fix yet. Mandate is still looking into this problem, and there is nothing for you to do.', ''];
    switch (status) {
      case 'filed': return [fixLine, approvals(signed, voters, need, false)];
      case 'approved': return [`Approved: ${fixLine.charAt(0).toLowerCase()}${fixLine.slice(1)}`, `${approvals(signed, voters, need, true)} ${CARRY_OUT}`];
      case 'executed': return [`Your team sold ${tokens(fix.sellAmount)} ${fix.sell}. ${fix.sell} is ${fix.restores ? `back within your ${limitTxt} limit` : `closer to your ${limitTxt} limit but still over it`}.`, carriedEv ? `${carriedBy ?? 'A signer'} carried it out at ${hhmm(carriedEv.at)} UTC, after ${signed} signers approved.` : plain(prop?.sentence)];
      case 'rejected': return ['Your signers rejected this fix. Nothing was sold.', plain(prop?.sentence)];
      case 'expired': return ['Nobody signed this fix in time, so it expired. Nothing was sold.', plain(prop?.sentence)];
      case 'guard_failed': return ['Mandate did not propose this fix, because a safety check failed. Nothing was sold.', failed ? plain(failed.sentence) : plain(prop?.sentence)];
      case 'not_filed': return [`Not proposed: ${(plain(prop?.not_filed_reason) || 'Mandate worked out this fix but did not propose it.').replace(/^./, (c) => c.toLowerCase())}`, `Mandate worked out this fix: ${fixLine.charAt(0).toLowerCase()}${fixLine.slice(1).replace(/\.$/, '')}. It was never put in Squads, so nothing was signed or sold.`];
      case 'cancelled': return ['Cancelled before it was proposed.', plain(prop?.sentence)];
      default: return [fixLine, plain(prop?.sentence ?? r.sentence)];
    }
  });

  let tab = $state('slip');
  let check = $state(0);
  const aboutTitle = $derived(['not_filed', 'cancelled', 'guard_failed'].includes(status ?? '') ? 'What the fix would have done' : ['executed', 'rejected', 'expired'].includes(status ?? '') ? 'What the fix asked for' : 'Before you approve or reject');
  let width = $state(800);
  const W = $derived(Math.max(240, Math.min(780, width)));
  const baw = $derived(Math.max(140, W - (width >= 700 ? 140 : 108)));
  // the panel: one safety check, or "Before you approve or reject" (HANDOFF, Product review 1); closed until chosen
  let about = $state(false);
  const panelKey = $derived(check ? 'c' + check : about ? 'about' : null);
  const tools = $derived<Tool[]>([
    { id: 'about', label: aboutTitle, key: 'B', icon: 'look', show: !!fix, pressed: about && !check, onclick: () => { check = 0; about = !about; } },
    { id: 'checks', label: 'Safety checks', key: 'G', icon: 'check', show: true, pressed: tab === 'checks', onclick: () => (tab = tab === 'checks' ? 'slip' : 'checks') },
    { id: 'squads', label: 'Open in Squads', key: 'O', icon: 'out', show: !!squadsUrl, onclick: () => squadsUrl && window.open(squadsUrl, '_blank', 'noopener') }
  ]);
  function onkey(e: KeyboardEvent) {
    if ((e.key === 'j' || e.key === 'k') && checks.length) {
      check = Math.max(1, Math.min(checks.length, (check || (e.key === 'j' ? 0 : checks.length + 1)) + (e.key === 'j' ? 1 : -1)));
      return true;
    }
  }
  const who = (actor: string) => (actor === 'agent' ? 'The agent' : actor === 'system' || actor === 'code' ? 'Mandate' : actor === 'operator' ? 'The operator' : 'A member');
  // Now and After against the limit, on one scale
  const scale = $derived(Math.max(line?.gauge.max ?? 1, beforeV ?? 0));
  const bx = (val: number) => (Math.min(val, scale) / scale) * baw;
</script>

<Screen title={line ? `Fix to sign · ${problemTitle(line, fix?.sell)}` : 'Fix to sign'} verdict={v[0]} sub={v[1]} {panelKey} panelTitle={check ? `Safety check ${check} of ${checks.length}` : aboutTitle} panel={panelKey ? panelBody : undefined} onclose={() => { check = 0; about = false; }}>
  {#snippet acts()}
    {#if open && fix}
      {#if !app.signedIn}<button class="btn" onclick={() => app.openSignIn()}><Icon name="wallet" />Sign in to do this for your team</button>
      {:else if squadsUrl}<a class="btn pen" href={squadsUrl} target="_blank" rel="noopener"><Icon name={status === 'approved' ? 'out' : 'pen'} />{status === 'approved' ? 'Open in Squads to carry it out' : 'Open in Squads to approve or reject'}</a>
      {:else}<span class="faint" style="font-size:13px;max-width:32ch">Squads has not given this fix an address yet, so it cannot be opened from here.</span>{/if}
      {#if status === 'filed'}<p class="act-note">You approve or reject in Squads, never in Mandate. If you reject, nothing is sold and the rule stays broken.</p>{/if}
    {:else if r}<a class="btn alt" href="/t/{team.id}/cases/{r.id}">See the problem<Icon name="right" /></a>{/if}
  {/snippet}

  {#if loading}<section class="stage"><div class="stage-body"><Loading rows={5} label="Loading the fix" /></div></section>
  {:else if r && fix}
    <Stage tabs={[{ id: 'slip', label: 'The fix' }, { id: 'checks', label: 'Safety checks' }, { id: 'history', label: 'History' }]} bind:tab {tools} {onkey} label="The fix" foot="{team.treasury?.read_at ? `Checked on Solana at ${hhmm(team.treasury.read_at)} · ` : ''}Times are UTC · Data by CoinGecko API">
      <div bind:clientWidth={width}>
        {#if tab === 'slip'}
          <div style="display:grid;gap:20px">
            <article class="fx" aria-label="The fix to sign">
              <div class="fx-meta"><span>{filed && filedAt ? `Proposed in Squads at ${hhmm(filedAt)}` : 'Not proposed yet'}</span>{#if open}<StatusPill text={status === 'approved' ? 'Approved' : 'Waiting'} date="{signed} of {need}" kind="pen" />{:else if status === 'executed'}<StatusPill text="Carried out" date={carriedEv ? hhmm(carriedEv.at) : ''} kind="ok" />{:else if status === 'rejected'}<StatusPill text="Rejected" />{:else if status === 'expired'}<StatusPill text="Expired" kind="warn" />{:else}<StatusPill text="Not proposed" kind="ink" />{/if}</div>
              <div class="tray">
                <div class="kpi"><span class="lab"><Icon name="up" />{fix.kind === 'swap' ? 'You sell' : 'You move'}<Help label="You sell" /></span><span class="v">{tokens(fix.sellAmount)}<small>{fix.sell}</small></span><span class="s">{#if fix.sellUsd != null}about {usd(sig3(fix.sellUsd))}{/if}</span></div>
                {#if fix.kind === 'swap'}
                  <div class="kpi"><span class="lab"><Icon name="down" />{fix.minOut != null ? 'You get at least' : 'You get about'}<Help label="You get at least" /></span><span class="v">{num(fix.minOut ?? fix.out)}<small>{fix.buy}</small></span><span class="s">{fix.minOut != null ? 'or the sale does not happen' : 'Mandate sets the exact minimum when it proposes the fix in Squads'}</span></div>
                {:else}
                  <div class="kpi"><span class="lab"><Icon name="down" />Goes to</span><span class="v" style="font-size:20px">The trading account</span><span class="s">to be sold there for {fix.buy}</span></div>
                {/if}
                <div class="kpi sg"><span class="lab"><Icon name="pen" />Signatures<Help label="Signatures" /></span><span class="v">{signed} of {need}</span><span class="s"><Seats {signed} {need} />{open && signed < need && team.canWrite ? 'yours is next' : ''}</span></div>
              </div>
              <div class="safe-row">
                <span class="holes" aria-label="Safety checks">{#each checks as c (c.n)}<button class="hole pick" aria-pressed={check === c.n} aria-label="Safety check {c.n}, {CHECK_NAME[c.step] ?? c.label}: {c.ok === true ? 'passed' : c.ok === false ? 'failed' : 'not run'}" onclick={() => (check = check === c.n ? 0 : c.n)}><span class="punch {hole(c)}"></span></button>{/each}</span>
                {#if failed}<button class="safe bad" onclick={() => (check = failed?.n ?? 1)}><Icon name="alert" />Safety check {failed.n} of {checks.length} failed: {plain(failed.sentence)}<Icon name="right" /></button>
                {:else if allPassed}<button class="safe" onclick={() => (check = 1)}><Icon name="check" />{checks.length} safety checks passed<Icon name="right" /></button>
                {:else}<span class="safe off"><Icon name="clock" />Safety checks not run yet{status === 'not_filed' ? ': they run just before a fix is proposed' : ''}</span>{/if}
              </div>
              {#if line && line.reading?.value != null}
                <div class="ba"><div class="ba-h"><b>How much of your treasury is {fix.sell}<Help label="{fix.sell} share at *" key="* share at *" /></b><span>{fix.restores ? 'After the sale it is within your limit' : `After this step it is still over your limit (step ${fix.step} of ${fix.steps})`}</span></div>
                  <div class="ba-rows" role="img" aria-label={carriedEv ? `${fix.sell} was ${pct(beforeV)} of the treasury before the sale; the fix planned ${pct(fix.readingAfter)} after it, and the check after it found ${pct(line.reading.value)}. Your limit is ${limitTxt}.` : `${fix.sell} is ${pct(beforeV)} of the treasury now and ${pct(fix.readingAfter)} after. Your limit is ${limitTxt}.`}>
                    <span></span><svg viewBox="0 0 {baw} 16" width={baw} height="16" aria-hidden="true"><text x={bx(line.threshold)} y="12" class="tb" text-anchor="middle">Your limit {limitTxt}</text></svg><span></span>
                    <!-- once carried out: the reading the fix was sized from, the share it planned, and what the check after it measured -->
                    {#each (carriedEv ? [['Before the sale', beforeV ?? line.reading.value], ['The plan', fix.readingAfter ?? line.reading.value], ['After the sale', line.reading.value]] : [['Now', beforeV ?? line.reading.value], ['After the sale', fix.readingAfter ?? line.reading.value]]) as row (row[0])}
                      {@const val = row[1] as number}
                      <span class="faint">{row[0]}</span>
                      <svg viewBox="-1 -3 {baw + 2} 24" width={baw + 2} height="24" aria-hidden="true" style="overflow:visible">
                        <rect x="0" y="0" width={baw} height="18" rx="6" class="z-st" /><rect x="0" y="0" width={Math.min(bx(val), bx(line.threshold))} height="18" rx="6" class="i-a" />
                        {#if val > line.threshold}<rect x={bx(line.threshold) - 6} y="0" width={bx(val) - bx(line.threshold) + 6} height="18" rx="6" class="i-b" /><rect x={bx(line.threshold) - 6} y="0" width="6" height="18" class="i-a" />{/if}
                        <line x1={Math.round(bx(line.threshold)) + 0.5} y1="-2" x2={Math.round(bx(line.threshold)) + 0.5} y2="20" class="l-k" stroke-dasharray="3 3" />
                      </svg>
                      <span class="v" class:br={val > line.threshold}>{#if (row[0] === 'Now' || row[0] === 'Before the sale') && shareFact}<Fig id={shareFact.id} text={pct(val)} />{:else}{pct(val)}{/if}</span>
                    {/each}
                  </div></div>
              {/if}
              <div class="lines">{#if status === 'executed'}<div class="rl"><span class="lab">Carried out</span><p>{carriedEv ? `At ${hhmm(carriedEv.at)}, by ${carriedBy ?? 'a signer'}, in Squads.` : 'In Squads.'}</p></div>{:else}<div class="rl"><span class="lab">If nobody signs<Help label="If nobody signs" /></span><p>{open ? `Nothing is sold, and ${fix.sell} stays outside your limit.` : 'Nothing is sold.'}</p></div>
                <div class="rl"><span class="lab">Expires<Help label="Expires" /></span><p>{ status === 'expired' ? `Expired on ${day(prop?.expires_at)} at ${hhmm(prop?.expires_at)}.` : filed && prop?.expires_at ? `${day(prop.expires_at)} at ${hhmm(prop.expires_at)}.` : 'Not proposed, so it cannot expire.'}</p></div>{/if}</div>
              {#if status === 'not_filed' || status === 'guard_failed' || status === 'cancelled'}
                <div class="noslip"><p class="say">Nothing was proposed, so there is nothing to sign. {status === 'not_filed' ? `${plain(prop?.not_filed_reason)} When proposing is switched on in Controls, the agent proposes its fixes in Squads for your signers.` : 'If the rule is still outside its limit at the next hourly check, the agent tries again.'}</p></div>
              {:else}
                <div class="sigs-h"><b>Signatures <Seats {signed} {need} /> <span style="font-weight:500;color:var(--ink-soft)">{status === 'executed' ? 'Carried out in Squads' : approvals(signed, voters, need, status !== 'filed')}</span></b>{#if open}<span class="sig-note">You approve or reject in <Help label="Squads">Squads</Help>, never in Mandate.</span>{/if}</div>
                <p class="proposed-by"><Icon name="robot" />{filedAt ? `Proposed by the agent at ${hhmm(filedAt)}. The agent can never sign.` : 'Not proposed yet. The agent can never sign.'}</p>
                <div class="sigs">{#each Array.from({ length: need }, (_, i) => i) as i (i)}<div>{#if i < signed}<Signature label={signers[i]?.name ?? 'Signed in Squads'} state="signed" time={signers[i] ? hhmm(signers[i].at) : ''} address={signers[i]?.address ?? ''} />{:else}<Signature label={`Signature ${i + 1} of ${need}`} state={i === signed && open ? 'wait' : 'empty'} />{/if}</div>{/each}</div>
              {/if}
            </article>
          </div>
        {:else if tab === 'checks'}
          <div class="ckl"><span>Before a fix goes to Squads, Mandate runs these four checks in order. All four must pass.</span><span>{checks.find((c) => c.at)?.at ? hhmm(checks.find((c) => c.at)?.at) : 'Not run yet'}</span></div>
          <div class="cks">
            {#each checks as c (c.n)}
              <div class="ck pick" role="button" tabindex="0" aria-pressed={check === c.n} onclick={() => (check = check === c.n ? 0 : c.n)} onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (check = check === c.n ? 0 : c.n, e.preventDefault())}>
                <span class="punch {hole(c)}"></span>
                <div><h3>{CHECK_NAME[c.step] ?? plain(c.label)} <StatusPill text={c.ok === true ? 'Passed' : c.ok === false ? 'Failed' : 'Not run'} kind={c.ok === true ? 'ok' : c.ok === false ? '' : 'ink'} help={false} /></h3><p class="line">{c.ok == null && status === 'not_filed' ? 'Not run: the fix was not proposed.' : plain(c.sentence)}</p></div>
                <div class="cmp"></div>
              </div>
            {/each}
          </div>
        {:else}
          <table class="tbl ledger"><thead><tr><th>When<Help label="When" /></th><th>Who<Help label="Who" /></th><th>What</th></tr></thead><tbody>
            {#each prop?.events ?? [] as e, i (i)}<tr><td>{day(e.at)}, {hhmm(e.at)}</td><td>{who(e.actor)}</td><td>{plain(e.sentence)}{e.detail?.reason ? ` ${plain(String(e.detail.reason))}` : ''}</td></tr>{/each}
            {#if open}<tr class="future"><td></td><td><span class="faint">Nobody yet</span></td><td>Next: {need - signed} more signature{need - signed === 1 ? '' : 's'}</td></tr>{/if}
          </tbody></table>
          <p class="faint" style="font-size:13px;margin-top:12px">Mandate takes signatures straight from Solana. It cannot add or change one.</p>
        {/if}
      </div>
    </Stage>

    <div class="below"><div class="two">
      <section class="sheet" aria-label="The transaction"><div class="bar"><span>What moves if your signers approve{filed && filedAt ? ` (tried out at ${hhmm(filedAt)} UTC)` : ''}<Help label="What moves if your signers approve" /></span>{#if team.treasury?.multisig}<span class="addr">{short(team.treasury.multisig)}</span>{/if}</div>
        <table class="tbl"><thead><tr><th>Account</th><th>Token</th><th class="num">Change<Help label="Change" /></th></tr></thead><tbody>
          <tr><td>Treasury</td><td>{fix.sell}</td><td class="num">-{tokens(fix.sellAmount)}</td></tr>
          {#if fix.kind === 'swap'}<tr><td>Treasury</td><td>{fix.buy}</td><td class="num">{fix.minOut != null ? `at least +${tokens(fix.minOut)}` : `about +${num(sig3(fix.out ?? 0))}`}</td></tr>
          {:else}<tr><td>Trading account</td><td>{fix.sell}</td><td class="num">+{tokens(fix.sellAmount)}</td></tr>{/if}
          <tr><td colspan="3">Nothing else moves</td></tr></tbody></table></section>
      <section class="sheet" aria-label="Where this came from"><div class="bar"><span>Where this came from</span><span></span></div>
        <div class="src">
          {#if line?.since}<a href="/t/{team.id}"><span>{hhmm(line.since)}</span><span>{fix.sell} went over your {limitTxt} limit</span><Icon name="right" /></a>{/if}
          <a href="/t/{team.id}/cases/{r.id}"><span>{hhmm(r.started_at)}</span><span>The agent looked into it</span><Icon name="right" /></a>
          <a href="/t/{team.id}/record"><span>Earlier</span><span>See how past fixes turned out</span><Icon name="right" /></a>
        </div></section>
    </div></div>
  {:else if r}
    <section class="stage"><div class="stage-body"><p class="say">{plain(r.sentence)}</p></div></section>
  {/if}
</Screen>

{#snippet panelBody()}
  {@const c = checks.find((x) => x.n === check)}
  {#if !c && about && fix}
    <p class="say">{fixLine}</p>
    <div><div class="lab">Safety checks</div><div style="display:grid;gap:4px;margin-top:6px">{#each checks as k (k.n)}<button class="btn alt sm" style="justify-content:space-between" onclick={() => (check = k.n)}><span>{CHECK_NAME[k.step] ?? plain(k.label)}</span><span class="faint">{k.ok === true ? 'Passed' : k.ok === false ? 'Failed' : 'Not run'}</span></button>{/each}</div></div>
    <dl class="kv">{#if fix.sellUsd != null}<dt>Sale, in dollars</dt><dd>about {usd(sig3(fix.sellUsd))}</dd>{/if}<dt>AI fees for working this out</dt><dd>{usd2(r?.cost_usd ?? 0)}</dd><dt>Proposed in Squads</dt><dd>{filed && filedAt ? hhmm(filedAt) : 'Not proposed'}</dd></dl>
    {#if r}<a class="link" href="/t/{team.id}/cases/{r.id}">Why the agent proposes this</a>{/if}
  {:else if c}
    <div style="display:flex;justify-content:space-between;align-items:center;gap:8px"><b style="font-size:15px">{CHECK_NAME[c.step] ?? plain(c.label)}</b><StatusPill text={c.ok === true ? 'Passed' : c.ok === false ? 'Failed' : 'Not run'} kind={c.ok === true ? 'ok' : c.ok === false ? '' : 'ink'} /></div>
    <p class="say">{c.ok == null ? 'This check has not run. The four checks run in order just before a fix is proposed, and stop at the first one that fails.' : plain(c.sentence)}</p>
    {#if c.reason}<p class="muted">{plain(c.reason)}</p>{/if}
    {#if c.fact_ids.length}<div><div class="lab">What it compared</div><dl class="kv" style="margin-top:4px">{#each c.fact_ids as fid (fid)}<dt>{facts[String(fid)]?.label ?? 'A number Mandate kept'}</dt><dd><Fig id={fid} text={facts[String(fid)]?.display ?? 'Open'} /></dd>{/each}</dl></div>{/if}
    <div style="display:flex;gap:8px;flex-wrap:wrap"><button class="btn alt sm" onclick={() => { check = 0; tab = 'checks'; }}>All four checks</button></div>
  {/if}
{/snippet}
