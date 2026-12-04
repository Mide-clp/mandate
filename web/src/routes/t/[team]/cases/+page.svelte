<!-- S07 Problems. Every problem as a clean row in one card, named by its rule ("One token too big (JUP)"): when it
     was found, a slim track across the five stages (Found, Looked into, Fix waiting, Signed, Back within limit) and a
     status pill. Open first. Choosing a row opens it in the panel (closed until then); Enter or a double click opens
     the problem. Tabs All, Open and Closed; three filters in the tools row. Below: how the closed problems ended. -->
<script lang="ts">
  import { goto } from '$app/navigation';
  import { api } from '$lib/api';
  import { getTeam } from '$lib/state/team.svelte';
  import { Resource } from '$lib/state/resource.svelte';
  import { useScreen } from '$lib/ui/screen.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Stage from '$lib/ui/Stage.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import Seats from '$lib/ui/Seats.svelte';
  import Empty from '$lib/ui/Empty.svelte';
  import Help from '$lib/ui/Help.svelte';
  import type { Tool } from '$lib/ui/Rail.svelte';
  import { day, hhmm, usd2, plural, approvals } from '$lib/format';
  import { STAGES, pillOf, endOf, stageLine, stepText, problemName, type Problem } from '$lib/problems';
  import '$lib/styles/screens/cases.css';

  useScreen('cases');
  const team = getTeam();
  const res = new Resource(() => api<Problem[]>(team.path('problems')));
  const all = $derived(res.data ?? []);
  const threshold = $derived(team.treasury?.threshold ?? 2);
  const propOf = (p: Problem) => team.proposals.find((x) => x.id === p.proposal_id) ?? null;
  const need = (p: Problem) => Math.max(0, (propOf(p)?.threshold ?? threshold) - (propOf(p)?.approvals ?? p.approvals ?? 0));
  const withFix = (p: Problem) => !p.open && p.stage >= 3;
  const FILTERS: Record<string, (p: Problem) => boolean> = { open: (p) => p.open, with: withFix, without: (p) => !p.open && !withFix(p) };
  // bug 6: singular forms for one problem
  const inShort = $derived.by(() => {
    const a = all.length, d = done.length;
    const fixed = done.filter(withFix).length;
    const ok = done.filter((p) => p.ending === 'fixed' || (!p.ending && p.stage >= 4)).length;
    const no = done.filter((p) => p.ending === 'rejected').length;
    const had = a === 1 ? 'You have had one problem.' : `You have had ${a} problems.`;
    const closed = d === a ? (a === 1 ? 'It is closed.' : 'All of them are closed.') : `${d} ${d === 1 ? 'is' : 'are'} closed.`;
    const them = d === 1 ? 'it' : 'them';
    const prop = fixed === 0 ? `The agent proposed no fix for ${them}.` : d === 1 ? 'The agent proposed a fix for it.' : `The agent proposed a fix for ${fixed} of them.`;
    const signed = fixed === 0 ? '' : fixed === 1 ? (ok ? ' Your signers approved it.' : no ? ' Your signers rejected it.' : '') : ` Your signers approved ${ok} and rejected ${no}.`;
    return `${had} ${closed} ${prop}${signed}`;
  });
  const FNAME: Record<string, string> = { open: 'open', with: 'closed with a fix', without: 'closed without a fix' };

  let tab = $state('all');
  let f = $state<string | null>(null);
  let sel = $state<number | null>(null);
  let width = $state(800);
  const desk = $derived(width >= 700);
  const open = $derived(all.filter((p) => p.open));
  const done = $derived(all.filter((p) => !p.open));
  const vis = $derived(all.filter((p) => (tab === 'open' ? p.open : tab === 'ended' ? !p.open : true) && (!f || FILTERS[f](p))));
  const groups = $derived(tab === 'all' ? ([['Open', vis.filter((p) => p.open)], ['Closed, newest first', vis.filter((p) => !p.open)]] as const) : ([[tab === 'open' ? 'Open' : 'Closed, newest first', vis]] as const));
  const selP = $derived(vis.find((p) => p.id === sel) ?? null);
  const href = (p: Problem) => (p.run_id ? `/t/${team.id}/cases/${p.run_id}` : null);
  const title = (p: Problem) => problemName(p, p.symbol);
  const found = (p: Problem) => day(p.opened_at);

  const verdict = $derived.by(() => {
    if (res.loading) return ' ';
    if (res.error) return res.error;
    if (!all.length) return 'You have had no problems. Every rule has stayed within its limit.';
    if (!open.length) return 'You have no open problems. All your rules are within their limits.';
    const n = open.length === 1 ? 'You have one open problem.' : `You have ${plural(open.length, 'open problem', 'open problems')}.`;
    const w = open.filter((p) => pillOf(p).text === 'Fix waiting for signatures');
    if (w.length) { const k = need(w[0]); const more = k === 1 ? 'one more signature' : `${k} more signatures`; return open.length === 1 ? `${n} Its fix needs ${more} in Squads.` : `${n} One has a fix that needs ${more} in Squads.`; }
    if (open.length === 1) return `${n} ${pillOf(open[0]).how.replace(/^Open\.\s*/, '')}`;
    return n;
  });
  function go(p: Problem | null) {
    const h = p && href(p);
    if (h) goto(h);
  }
  const tools = $derived<Tool[]>(
    all.length
      ? [
          { id: 'open', label: 'Show only open', key: '1', icon: 'clock', show: true, pressed: f === 'open', onclick: () => (f = f === 'open' ? null : 'open') },
          { id: 'with', label: 'Show closed with a fix', key: '2', icon: 'pen', show: true, pressed: f === 'with', onclick: () => (f = f === 'with' ? null : 'with') },
          { id: 'without', label: 'Show closed without a fix', key: '3', icon: 'minus', show: true, pressed: f === 'without', onclick: () => (f = f === 'without' ? null : 'without') },
          { id: 'look', label: 'See this problem', key: 'E', icon: 'look', show: true, disabled: !selP || !href(selP), onclick: () => go(selP) }
        ]
      : []
  );
  function onkey(e: KeyboardEvent) {
    if ((e.key === 'j' || e.key === 'k') && vis.length) {
      const i = vis.findIndex((p) => p.id === sel);
      const nx = Math.max(0, Math.min(vis.length - 1, i < 0 ? 0 : i + (e.key === 'j' ? 1 : -1)));
      sel = vis[nx].id;
      (document.querySelector(`.pr[data-p="${sel}"]`) as HTMLElement | null)?.focus();
      return true;
    }
  }
  function rowKey(e: KeyboardEvent, p: Problem) {
    if (e.key === ' ') { sel = p.id; e.preventDefault(); }
    if (e.key === 'Enter') { if (sel === p.id) go(p); else sel = p.id; e.preventDefault(); }
  }
  // the track: five stage dots on a thin line, green up to the stage reached, a marker where it stands or ended
  const TW = $derived(desk ? 150 : Math.max(200, Math.floor(width - 64)));
  function geo(p: Problem) {
    const n = STAGES.length, k = Math.max(1, Math.min(5, p.stage)), gap = (TW - 14) / (n - 1);
    const pill = pillOf(p, need(p));
    const mk = p.open ? (pill.kind === 'pen' ? 'i-p breathe' : 'i-w') : ({ '': 'i-b', warn: 'i-w', ink: 'i-s', ok: 'i-a', pen: 'i-p' } as Record<string, string>)[pill.kind];
    return { k, cx: (j: number) => 7 + j * gap, mk };
  }
  const ENDED_KINDS = ['Back within limit', 'Rejected', 'A safety check failed', 'Stopped', 'No fix proposed', 'Fixed itself', 'Expired', 'Left to your signers', 'Failed', 'Skipped', 'Not proposed'];
  // how many checks in a row open a problem, from the team's own rules
  const rowN = $derived(team.policy?.lines?.[0]?.consecutive_checks ?? 3);
  const endRows = $derived(ENDED_KINDS.map((k) => done.filter((p) => endOf(p).text === k)).filter((l) => l.length));
  const sum = (l: Problem[]) => l.reduce((a, p) => a + (p.cost_usd ?? 0), 0);
