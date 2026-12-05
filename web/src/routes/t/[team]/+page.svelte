<!-- S04 Home. The answer first: the treasury and its one problem, the FixCard (the broken rule with its gauge, the
     fix with its seats), then the RulesTable. Tabs: All rules, then one per rule by name, each with its history on
     a segmented range. "Today's timeline" sits behind a button. Every number opens its source. The panel is closed
     until a rule, the timeline or a figure is chosen. -->
<script lang="ts">
  import Help from '$lib/ui/Help.svelte';
  import Banner from '$lib/ui/Banner.svelte';
  import { page } from '$app/state';
  import { api, send, ApiError } from '$lib/api';
  import { getTeam } from '$lib/state/team.svelte';
  import { getEvidence } from '$lib/state/evidence.svelte';
  import { Resource } from '$lib/state/resource.svelte';
  import { app } from '$lib/state/app.svelte';
  import { useScreen } from '$lib/ui/screen.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Stage from '$lib/ui/Stage.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Fig from '$lib/ui/Fig.svelte';
  import Seats from '$lib/ui/Seats.svelte';
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import Word from '$lib/ui/Word.svelte';
  import RulesTable from '$lib/rules/RulesTable.svelte';
  import RuleHistory from '$lib/rules/RuleHistory.svelte';
  import Gauge from '$lib/rules/Gauge.svelte';
  import { ceiling, fmtv, pill, reading, stateOf, bad } from '$lib/rules/rule';
  import { fixOf, sends, gets, isOpen } from '$lib/fix';
  import { usd, hhmm, day, short, initials, every, when, atTime, approvals } from '$lib/format';
  import { plain, problemWords, ruleName } from '$lib/words';
  import type { Activity, Line, Policy, ProposalDetail, Run, Vault, PlanFull } from '$lib/types';
  import '$lib/styles/screens/mandate.css';

  useScreen('mandate');
  const team = getTeam();
  const ev = getEvidence();
  const vault = new Resource(() => api<Vault | null>(team.path('vault')));
  const week = new Resource(() => api<Policy>(team.path('policy?range=7d')));
  const activity = new Resource(() => api<Activity[]>(team.path('activity?limit=60')));

  const lines = $derived(week.data?.lines ?? team.policy?.lines ?? []);
  const broken = $derived(lines.filter((l) => l.state === 'breached'));
  const first = $derived(broken[0] ?? null);
  const runId = $derived(first?.open_breach?.run_id ?? null);
  let run = $state<(Run & { plans: PlanFull[] }) | null>(null);
  let prop = $state<ProposalDetail | null>(null);
  $effect(() => {
    const id = runId;
    if (id == null) return;
    api<Run & { plans: PlanFull[] }>(team.path(`runs/${id}`)).then((r) => (run = r), () => (run = null));
  });
  const propRow = $derived(runId == null ? null : team.proposals.find((p) => p.run_id === runId) ?? null);
  $effect(() => {
    const id = propRow?.id;
    if (id == null) return;
    api<ProposalDetail>(team.path(`proposals/${id}`)).then((p) => (prop = p), () => (prop = null));
  });
  const plan = $derived(run?.plans?.find((p) => p.id === run?.chosen_plan_id) ?? prop?.plan ?? null);
  const fix = $derived(fixOf(plan, prop ?? propRow));
  const fresh = $derived(!!team.policy && !team.loading && lines.length === 0);

  // product review 2, N5 (row 18): reached from the sample check-up, the example team says it is the same team later on,
  // with the fix's own times from its proposal
  const fromCheckup = $derived(team.isDemo && page.url.searchParams.get('from') === 'checkup');
  let after = $state('');
  $effect(() => {
    if (!fromCheckup) return;
    const done = [...team.proposals].reverse().find((p) => p.status === 'executed');
    if (!done) return;
    const at = Date.parse(page.url.searchParams.get('at') ?? '');
    api<ProposalDetail>(team.path(`proposals/${done.id}`)).then((p) => {
      const ev = (k: string) => p.events.find((e) => e.kind === k)?.at;
      const filed = ev('filed'), carried = ev('executed');
      if (!filed || !carried) return;
      const clock = (app.mode as { sample?: { clock?: string } } | null)?.sample?.clock ?? carried;
      const h = Math.round((Date.parse(clock) - at) / 3_600_000);
      const later = !Number.isFinite(h) || h < 1 ? 'later on' : `${['', 'one hour', 'two hours', 'three hours'][h] ?? h + ' hours'} after its check-up`;
      after = `This is the same team ${later}. The fix was proposed at ${hhmm(filed)} and carried out at ${hhmm(carried)}.`;
    }, () => {});
  });

  // the stage: all rules, or one rule's history
  let tab = $state('all');
  let sel = $state<number | null>(null); // a rule chosen with j/k on All rules
  let edit = $state<number | null>(null);
  let today = $state(false);
  let width = $state(900);
  let fxw = $state(420);
  let range = $state<'24h' | '7d' | '30d'>('24h');
  let at = $state(-1);
  let ranges = $state<Record<string, Resource<Policy>>>({});
  $effect(() => {
    const r = range;
    if (tab !== 'all' && r !== '7d' && !ranges[r]) ranges[r] = new Resource(() => api<Policy>(team.path(`policy?range=${r}`)));
  });
  const hist = $derived(tab === 'all' ? null : range === '7d' ? week : (ranges[range] ?? null));
  // ?rule=largest opens that rule's tab (links from the Treasury)
  $effect(() => {
    const r = page.url.searchParams.get('rule');
    const l = r ? lines.find((x) => x.line_id === r) : null;
    if (l) tab = String(l.id);
  });
  const one = $derived(tab === 'all' ? null : lines.find((l) => String(l.id) === tab) ?? null);
  const oneH = $derived(one ? (hist?.data?.lines.find((l) => l.id === one.id) ?? null) : null);
  const panelRule = $derived(edit != null ? null : one ?? (sel != null ? lines.find((l) => l.id === sel) ?? null : null));
  const editRule = $derived(edit != null ? lines.find((l) => l.id === edit) ?? null : null);

  function openRule(l: Line) {
    ev?.close();
    tab = String(l.id);
    at = -1;
  }
  function onkey(e: KeyboardEvent) {
    const n = oneH?.series?.length ?? 0;
    if (one && e.key === '[') return ((at = Math.max(0, (at < 0 ? n - 1 : at) - 1)), true);
    if (one && e.key === ']') return ((at = at < 0 ? -1 : Math.min(n - 1, at + 1)), true);
    if (e.key === 'j' || e.key === 'k') {
      const ids = lines.map((l) => l.id);
      const i = sel == null ? (e.key === 'j' ? -1 : ids.length) : ids.indexOf(sel);
      ev?.close();
      sel = ids[Math.max(0, Math.min(ids.length - 1, i + (e.key === 'j' ? 1 : -1)))];
      return true;
    }
  }

  // the rule editor: preview with today's figures, then save as a new policy version
  let eLimit = $state(0);
  let eRow = $state(3);
  let ePreview = $state<{ display: string | null; would_breach: boolean } | null>(null);
  let eErr = $state('');
  let eBusy = $state(false);
  const toInput = (l: Line, v: number) => (l.unit === 'share' ? Math.round(v * 1000) / 10 : v);
  const fromInput = (l: Line, v: number) => (l.unit === 'share' ? v / 100 : v);
  function startEdit(l: Line) {
    ev?.close();
    edit = l.id;
    eLimit = toInput(l, l.threshold);
    eRow = l.consecutive_checks;
    ePreview = null;
    eErr = '';
  }
  const lineBody = (l: Line, threshold = l.threshold, row = l.consecutive_checks) => ({
    line_id: l.line_id, metric: l.metric, op: l.op, threshold, unit: l.unit, severity: l.severity, consecutive_checks: row, min_hours: l.min_hours ?? 0, params: l.params ?? {}
  });
  $effect(() => {
    const l = editRule;
    if (!l || !team.canWrite) return;
    const body = lineBody(l, fromInput(l, eLimit), eRow);
    const t = setTimeout(() => {
      api<{ ok: boolean; reading?: { display: string | null; would_breach: boolean } }>(team.path('policy/preview'), send('POST', body)).then(
        (r) => (ePreview = r.reading ?? null),
        () => (ePreview = null)
      );
    }, 250);
    return () => clearTimeout(t);
  });
  async function saveEdit() {
    const l = editRule;
    if (!l || !team.policy) return;
    eBusy = true;
    eErr = '';
    try {
      const body = {
        monthly_burn_usd: team.policy.monthly_burn_usd ?? week.data?.monthly_burn_usd ?? null,
        stable_mints: team.policy.stable_mints ?? week.data?.stable_mints ?? [],
        lines: lines.map((x) => (x.id === l.id ? lineBody(x, fromInput(x, eLimit), eRow) : lineBody(x)))
      };
      await api(team.path('policy'), send('PUT', body));
      edit = null;
      await Promise.all([team.load(), week.reload()]);
      for (const k in ranges) ranges[k].reload();
    } catch (e) {
      eErr = e instanceof ApiError ? plain(e.sentence, lines) : 'The change was not saved. Try again.';
    } finally {
      eBusy = false;
    }
  }

  // today's timeline, built from the team's activity
  const todayISO = $derived((week.data?.last_check?.at ?? new Date().toISOString()).slice(0, 10));
  const timeline = $derived.by(() => {
    const out: { k: string; at: string; text: string }[] = [];
    const acts = (activity.data ?? []).filter((a) => a.at.slice(0, 10) === todayISO).slice().sort((x, y) => (x.at < y.at ? -1 : 1));
    for (const a of acts) {
      if (a.kind === 'line_breached') out.push({ k: 'br', at: a.at, text: `"${first ? ruleName(first) : 'A rule'}" is broken.` });
      else if (a.kind === 'line_tripped') out.push({ k: 'br', at: a.at, text: `${first ? `"${ruleName(first)}"` : 'A rule'} is outside its limit.` });
      else if (a.kind === 'breach_opened') out.push({ k: '', at: a.at, text: 'Mandate starts looking into it.' });
      else if (a.kind === 'station_changed' && /memo chose a plan/.test(a.sentence)) out.push({ k: '', at: a.at, text: 'Mandate chose a fix.' });
      else if (a.kind === 'proposal') out.push({ k: /not filed|not proposed/i.test(a.sentence) ? 'off' : 'pen', at: a.at, text: plain(a.sentence, lines) });
    }
    if (week.data?.next_check_at) out.push({ k: 'off', at: week.data.next_check_at, text: 'Next hourly check.' });
    return out;
  });
  const did = $derived(
    (activity.data ?? [])
      .filter((a) => ['check_done', 'line_breached', 'breach_opened', 'station_changed', 'proposal'].includes(a.kind))
      .slice()
      .sort((x, y) => (x.at < y.at ? 1 : -1))
      .slice(0, 4)
      .map((a) => ({ at: a.at, text: plain(a.sentence, lines) }))
  );

  // the token a problem is about: the chosen fix's, else the biggest non-stablecoin holding for the one-token rule
  const probSym = $derived(plan?.sell_symbol ?? (first?.metric === 'largest_position_share' ? ((vault.data?.holdings ?? []).filter((h) => !h.stable && h.share != null).sort((a, b) => (b.share ?? 0) - (a.share ?? 0))[0]?.symbol ?? '') : ''));
  const lookingLine = $derived(probSym ? `Mandate is looking at ${probSym}'s price, how easily it can be sold and who holds it. There is no fix yet, and nothing for you to do.` : 'Mandate is looking at prices, how easily each token can be sold and who holds it. There is no fix yet, and nothing for you to do.');
  const verdictSub = $derived.by(() => {
    const lastAt = week.data?.last_check?.at;
    if (!first) return lines.length ? `Mandate checks your rules ${every(app.mode?.check_minutes)}.${lastAt ? ` The last check was at ${hhmm(lastAt)} UTC on ${day(lastAt)}.` : ''}` : '';
    const sym = probSym;
    const s = first.unit === 'share' && sym ? `${sym} is ${fmtv(first, reading(first))} of the treasury. Your limit is ${fmtv(first, first.threshold, false, 'limit')}.` : `${plain(first.reading?.sentence, lines)}`;
    if (fix && isOpen(fix)) return `${s} A fix is waiting in Squads. ${approvals(fix.approvals, team.treasury?.signers ?? 0, fix.threshold, false)} Approve or reject it there.`;
    if (fix?.status === 'not_filed') return `${s} Mandate worked out a fix but has not put it in Squads. Open the fix to see why.`;
    return s;
  });
  const people = $derived((team.treasury?.members ?? []).filter((m) => !m.is_agent));
  const role = (p: string[]) => (p.includes('execute') ? 'Can approve and carry out' : p.includes('vote') ? 'Can approve' : 'Can propose');
  const fixHref = $derived(runId != null ? `/t/${team.id}/cases/${runId}/proposal` : '');
