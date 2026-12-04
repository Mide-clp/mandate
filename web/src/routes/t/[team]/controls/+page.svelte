<!-- S11 Controls. Spend today in the budget tube, then the three switches as a plain list (SwitchList), each with
     what it does and its state. Spending and limits, the agent's key and the members are a tab away. "Who changed
     what" opens in the panel from the tools row: plain rows, no signature glyphs. Writes go through
     PUT /api/controls/{part} and PUT /api/controls/limits; Stop everything through /api/kill. -->
<script lang="ts">
  import Help from '$lib/ui/Help.svelte';
  import { api, send, ApiError } from '$lib/api';
  import { getTeam } from '$lib/state/team.svelte';
  import { getEvidence } from '$lib/state/evidence.svelte';
  import { Resource } from '$lib/state/resource.svelte';
  import { useScreen } from '$lib/ui/screen.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import StopDialog from '$lib/shell/StopDialog.svelte';
  import Stage from '$lib/ui/Stage.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import type { Tool } from '$lib/ui/Rail.svelte';
  import { usd, usd2, hhmm, when, short, num } from '$lib/format';
  import { plain } from '$lib/words';
  import '$lib/styles/screens/controls.css';

  useScreen('controls');
  type Part = { part: 'watch' | 'investigate' | 'propose'; label: string; help: string; paused: boolean; by: string | null; at: string | null; by_service: boolean };
  type Controls = {
    killed: boolean;
    killed_at: string | null;
    killed_by: string | null;
    killed_by_service: boolean;
    parts: Part[];
    approval: { on: boolean; usd: number; by: string | null; at: string | null };
    costs: { today_usd: number; daily_budget_usd: number; step: string; step_sentence: string; month_usd: number; avg_per_run_usd: number | null };
    limits: { check_minutes: number; daily_ai_usd: number; expiry_hours: number; live_move_pct: number; live_sentence: string; max_proposal_usd: number; max_proposals_per_day: number; proposals_today: number; spent_today_usd: number; trading_account: string | null };
  };
  type LogRow = { at: string; who: string; you: boolean; part: string; what: string };
  const team = getTeam();
  const ev = getEvidence();
  const ctl = new Resource(() => api<Controls>(team.path('controls')));
  const log = new Resource(() => api<LogRow[]>(team.path('controls/log')));

  const NAME: Record<string, string> = { watch: 'Hourly checks', investigate: 'Looking into problems', propose: 'Proposing fixes' };
  const DOES: Record<string, string> = {
    watch: 'Mandate looks at your treasury and checks every rule, once an hour.',
    investigate: "When a rule is outside its limit, the agent looks at the token's price, how easily it can be sold and who holds it.",
    propose: 'The agent puts a fix in Squads. Your signers approve or reject it there.'
  };
  const IFP: Record<string, string> = {
    watch: 'Paused. Mandate is not checking your rules. Hours it misses show as "Could not check", not as zero.',
    investigate: 'Paused. Mandate still tells you when a rule breaks, but the agent does not look into it.',
    propose: 'Paused. The agent still writes its note, but puts no fix in Squads.'
  };
  const PART_OF: Record<string, string> = { watch: 'watch', investigate: 'investigate', propose: 'propose', everything: 'all', approval: 'budget', limits: 'budget' };

  let tab = $state('switches');
  let showLog = $state(false);
  let logSel = $state<number | null>(null);
  let all = $state(false);
  let stop = $state(false);
  let width = $state(800);
  let err = $state('');
  let busy = $state<string | null>(null);

  const c = $derived(ctl.data);
  const stopped = $derived(!!c?.killed && !c.killed_by_service);
  const opPaused = $derived(!!c?.killed && c.killed_by_service);
  const locked = $derived(!team.canWrite || !!c?.killed);
  const lockWhy = $derived(stopped ? 'Everything is stopped. Resume first, then you can switch each part.' : opPaused ? 'The people who run Mandate paused this. Your team cannot switch it back on.' : 'To change this, sign in with a wallet that can sign for this team.');
  const spent = $derived(c?.costs.today_usd ?? 0);
  const cap = $derived(c?.costs.daily_budget_usd ?? c?.limits.daily_ai_usd ?? 0);
  const pct = $derived(cap ? (spent / cap) * 100 : 0);
  const step = $derived(pct >= 100 ? 'Off' : pct >= 97 ? 'Reporting only' : pct >= 90 ? 'Slower' : 'Normal');
  const who = (by: string | null) => (!by ? '' : by === 'operator' ? 'the operator' : by === team.me?.subject ? 'you' : (team.treasury?.members.find((m) => m.address === by)?.label ?? short(by)));
  function eff(p: Part) {
    if (stopped) return { open: false, pill: { text: 'Stopped', kind: '' as const }, who: c?.killed_at ? `Stopped by ${who(c.killed_by) || 'a member'}, ${hhmm(c.killed_at)}` : 'Stopped' };
    if (opPaused || p.by_service) return { open: false, pill: { text: 'Paused', kind: 'warn' as const }, who: 'Paused by the people who run Mandate' };
    if (p.paused) return { open: false, pill: { text: 'Paused', kind: 'warn' as const }, who: p.by ? `Paused by ${who(p.by)}${p.at ? ', ' + when(p.at) : ''}` : 'Paused' };
    if ((step === 'Reporting only' || step === 'Off') && p.part !== 'watch') return { open: false, pill: { text: 'Off until 00:00 UTC', kind: 'warn' as const }, who: "Today's AI fee limit is used up. This switch is still on and works again at 00:00 UTC." };
    return { open: true, pill: { text: 'Running', kind: 'ok' as const }, who: p.by && p.at ? `Turned on by ${who(p.by)}, ${when(p.at)}` : '' };
  }
  async function toggle(p: Part) {
    if (locked) {
      err = lockWhy;
      return;
    }
    busy = p.part;
    err = '';
    try {
      await api(team.path(`controls/${p.part}`), send('PUT', { paused: !p.paused }));
      await Promise.all([ctl.reload(), log.reload()]);
    } catch (e) {
      err = e instanceof ApiError ? plain(e.sentence) : 'The switch did not change. Try again.';
    } finally {
      busy = null;
    }
  }

  // spending and limits
  let lim = $state<{ daily_ai_usd: number; max_proposals_per_day: number; max_proposal_usd: number; live_move_pct: number } | null>(null);
  $effect(() => {
    if (c && !lim) lim = { daily_ai_usd: c.limits.daily_ai_usd, max_proposals_per_day: c.limits.max_proposals_per_day, max_proposal_usd: c.limits.max_proposal_usd, live_move_pct: c.limits.live_move_pct };
  });
  let limMsg = $state('');
  async function saveLimits() {
    if (!lim) return;
    busy = 'limits';
    limMsg = '';
    try {
      await api(team.path('controls/limits'), send('PUT', lim));
      await Promise.all([ctl.reload(), log.reload()]);
      limMsg = 'Saved. Every member has been told.';
    } catch (e) {
      limMsg = e instanceof ApiError ? plain(e.sentence) : 'The limits were not saved. Try again.';
    } finally {
      busy = null;
    }
  }

  const rows = $derived((log.data ?? []).slice(0, all ? undefined : 4));
  const head = $derived.by(() => {
    if (ctl.loading) return ' ';
    if (ctl.error || !c) return ctl.error || 'Mandate could not load the controls just now. Try again in a minute.';
    if (stopped) return 'Everything is stopped. Mandate checks nothing and the agent proposes nothing until a member resumes it.';
    if (opPaused) return 'The agent is paused by the people who run Mandate.';
    if (step === 'Off') return "The agent is off until 00:00 UTC. It has used all of today's AI fee limit.";
    if (step === 'Reporting only') return "The agent is close to today's AI fee limit. It tells you about problems but proposes no fix until 00:00 UTC.";
    const shut = c.parts.filter((p) => p.paused);
    if (!shut.length) return 'The agent is on. It can propose a fix. It can never sign or move money.';
    if (shut.length === 3) return 'The agent is paused. All three parts are off.';
    return `The agent is on, but ${shut.map((p) => NAME[p.part].toLowerCase()).join(' and ')} ${shut.length > 1 ? 'are' : 'is'} paused.`;
  });
  const tools = $derived<Tool[]>([
    { id: 'log', label: 'Who changed what', key: 'L', icon: 'clock', show: true, pressed: showLog, onclick: () => { ev?.close(); showLog = !showLog; } }
  ]);
  function onkey(e: KeyboardEvent) {
    if (['1', '2', '3'].includes(e.key) && c && tab === 'switches') {
      toggle(c.parts[+e.key - 1]);
      return true;
    }
  }
  const W = $derived(Math.max(240, width));
  const x = (p: number) => (Math.min(p, 100) / 100) * W;
  const agent = $derived(team.treasury?.members.find((m) => m.is_agent) ?? null);
  const agentOnly = $derived(!!team.treasury && !team.treasury.agent_permissions.some((p) => p === 'vote' || p === 'execute'));