</script>

<Screen title="Problems" {verdict} panelKey={selP ? String(selP.id) : null} panelTitle={selP ? title(selP) : 'Problem'} panel={selP ? panelBody : undefined} onclose={() => (sel = null)}>
  {#snippet acts()}{#if open.length === 1 && href(open[0])}<a class="btn" href={href(open[0])}>See the problem<Icon name="right" /></a>{/if}{/snippet}
  <Stage tabs={all.length ? [{ id: 'all', label: `All (${all.length})` }, { id: 'open', label: `Open (${open.length})` }, { id: 'ended', label: `Closed (${done.length})` }] : []} bind:tab {tools} {onkey} label="Problems" foot="{team.policy?.lines[0]?.checked_at ? `Checked ${hhmm(team.policy.lines[0].checked_at)} · ` : ''}Times are UTC · Data by CoinGecko API">
    <div bind:clientWidth={width}>
      {#if res.loading}<Loading rows={5} label="Loading the problems" />
      {:else if res.error}<p class="say">{res.error}</p>
      {:else if !all.length}
        <div class="first-c"><Empty title="All your rules are within their limits, so there is nothing to fix." body="If a rule is outside its limit on {rowN} hourly checks in a row, a problem opens here. The agent looks into it and can propose a fix. It can never sign one." /></div>
      {:else if !vis.length}
        <div class="empty" style="padding:8px 0 16px"><h2>None of your {all.length} problems is {[tab !== 'all' ? (tab === 'open' ? 'open' : 'closed') : null, f ? FNAME[f] : null].filter(Boolean).join(' and ')}.</h2>
          <p class="say muted">Clear the filter to see them all.</p>
          <button class="btn alt" onclick={() => { f = null; tab = 'all'; }}>Show all problems</button></div>
      {:else}
        <div class="plist">
          {#if desk}<div class="pr ph" role="presentation"><span>Problem<Help label="Problem" /></span><span>Stage reached<Help label="Stage reached" /></span><span>Status<Help label="Status" /></span><span></span></div>{/if}
          {#each groups as g (g[0])}
            {#if g[1].length}
              <div class="pgrp">{g[0]} <span>{g[1].length}</span></div>
              {#each g[1] as p, i (p.id)}
                {@const pl = pillOf(p, need(p))}
                {@const t = geo(p)}
                <div class="pr pick" role="button" tabindex="0" data-p={p.id} aria-pressed={sel === p.id} aria-label="{title(p)}, found {found(p)}. {stepText(p)}. {pl.how}" onclick={() => (sel = p.id)} ondblclick={() => go(p)} onkeydown={(e) => rowKey(e, p)}>
                  <div class="pt"><b>{title(p)}</b><span>Found {found(p)}</span></div>
                  <div class="pg">
                    <svg viewBox="0 0 {TW} 22" width={TW} height="22" aria-hidden="true">
                      <rect x="7" y="9" width={TW - 14} height="4" rx="2" class="z-st" />
                      <rect x="7" y="9" width={(t.cx(t.k - 1) - 7).toFixed(1)} height="4" rx="2" class="i-a fill-in" style="--i:{i}" />
                      {#each STAGES as _, j (j)}{#if j !== t.k - 1}<circle cx={t.cx(j).toFixed(1)} cy="11" r="3.5" class={j < t.k - 1 ? 'i-a' : 'z-fd'} style={j < t.k - 1 ? '' : 'stroke:var(--rule);stroke-width:1.5'} />{/if}{/each}
                      <circle cx={t.cx(t.k - 1).toFixed(1)} cy="11" r="7" class={t.mk} /><circle cx={t.cx(t.k - 1).toFixed(1)} cy="11" r="3" class="z-fd" />
                    </svg>
                    <span>{stepText(p)}</span>
                  </div>
                  <div class="ps"><StatusPill text={desk ? pl.text : (pl.short ?? pl.text)} kind={pl.kind} icon={pl.icon} /></div>
                  <span class="cv"><Icon name="right" /></span>
                </div>
              {/each}
            {/if}
          {/each}
        </div>
      {/if}
    </div>
  </Stage>

  {#if done.length}
    <div class="below"><div class="ends">
      <section class="sheet" aria-label="How problems ended"><div class="bar"><span>{done.length === 1 ? 'How your closed problem ended' : `How your ${done.length} closed problems ended`}<Help label="How the closed problems ended" /></span></div>
        <table class="tbl ends-t"><thead><tr><th>How it ended<Help label="How it ended" /></th><th>What that means<Help label="What that means" /></th><th>Found on<Help label="Found on" /></th><th class="num">AI fees<Help label="AI fees" /></th></tr></thead><tbody>
          {#each endRows as l (l[0].id)}{@const pl = endOf(l[0])}<tr><td><StatusPill text={pl.text} kind={pl.kind} icon={pl.icon} /></td><td class="muted">{pl.how}</td><td style="white-space:nowrap">{#each l as p, k (p.id)}{k ? ', ' : ''}{#if href(p)}<a href={href(p)}>{day(p.opened_at)}</a>{:else}{day(p.opened_at)}{/if}{/each}</td><td class="num">{usd2(sum(l))}</td></tr>{/each}
        </tbody></table></section>
      <section class="sheet" aria-label="In short"><div class="bar"><span>In short<Help label="In short" /></span></div><div class="pad" style="display:grid;gap:10px">
        <p class="say">{inShort}</p>
        <p class="say muted">Looking into them cost {usd2(sum(done))} in AI fees.</p><div><a class="btn alt" href="/t/{team.id}/record">See how the fixes turned out</a></div></div></section>
    </div></div>
  {/if}
</Screen>

{#snippet panelBody()}
  {#if selP}
    {@const pl = selP.open ? pillOf(selP, need(selP)) : endOf(selP)}
    {@const prop = propOf(selP)}
    <div><p class="say" style="font-size:17px;line-height:1.35;font-weight:600">{title(selP)}</p><div style="margin-top:8px"><StatusPill text={pl.text} kind={pl.kind} icon={pl.icon} /></div></div>
    <p class="say">{pl.how}</p>
    {#if prop && (prop.status === 'filed' || prop.status === 'approved')}
      <div class="sigbox"><div class="lab">Signatures in Squads<Help label="Signatures in Squads" /></div><p><Seats signed={prop.approvals} need={prop.threshold} /><span>{approvals(prop.approvals, team.treasury?.signers ?? 0, prop.threshold, prop.approvals >= prop.threshold)}{prop.expires_at ? ` It expires on ${day(prop.expires_at)} at ${hhmm(prop.expires_at)} UTC.` : ''}</span></p></div>
    {/if}
    <dl class="kv"><dt>Found<Help label="Found" /></dt><dd>{found(selP)}</dd><dt>Stage reached<Help label="Stage reached" /></dt><dd>{selP.open ? stageLine(selP.stage) : stepText(selP)}</dd>{#if selP.closed_at}<dt>Closed</dt><dd>{day(selP.closed_at)}, {hhmm(selP.closed_at)}</dd>{/if}<dt>AI fees<Help label="AI fees" /></dt><dd>{usd2(selP.cost_usd)}</dd></dl>
    {#if href(selP)}
      <div style="display:flex;gap:8px;flex-wrap:wrap"><a class="btn" href={href(selP)}>See the problem<Icon name="right" /></a>{#if selP.proposal_id}<a class="btn alt" href="{href(selP)}/proposal">{pl.text === 'Fix waiting for signatures' ? 'See the fix to sign' : pl.text === 'A safety check failed' ? 'See the failed check' : 'See the fix'}</a>{/if}</div>
    {:else}
      <p class="muted" style="font-size:13px">This rule came back within its limit before the agent looked into it. There is no note or fix to see.</p>
    {/if}
  {/if}
{/snippet}