</script>

<Screen
  title="Home"
  sub={team.loading ? '' : verdictSub}
  panelKey={editRule ? 'edit' + editRule.id : panelRule ? 'rule' + panelRule.id : today ? 'today' : null}
  panelTitle={editRule ? `Change "${ruleName(editRule)}"` : panelRule ? ruleName(panelRule) : app.recorded ? day(todayISO) : 'Today'}
  panel={editRule || panelRule || today ? panelBody : undefined}
  onclose={() => { if (edit != null) edit = null; else if (sel != null && tab === 'all') sel = null; else if (one) tab = 'all'; else today = false; }}
>
  {#snippet verdict()}
    {#if team.loading || week.loading}&nbsp;{:else if fresh}You have no rules yet. Start with the ones most treasuries use.{:else}{vault.data?.total_usd != null ? `Your treasury holds ${usd(vault.data.total_usd)}. ` : ''}{#if broken.length === 1}<span class="br">One rule is broken:</span> {problemWords(first!)}.{:else if broken.length > 1}<span class="br">{broken.length} of your {lines.length} rules are broken.</span>{:else if lines.length === 1}Your rule is within its limit.{:else}All {lines.length} rules are within their limits.{/if}{/if}
  {/snippet}
  {#snippet notices()}{#if fromCheckup && after}<Banner kind="demo" icon="clock">{after}</Banner>{/if}{/snippet}
  {#snippet acts()}
    {#if team.isDemo && !team.canWrite}{:else if fix && isOpen(fix)}<a class="btn lg" href={fixHref}><Icon name="pen" />See the fix to sign<Icon name="right" /></a>{:else if fix}<a class="btn" href={fixHref}>See the fix<Icon name="right" /></a>{/if}
  {/snippet}

  {#if first && !team.loading}
    <section class="sheet fixcard" aria-label="The problem and the fix">
      <div class="fx-l">
        <div class="fx-k"><Icon name="alert" /><span>"{ruleName(first)}" is broken<Help label={`"${ruleName(first)}" is broken`} /></span></div>
        <p class="fx-t">{plain(first.sentence, lines)}</p>
        <div class="fx-g" bind:clientWidth={fxw}><Gauge l={first} width={Math.min(420, fxw || 420)} big /></div>
        <p class="faint fx-n">Outside its limit on {first.trip_count} checks in a row, since {hhmm(first.since)} UTC. {#if first.reading?.fact}<Fig id={first.reading.fact.id} text="See where {fmtv(first, reading(first))} comes from" />{/if}</p>
      </div>
      <div class="fx-r">
        {#if fix}
          {#if isOpen(fix)}<div class="fx-k pen"><Icon name="pen" /><span>Fix to sign</span></div>
          {:else}<div class="fx-k ink"><Icon name="sheet" /><span>{fix.status === 'not_filed' || !fix.status ? 'Fix not proposed yet' : 'The fix'}</span></div>{/if}
          <p class="fx-big">{sends(fix)}<br /><span class="muted">{gets(fix)}</span></p>
          {#if isOpen(fix)}<div class="fx-s"><Seats signed={fix.approvals} need={fix.threshold} /><span>{approvals(fix.approvals, team.treasury?.signers ?? 0, fix.threshold, fix.approvals >= fix.threshold)}{#if fix.expires} Expires {when(fix.expires)}.{/if}</span></div>
          {:else if fix.status === 'not_filed'}<p class="fx-s faint">Not proposed. {plain(fix.notFiled) || ''}</p>
          {:else if !fix.status}<p class="fx-s faint">Mandate runs 4 safety checks before it proposes this fix.</p>{/if}
          <div class="fx-a"><a class="btn alt" href={fixHref}>See the fix</a>{#if runId}<a class="link" href="/t/{team.id}/cases/{runId}">Why the agent chose this</a>{/if}</div>
        {:else if runId}
          <div class="fx-k ink"><Icon name="look" /><span>Mandate is looking into it</span></div>
          <p class="fx-big">{lookingLine}</p>
          <div class="fx-a"><a class="btn alt" href="/t/{team.id}/cases/{runId}">See the problem</a></div>
        {:else}
          <div class="fx-k ink"><Icon name="clock" /><span>No fix yet</span></div>
          <p class="muted">Mandate will look into this next. Nothing for you to do yet.</p>
        {/if}
      </div>
    </section>
  {/if}

  {#if fresh}
    <Stage label="Your rules"><div class="first"><h2 class="fh">A rule is a limit your team sets. Mandate checks each one every hour.</h2><p class="muted" style="margin:6px 0 16px">You have no rules yet, so Mandate has nothing to check and will propose nothing.</p></div></Stage>
  {:else}
    <Stage
      tabs={[{ id: 'all', label: 'All rules' }, ...lines.map((l) => ({ id: String(l.id), label: ruleName(l), badge: stateOf(l) === 'holds' ? undefined : stateOf(l) === 'breach' ? dotBroken : dotWarn }))]}
      bind:tab
      foot="{week.data?.last_check ? `Checked at ${atTime(week.data.last_check.at, app.recorded)} · ` : ''}Times are UTC · Prices from CoinGecko API"
      label="Your rules"
      {onkey}
      ontab={() => { sel = null; edit = null; at = -1; ev?.close(); }}
    >
      <div bind:clientWidth={width}>
        {#if week.loading && !lines.length}
          <div class="rules" aria-busy="true" aria-label="Loading the rules">{#each [0, 1, 2, 3, 4] as i (i)}<div class="rule"><span class="skel" style="width:32px;height:32px;border-radius:10px"></span><span style="display:grid;gap:6px"><span class="skel" style="height:14px;width:40%"></span><span class="skel" style="height:12px;width:70%"></span></span><span class="skel" style="height:8px"></span><span class="skel" style="height:14px;width:60px"></span><span class="skel" style="height:22px;width:80px;border-radius:11px"></span></div>{/each}</div>
        {:else if tab === 'all'}
          <RulesTable {lines} {width} onopen={openRule} />
        {:else if one}
          {@const v = reading(one)}
          {@const p = pill(one)}
          {@const ser = oneH?.series ?? []}
          {@const atI = at < 0 || at >= ser.length ? ser.length - 1 : at}
          {@const atV = ser[atI] ?? null}
          {@const live = atI === ser.length - 1}
          <div class="one-h">
            <div><div class="lab">{ruleName(one)}</div><p class="tx">{plain(one.sentence, lines)}</p></div>
            <div class="one-v">
              <div class="big" class:br={live ? stateOf(one) === 'breach' : atV != null && bad(one, atV)}>{#if live}{#if v == null}Could not check{:else}<Fig id={one.reading?.fact?.id} text={fmtv(one, v)} />{/if}{:else}{atV == null ? 'Could not check' : fmtv(one, atV)}{/if}</div>
              <div>{#if live}<StatusPill text={p.text} date={p.date} kind={p.kind} />{:else}<Word kind={atV == null ? 'unchecked' : bad(one, atV) ? 'breach' : 'holds'} />{/if}</div>
            </div>
          </div>
          <p class="say muted" style="margin-bottom:16px">{#if live}{plain(one.reading?.sentence, lines)}{:else}{@const atWhen = when(new Date(new Date(hist?.data?.series_to ?? Date.now()).getTime() - (ser.length - 1 - atI) * 3600e3))}{atV == null ? `Mandate could not check this rule at ${atWhen}.` : `At ${atWhen} this rule was at ${fmtv(one, atV, true)}.`}{/if}</p>
          <div class="seg rng" role="group" aria-label="Time range">{#each [['24h', 'Last 24 hours'], ['7d', 'Last 7 days'], ['30d', 'Last 30 days']] as r (r[0])}<button aria-pressed={range === r[0]} onclick={() => { range = r[0] as typeof range; at = -1; }}>{r[1]}</button>{/each}</div>
          {#if oneH && hist?.data?.series_to}
            <RuleHistory l={oneH} series={ser} to={hist.data.series_to} width={width - 4} height={width >= 700 ? 200 : 150} bind:at />
          {:else}
            <div class="skel" style="height:200px;margin-top:12px;border-radius:10px"></div>
          {/if}
          <div class="one-a">
            {#if one.open_breach?.run_id}<a class="btn alt" href="/t/{team.id}/cases/{one.open_breach.run_id}">See the problem<Icon name="right" /></a>{/if}
            {#if team.canWrite}<button class="btn alt" onclick={() => startEdit(one)}><Icon name="pen" />Change this rule</button>{/if}
            <span class="faint">Drag across the chart to see the number for any hour.</span>
          </div>
        {/if}
      </div>
    </Stage>
  {/if}

  {#if !team.loading && !fresh}
    <div class="below"><div class="two">
      <section class="sheet" aria-label="Who can sign"><div class="bar"><span>Who can sign<Help label="Who can sign" /></span><span class="faint" style="font-weight:500;font-size:13px">{team.treasury ? `${team.treasury.threshold} of your ${team.treasury.signers} signers must approve` : ''}</span></div>
        <div class="people">
          {#each people as m (m.address)}<div class="person"><span class="av">{initials(m.label)}</span><span><b>{m.label}{#if m.address === team.me?.subject} <span class="faint" style="font-weight:400">(you)</span>{/if}</b><span class="addr faint">{short(m.address)}</span></span><span class="faint">{role(m.permissions)}</span></div>{/each}
          <div class="person agent"><span class="av"><Icon name="robot" /></span><span><b>The agent</b><span class="faint">Can propose a fix. Can never approve or carry one out.</span></span><StatusPill text="Can propose only" kind="ok" /></div>
        </div>
      </section>
      <section class="sheet" aria-label="What Mandate did"><div class="bar"><span>{app.recorded ? `What Mandate did on ${day(todayISO)}` : 'What Mandate did since 00:00 UTC'}<Help label="What Mandate did" /></span><button class="link" onclick={() => { ev?.close(); edit = null; sel = null; if (one) tab = 'all'; today = true; }}>{app.recorded ? 'See the whole day' : 'See today so far'}</button></div>
        <div class="did-l">
          {#each did as d, i (i)}<div class="did"><span class="faint">{hhmm(d.at)}</span><span>{d.text}</span></div>{:else}<div class="did"><span></span><span class="muted">{app.recorded ? 'Mandate did nothing on this day.' : 'Nothing yet today. The next check is within the hour.'}</span></div>{/each}
        </div>
      </section>
    </div></div>
  {/if}
</Screen>

{#snippet dotBroken()}<span class="tdot breach" title="Broken"><span class="sr">Broken</span></span>{/snippet}
{#snippet dotWarn()}<span class="tdot unchecked" title="Needs a look"><span class="sr">Needs a look</span></span>{/snippet}

{#snippet panelBody()}
  {#if editRule}
    {@const l = editRule}
    <p class="muted">{plain(l.sentence, lines)}</p>
    <label style="display:grid;gap:6px"><span class="lab">{l.op === 'eq' ? 'Exactly' : ceiling(l) ? 'No more than' : 'At least'} ({l.unit === 'share' ? '%' : l.unit})</span><input class="inp" type="number" step="any" bind:value={eLimit} style="width:140px" /></label>
    <label style="display:grid;gap:6px"><span class="lab">Checks in a row before it counts as broken<Help label="Checks in a row before it counts as broken" /></span><input class="inp" type="number" min="1" max="6" bind:value={eRow} style="width:140px" /></label>
    <div class="draft"><div class="lab">Your rule will say<Help label="Your rule will say" /></div><p>{ruleName(l)}: {l.op === 'eq' ? 'exactly' : ceiling(l) ? 'no more than' : 'at least'} {fmtv(l, fromInput(l, eLimit), true)}. Broken after {eRow} check{eRow === 1 ? '' : 's'} in a row.</p>
      <div class="lab" style="margin-top:8px">With today's numbers</div>
      <div>{#if ePreview?.display}<b>{ePreview.display}</b> &nbsp;<StatusPill text={ePreview.would_breach ? 'Would be outside its limit' : 'Would be within its limit'} kind={ePreview.would_breach ? '' : 'ok'} />{:else}<Word kind="unchecked" />{/if}</div>
    </div>
    <p class="faint" style="font-size:13px">Everyone on the team gets a message naming you and the change.</p>
    {#if eErr}<p class="say" style="color:var(--stamp)">{eErr}</p>{/if}
    <div style="display:flex;gap:8px"><button class="btn" disabled={eBusy} onclick={saveEdit}>{eBusy ? 'Saving' : 'Save the change'}</button><button class="btn alt" onclick={() => (edit = null)}>Cancel</button></div>
  {:else if panelRule}
    {@const l = panelRule}
    {@const p = pill(l)}
    {@const v = reading(l)}
    <div><p class="ptitle">{ruleName(l)}</p><p class="muted" style="margin-top:4px">{plain(l.sentence, lines)}</p></div>
    <div class="kpi"><div><div class="lab">Now<Help label="Now" /></div><div class="big" class:br={stateOf(l) === 'breach'} style="margin-top:2px">{v == null ? 'Could not check' : fmtv(l, v)}</div></div><StatusPill text={p.text} date={p.date} kind={p.kind} /></div>
    <p>{plain(l.reading?.sentence, lines)} {#if l.reading?.fact}<Fig id={l.reading.fact.id} text="Where this comes from" />{/if}</p>
    <dl class="kv"><dt>{ceiling(l) ? 'Limit (no more than)' : 'Limit (at least)'}<Help label="Limit" /></dt><dd>{fmtv(l, l.threshold, true, 'limit')}</dd><dt>Counts as broken after<Help label="Counts as broken after" /></dt><dd>{l.consecutive_checks} checks in a row</dd><dt>Last checked<Help label="Last checked" /></dt><dd>{when(l.checked_at ?? l.reading?.at)}</dd>{#if l.reading?.reason}<dt>Why Mandate could not check<Help label="Why Mandate could not check" /></dt><dd>{plain(l.reading.reason)}</dd>{/if}</dl>
    <div style="display:flex;gap:8px;flex-wrap:wrap">{#if l.open_breach?.run_id}<a class="btn" href="/t/{team.id}/cases/{l.open_breach.run_id}">See the problem</a>{/if}{#if tab === 'all'}<button class="btn alt" onclick={() => openRule(l)}>History</button>{/if}{#if team.canWrite}<button class="btn alt" onclick={() => startEdit(l)}><Icon name="pen" />Change</button>{/if}</div>
    {#if !team.canWrite}<p class="faint" style="font-size:13px">Sign in with a wallet that can sign for this team to change a rule.</p>{/if}
  {:else if today}
    <div class="tl">{#each timeline as t, i (i)}<div><span class="tl-d {t.k}"></span><b>{hhmm(t.at)}</b> {t.text}</div>{:else}<div><span class="tl-d off"></span>Nothing has happened on this day yet.</div>{/each}</div>
    {#if team.hasReviews}<a class="link" href="/t/{team.id}/reviews">The agent's closer looks</a>{/if}
  {/if}
{/snippet}