</script>

<Screen
  title="Controls"
  sub={c && head.startsWith('The agent is on.') ? '' : 'It can propose fixes; it can never sign or move money.'}
  panelKey={showLog ? 'log' + (logSel ?? '') : null}
  panelTitle="Who changed what"
  panel={showLog ? logPanel : undefined}
  onclose={() => { showLog = false; logSel = null; }}
>
  {#snippet verdict()}{#if stopped}<span class="br">{head}</span>{:else}{head}{/if}{/snippet}
  {#snippet acts()}{#if team.canWrite && !team.isDemo}{#if stopped}<StatusPill text="Stopped" date={hhmm(c?.killed_at)} />{:else}<button class="btn danger" onclick={() => (stop = true)}><Icon name="stop" />Stop everything</button>{/if}{/if}{/snippet}

  <Stage tabs={[{ id: 'switches', label: 'On and off' }, { id: 'budget', label: 'Spending and limits' }, { id: 'key', label: "The agent's key" }, { id: 'members', label: 'Members' }]} bind:tab {tools} {onkey} label="Controls" foot="{team.treasury?.read_at ? `Checked on Solana at ${hhmm(team.treasury.read_at)} · ` : ''}Times are UTC">
    <div bind:clientWidth={width}>
      {#if ctl.loading}<Loading rows={3} label="Loading the controls" />
      {:else if !c}<p class="say">{ctl.error}</p>
      {:else if tab === 'switches'}
        <div class="spend">
          <div class="spend-h"><span><span class="of">The agent has spent <b>{usd2(spent)}</b> of its {usd2(cap)} daily limit on AI fees since 00:00 UTC<Help label="Spent since 00:00 UTC" /></span>{#if step !== 'Normal'}<StatusPill text={step} kind={step === 'Off' ? '' : 'warn'} />{/if}</span>{#if W >= 600}<span class="faint">Goes back to $0 at 00:00 UTC</span>{/if}</div>
          <svg viewBox="0 0 {W} 36" width={W} height="36" role="img" aria-label="Spent since 00:00 UTC: {usd2(spent)} of {usd2(cap)}. Slows down at {usd2(cap * 0.9)}, stops at {usd2(cap)}.">
            <rect x="0" y="4" width={W} height="10" class="z-st" rx="5" /><rect x={x(90)} y="4" width={W - x(90)} height="10" class="z-wn" rx="5" />
            <rect x="0" y="4" width={Math.max(10, x(pct))} height="10" class={pct >= 100 ? 'i-b' : pct >= 90 ? 'i-w' : 'i-a'} rx="5" />
            <rect x={Math.round(x(90))} y="1" width="2" height="16" class="i-e" rx="1" />
            <text x={Math.round(x(90)) - 8} y="32" text-anchor="end">{W < 600 ? usd2(cap * 0.9) : `Slows down at ${usd2(cap * 0.9)}`}</text><text x={W} y="32" text-anchor="end">{W < 600 ? usd2(cap) : `Stops at ${usd2(cap)}`}</text>
          </svg>
        </div>
        <div class="tray swl" role="list" aria-label="The three switches">
          {#each c.parts as p, i (p.part)}
            {@const e = eff(p)}
            <div class="gc" role="listitem" class:hl={logSel != null && PART_OF[log.data?.[logSel]?.part ?? ''] === p.part}>
              <span class="nm"><span class="num">{i + 1}</span>{NAME[p.part]}</span>
              <button class="sw" role="switch" aria-checked={!p.paused} aria-label="{NAME[p.part]}, key {i + 1}" aria-keyshortcuts={String(i + 1)} title={locked ? lockWhy : IFP[p.part]} disabled={locked || busy === p.part} onclick={() => toggle(p)}></button>
              <span class="does">{DOES[p.part]}</span>
              <span class="st"><StatusPill text={e.pill.text} kind={e.pill.kind} />{#if e.who}<span>{e.who}</span>{/if}</span>
            </div>
          {/each}
        </div>
        {#if err}<p class="say" role="alert" style="color:var(--stamp);margin-top:10px">{err}</p>{/if}
        <p class="pz"><Icon name="pause" />If you pause a part, work it has already started still finishes. Nothing new starts until you switch it back on.</p>
      {:else if tab === 'budget' && lim}
        <div class="lims">
          <label class="lrow"><span><b>Daily limit on AI fees</b><small>The limit is {usd2(lim.daily_ai_usd)}. At {usd2(lim.daily_ai_usd * 0.9)} the agent looks less often. At {usd2(lim.daily_ai_usd * 0.97)} it reports problems but proposes no fix. At {usd2(lim.daily_ai_usd)} it stops until 00:00 UTC. It has spent {usd2(spent)} since 00:00 UTC.</small></span><input class="inp" type="number" min="0.5" max="100" step="0.5" bind:value={lim.daily_ai_usd} disabled={locked} /></label>
          <label class="lrow"><span><b>Most fixes the agent may propose in a day</b><small>It has proposed {c.limits.proposals_today} since 00:00 UTC.</small></span><input class="inp" type="number" min="0" max="20" step="1" bind:value={lim.max_proposals_per_day} disabled={locked} /></label>
          <label class="lrow"><span><b>Largest sale in one fix, in dollars</b><small>If more is needed, the agent proposes it in steps, one fix at a time.</small></span><input class="inp" type="number" min="0" step="1000" bind:value={lim.max_proposal_usd} disabled={locked} /></label>
          <label class="lrow"><span><b>Check early when a price moves</b><small>If a token you hold moves {c.limits.live_move_pct}% or more since the last check, Mandate checks your rules again straight away.</small></span><input class="inp" type="number" min="0" max="100" step="0.5" bind:value={lim.live_move_pct} disabled={locked} /></label>
          {#if !locked}<div style="display:flex;gap:12px;align-items:center;margin-top:12px"><button class="btn" disabled={busy === 'limits'} onclick={saveLimits}>{busy === 'limits' ? 'Saving' : 'Save the limits'}</button><span class="faint" aria-live="polite">{limMsg}</span></div>{:else}<p class="faint" style="margin-top:12px">{lockWhy}</p>{/if}
          <dl class="kv" style="margin-top:16px"><dt>Rules are checked<Help label="Rules are checked" /></dt><dd>every {c.limits.check_minutes === 60 ? 'hour' : c.limits.check_minutes + ' minutes'}</dd><dt>A fix can be signed for<Help label="A fix can be signed for" /></dt><dd>{c.limits.expiry_hours} hours</dd></dl>
        </div>
      {:else if tab === 'key'}
        {#if agent}
          <div class="ksum"><dl class="kv"><dt>The agent's key<Help label="The agent's key" /></dt><dd class="addr">{short(agent.address)}</dd><dt>Allowed in Squads<Help label="Allowed in Squads" /></dt><dd style={agentOnly ? '' : 'color:var(--stamp)'}>{agentOnly ? 'Can propose only' : 'Can do more than propose. Fix this in Squads'}</dd><dt>Checked on Solana<Help label="Checked on Solana" /></dt><dd>{when(team.treasury?.read_at)}</dd></dl></div>
          <p class="muted" style="margin-top:12px">{agentOnly ? 'The agent can propose a fix for signing. It can never approve or carry one out.' : 'Squads lets this key do more than propose. Mandate only uses it to propose. Remove the extra permissions in Squads.'} You see the key's public address here, never the key itself.</p>
        {:else}
          <p class="say">The agent's key is not in your Squads yet. The agent can look into problems and write notes. It cannot propose a fix until you add the key.</p>
        {/if}
      {:else if tab === 'members' && team.treasury}
        <table class="tbl"><thead><tr><th>Member</th><th>Wallet</th><th class="hide">Can approve<Help label="Can approve" /></th></tr></thead><tbody>
          {#each team.treasury.members.filter((m) => !m.is_agent) as m (m.address)}<tr><td>{m.label}{#if m.address === team.me?.subject} <StatusPill text="You" kind="pen" />{/if}</td><td><span class="addr">{short(m.address)}</span></td><td class="hide">{@render tick(m.permissions.includes('vote'), 'Yes', 'No')}</td></tr>{/each}
        </tbody></table>
        {#if agent}<div class="agrow"><span><b>The agent</b> <span class="addr faint">{short(agent.address)}</span><br /><span class="muted">It is in your Squads only so it can propose a fix. It is not a person and never signs in to Mandate.</span></span><StatusPill text={agentOnly ? 'Can propose only' : 'Can do more than propose. Fix this in Squads'} kind="ink" /></div>{/if}
      {/if}
    </div>
  </Stage>

  <div class="below"><div class="two">
    <section class="sheet" aria-label="What the agent can do"><div class="bar"><span>What the agent can do<Help label="What the agent can do" /></span></div>
      <table class="tbl"><tbody>
        <tr><td>Check your rules every hour</td><td>{@render tick(true)}</td></tr>
        <tr><td>Look into a problem and write a note</td><td>{@render tick(true)}</td></tr>
        <tr><td>Propose a fix in Squads, {c?.limits.max_proposals_per_day ?? 2} a day at most</td><td>{@render tick(true)}</td></tr>
        <tr><td>Sign a fix</td><td>{@render tick(false)}</td></tr>
        <tr><td>Move money</td><td>{@render tick(false)}</td></tr>
      </tbody></table></section>
    <section class="sheet" aria-label="What Stop everything does"><div class="bar"><span>What Stop everything does<Help label="What Stop everything does" /></span></div><div class="pad">
      <p class="say">Checks, looking into problems and proposing all stop at once. Work already started is cut off. A fix already in Squads stays there, and your signers can still approve or reject it.</p>
      <p class="muted" style="font-size:12px">Mandate asks you to confirm first. Any member can resume. Every member is told who stopped it. The Stop button is also at the top of every page.</p></div></section>
  </div></div>
</Screen>
{#if stop}<StopDialog {team} onclose={() => { stop = false; ctl.reload(); log.reload(); }} />{/if}

{#snippet tick(on: boolean, yes = 'Can', no = 'Never')}<span class="yn {on ? 'on' : 'no'}"><Icon name={on ? 'check' : 'minus'} />{on ? yes : no}</span>{/snippet}

{#snippet logPanel()}
  {#if logSel != null && log.data?.[logSel]}
    {@const l = log.data[logSel]}
    <div class="ksum"><p>{plain(l.what)}</p>{#if IFP[l.part]}<p class="muted">{IFP[l.part]}</p>{/if}<p class="faint">{l.who === 'Mandate' ? 'Mandate did this by itself. No person was involved.' : `${l.who}${l.you ? ' (you)' : ''}, ${when(l.at)}. Every member was told.`}</p></div>
  {/if}
  {#if log.loading}<div class="skel" style="height:120px"></div>
  {:else if !rows.length}<p class="muted">Nobody has changed these controls yet. When someone does, the change and their name appear here.</p>
  {:else}
    <div class="ledger">{#each rows as l, i (i)}<button class="lg pick" aria-pressed={logSel === i} onclick={() => (logSel = logSel === i ? null : i)}><span class="by {l.who === 'Mandate' ? 'cd' : 'pn'}">{l.who}{l.you ? ' (you)' : ''}</span><span class="at">{when(l.at)}</span><span class="tx">{plain(l.what).replace(/^Watch\b/, 'Hourly checks').replace(/^Investigate\b/, 'Looking into problems').replace(/^Propose\b/, 'Proposing fixes')}</span></button>{/each}</div>
    {#if (log.data?.length ?? 0) > 4}<button class="link" onclick={() => (all = !all)}>{all ? 'Show the newest 4' : `Show all ${log.data?.length} changes`}</button>{/if}
  {/if}
{/snippet}
