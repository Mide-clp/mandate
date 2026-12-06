<!-- One fix, proposed by Mandate in a team's Squads: what is sold for what, why, what Mandate checked before
     proposing, who has signed, and what happens if nobody does. Mandate never signs and never sends. -->
<script lang="ts">
  import Credit from '$lib/research/Credit.svelte';
  import { page } from '$app/state';
  import { ApiError, api, teamPath } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { hhmm, pct, plural, short, tokens, usd } from '$lib/format';
  import { ddt } from '$lib/desk';
  import { fixOf, gets, sends } from '$lib/fix';
  import type { GuardCheck, Policy, ProposalDetail } from '$lib/types';
  import { FIXED, say, teamTitle, getPolicy, lineText, teamAt, type TeamAt } from '$lib/squads/team';
  import Icon from '$lib/kit/Icon.svelte';
  import Foot from '$lib/kit/Foot.svelte';

  const address = $derived((page.params.address ?? '').trim());
  const n = $derived(page.params.n ?? '');
  const back = $derived(`/check/${encodeURIComponent(address)}`);

  let team = $state<TeamAt | null | undefined>(undefined);
  let prop = $state<ProposalDetail | null>(null);
  let policy = $state<Policy | null>(null);
  let err = $state('');
  $effect(() => {
    const a = address, id = n;
    void app.wallet;
    void app.me?.teams?.length;
    team = undefined;
    prop = null;
    err = '';
    teamAt(a).then(async (t) => {
      if (a !== address || id !== n) return;
      if (!t) return void (team = null);
      getPolicy(t.id).then((p) => (policy = p), () => {});
      try {
        prop = /^\d+$/.test(id) ? await api<ProposalDetail>(teamPath(t.id, `proposals/${id}`)) : null;
        if (!prop) err = 'This team has no fix with this number.';
      } catch (e) {
        err = e instanceof ApiError && e.status === 404 ? 'This team has no fix with this number.' : e instanceof ApiError ? e.sentence : 'Try again in a minute.';
      }
      team = t;
    }, () => (team = null));
  });

  const lines = $derived(policy?.lines ?? []);
  const line = $derived(prop?.lifecycle ? (lines.find((l) => l.number === prop!.lifecycle!.line_number) ?? null) : null);
  const fix = $derived(fixOf(prop?.plan, prop));
  type St = 'waiting' | 'done' | 'left' | 'rejected' | 'gone' | 'stopped';
  const st = $derived<St>(
    !prop ? 'waiting' : prop.status === 'executed' ? 'done' : prop.status === 'expired' ? 'left' : prop.status === 'rejected' ? 'rejected' : prop.status === 'cancelled' ? 'gone' : prop.status === 'guard_failed' || prop.status === 'not_filed' ? 'stopped' : 'waiting'
  );
  const ev = (k: string) => prop?.events.find((e) => e.kind === k) ?? null;
  const filedAt = $derived(ev('filed')?.at ?? null);
  const need = $derived(prop?.threshold ?? 0);
  const signed = $derived(Math.min(prop?.approvals ?? 0, need || Infinity));
  const fixLine = $derived(fix ? (fix.sentence ? say(fix.sentence, lines).replace(/\.$/, '') : `${sends(fix)} ${gets(fix)}`) + '.' : prop ? say(prop.title, lines).replace(/\.?$/, '.') : '');
  const failed = $derived((prop?.checks ?? []).find((c) => c.ok === false) ?? null);
  const said = $derived(say(prop?.sentence, lines));
  const head = $derived.by(() => {
    if (!prop) return '';
    if (st === 'waiting') return fixLine;
    if (st === 'done') return fix ? `${fix.kind === 'swap' ? 'Sold' : 'Moved'} ${tokens(fix.sellAmount)} ${fix.sell}.` : 'The fix was carried out.';
    if (st === 'left') return 'Nobody signed. Nothing was sold.';
    if (st === 'rejected') return 'Your signers rejected this fix. Nothing was sold.';
    if (st === 'gone') return 'This fix was withdrawn. Nothing was sold.';
    return 'Mandate did not propose a fix.';
  });
  const lede = $derived.by(() => {
    if (!prop) return '';
    if (st === 'waiting') {
      const more = need - signed;
      return `${say(prop.reason, lines)}${more > 0 ? ` It waits for ${plural(more, 'more signature', 'more signatures')} in Squads.` : ' It has the signatures it needs and waits to be carried out in Squads.'}`.trim();
    }
    if (st === 'stopped') return failed ? say(failed.sentence, lines) : say(prop.not_filed_reason, lines) || said;
    return said;
  });
  // the share of the treasury, now and after, against the team's limit: only for a rule about a share
  const share = $derived.by(() => {
    if (!fix || !line || line.unit !== 'share' || fix.readingAfter == null) return null;
    const now = st === 'waiting' ? (line.reading?.value ?? null) : null;
    return { now, after: fix.readingAfter, limit: line.threshold };
  });
  const w = (v: number) => Math.max(0, Math.min(100, v * 100)) + '%';
  const voters = $derived((team?.treasury.members ?? []).filter((m) => !m.is_agent && m.permissions.includes('vote')));
  const signedAt = $derived(new Map((prop?.events ?? []).filter((e) => e.kind === 'signed' && e.detail?.member).map((e) => [String(e.detail.member), e.at])));
  const agentOnly = $derived(!!team && !team.treasury.agent_permissions.some((p) => p === 'vote' || p === 'execute'));
  const CHECK_NAME: Record<string, string> = { inner_inspection: 'The sale does only what it says', simulation: 'The sale was tried out first', price_check: 'The two prices agree', outer_inspection: 'Nothing extra was added' };
  const checks = $derived(prop?.checks ?? []);
  const passed = $derived(checks.filter((c) => c.ok === true).length);
  const cname = (c: GuardCheck) => CHECK_NAME[c.step] ?? c.label;
  const events = $derived((prop?.events ?? []).slice().sort((a, b) => (a.at < b.at ? 1 : -1)));
  const endAt = $derived((st === 'done' ? ev('executed') : st === 'left' ? ev('expired') : st === 'rejected' ? ev('rejected') : st === 'gone' ? ev('cancelled') : null)?.at ?? null);
  const END: Record<string, string> = { done: 'Carried out', left: 'Closed', rejected: 'Rejected', gone: 'Withdrawn' };
</script>

<svelte:head><title>{team ? `A fix for ${teamTitle(team)}` : 'A fix'} · Mandate</title><meta name="robots" content="noindex, nofollow" /></svelte:head>

{#snippet crumb()}{#if team}{#if team.name}<a href={back}>{team.name}</a>{:else}<a href="/check?all=1">Squads</a>{' · '}<a class="mono" href={back}>{short(team.treasury.multisig)}</a>{/if}{/if}{/snippet}

{#if team === undefined}
  <p class="wait">Opening the fix…</p>
{:else if team === null}
  <header class="ph">
    <p class="eyebrow"><a href={back}>Squads</a> · A fix · <span class="mono">{short(address)}</span></p>
    <h1 class="h1">{app.signedIn ? 'This wallet cannot read fixes for this Squads.' : 'A member of this Squads signs in to read its fixes.'}</h1>
    <p class="lede">{app.signedIn ? 'Either Mandate keeps no rules for this address, or the wallet you signed in with is not a member of it.' : 'Mandate shows a fix to the members of the Squads it was proposed in.'} Signing always happens in Squads.</p>
    <p class="acts">{#if !app.signedIn}<button class="btn go" onclick={() => app.openSignIn()}>Sign in with your wallet</button>{/if}<a class="btn" class:go={app.signedIn} href={back}>Open the check-up</a></p>
    <p class="fixed-line fl">{FIXED}</p>
  </header>
  <Foot />
{:else if !prop}
  <header class="ph"><p class="eyebrow">{@render crumb()} · A fix</p><h1 class="h1">Mandate could not open this fix.</h1><p class="lede">{err}</p><p class="acts"><a class="btn go" href={back}>Back to {team.name || 'this Squads'}</a></p></header>
  <Foot />
{:else}
  <header class="ph">
    <p class="eyebrow"><a href={`${back}/proposals`}>Proposals</a> · Proposal {prop.id} · {#if st === 'stopped'}checked {ddt(prop.created_at)}{:else}proposed by Mandate {ddt(filedAt ?? prop.created_at)}{/if}</p>
    <h1 class="h1">{head}</h1>
    {#if lede}<p class="lede">{lede}</p>{/if}
  </header>

  {#if st === 'stopped'}
    <section class="sec">
      <header><h2 class="h2">What Mandate checks before it proposes</h2><span class="by">{checks.length ? `All ${checks.length} must pass.${failed ? ' One did not.' : ''}` : ''}</span></header>
      {#if checks.length}
        <ul class="rows chk4">
          {#each checks as c (c.step)}
            <li class:amb={c.ok === false}><Icon name={c.ok === true ? 'check' : c.ok === false ? 'warn' : 'dash'} /><span><b>{cname(c)}</b><small>{c.ok == null ? 'Not checked.' : say(c.sentence, lines)}</small></span><span class="n">{c.at ? `${hhmm(c.at)} UTC` : ''}</span></li>
          {/each}
        </ul>
      {/if}
      {#if fix}<p class="note">The fix Mandate worked out: {fixLine.replace(/\.$/, '')}. It was never put in Squads.</p>{/if}
      <p class="note">Nothing was sent to Squads. {FIXED}</p>
    </section>
    <Foot />
  {:else}
    {#if st !== 'waiting'}
      <p class="endbar" class:red={st === 'left' || st === 'rejected'}><b>{END[st]}{endAt ? ` ${ddt(endAt)}` : ''}.</b>{#if st === 'done' && prop.squads?.explorer_url}{' '}<a href={prop.squads.explorer_url} target="_blank" rel="noopener">See it on Solana</a>{/if}</p>
    {/if}
    <div class="fcols">
      <div>
        {#if fix}
          <section class="sec lead">
            <header><h2 class="h2">What it does</h2><span class="by">{fix.kind === 'swap' ? 'One sale, from the treasury, back into the treasury' : 'One move, out of the treasury'}</span></header>
            <div class="swap">
              <div><span class="lab">{st === 'done' ? (fix.kind === 'swap' ? 'The treasury sold' : 'The treasury moved') : fix.kind === 'swap' ? 'The treasury sells' : 'The treasury moves'}</span><b>{tokens(fix.sellAmount)} {fix.sell}</b>{#if fix.sellUsd != null}<small>About {usd(fix.sellUsd)}</small>{/if}</div>
              <Icon name="right" />
              {#if fix.kind === 'swap'}
                <div><span class="lab">{st === 'done' ? 'for about' : 'and receives about'}</span><b>{fix.out != null ? tokens(fix.out) + ' ' : ''}{fix.buy}</b>{#if fix.minOut != null}<small>At least {tokens(fix.minOut)}; under that the sale does not go through</small>{/if}</div>
              {:else}
                <div><span class="lab">to</span><b>The trading account</b><small>To be sold there</small></div>
              {/if}
            </div>
            <!-- the dollar value is from CoinGecko's price; the amount received is Jupiter's quote -->
            <div class="credits">{#if fix.sellUsd != null}<Credit kind="price" />{/if}{#if fix.kind === 'swap' && (fix.out != null || fix.minOut != null)}<p class="jup">Route and quote from Jupiter</p>{/if}</div>
            {#if share}
              <div class="share" role="img" aria-label="{fix.sell} is {share.now != null ? pct(share.now) + ' of the treasury now and ' : ''}{pct(share.after)} after, against a limit of {pct(share.limit, 0)}">
                {#if share.now != null}<div class="row"><span>{fix.sell} now</span><span class="bar"><i class:over={share.now > share.limit} style:width={w(share.now)}></i><u style:left={w(share.limit)}></u></span><b>{pct(share.now)}</b></div>{/if}
                <div class="row"><span>{fix.sell} after</span><span class="bar"><i class:over={share.after > share.limit} style:width={w(share.after)}></i><u style:left={w(share.limit)}></u></span><b>{pct(share.after)}</b></div>
                <p class="lim">The dashed line is your limit: {pct(share.limit, 0)}.</p>
              </div>
            {/if}
          </section>
        {/if}
        {#if line}
          <section class="sec" class:lead={!fix}>
            <header><h2 class="h2">Why</h2>{#if line}<a class="more" href={`${back}/rules?r=${line.number}`}>Open the rule</a>{/if}</header>
            <p class="prose para">Your team's rule: {lineText(line, lines)}.</p>
          </section>
        {/if}
        {#if checks.length}
          <section class="sec">
            <header><h2 class="h2">What Mandate checked before it proposed</h2><span class="by">All {checks.length} must pass.{passed === checks.length ? '' : ` ${passed} did.`}</span></header>
            <ul class="rows chk4">
              {#each checks as c (c.step)}
                <li class:amb={c.ok === false}><Icon name={c.ok === true ? 'check' : c.ok === false ? 'warn' : 'dash'} /><span><b>{cname(c)}</b><small>{c.ok == null ? 'Not checked.' : say(c.sentence, lines)}</small></span><span class="n">{c.at ? `${hhmm(c.at)} UTC` : ''}</span></li>
              {/each}
            </ul>
          </section>
        {/if}
        {#if st === 'waiting'}
          <section class="sec">
            <header><h2 class="h2">If nobody signs</h2></header>
            <p class="prose para">Nothing moves.{prop.expires_at ? ` The fix closes on ${ddt(prop.expires_at)}.` : ''}{agentOnly ? ' Mandate cannot sign, cannot send and cannot move anything out of the treasury: its key can only propose.' : ' Mandate never signs and never sends.'}</p>
          </section>
        {/if}
        {#if events.length}
          <section class="sec">
            <header><h2 class="h2">What happened</h2><span class="by">Newest first</span></header>
            <ul class="rows hist">{#each events as e, i (i)}<li><span class="t">{ddt(e.at)}</span><span>{say(e.sentence, lines)}</span></li>{/each}</ul>
          </section>
        {/if}
      </div>
      <aside class="side" aria-label="Signatures">
        <h2>Signatures in Squads</h2>
        <p class="n">{signed} of {need}</p>
        {#if voters.length}
          <ul class="sig">
            {#each voters as m (m.address)}
              {@const at = signedAt.get(m.address)}
              <li><i class:on={!!at}>{#if at}<Icon name="check" />{/if}</i><span class="mono">{short(m.address)}</span><span class="t">{at ? `${hhmm(at)} UTC` : 'Not signed'}</span></li>
            {/each}
          </ul>
        {/if}
        {#if prop.squads?.squads_url}
          {#if st === 'waiting'}<a class="btn go lg" href={prop.squads.squads_url} target="_blank" rel="noopener">Open it in Squads<Icon name="out" /></a>
          {:else}<a class="btn" href={prop.squads.squads_url} target="_blank" rel="noopener">See it in Squads<Icon name="out" /></a>{/if}
        {/if}
        {#if st === 'waiting'}<p class="note">You approve or reject in Squads, with your own wallet.{prop.expires_at ? ` Closes ${ddt(prop.expires_at)}.` : ''}</p>{/if}
        <p class="fixed-line fl">{FIXED}</p>
      </aside>
    </div>
    <Foot />
  {/if}
{/if}

<style>
  .acts { margin-top: 22px; display: flex; gap: 8px; flex-wrap: wrap; }
  .fl { margin-top: 16px; }
  .fcols { display: grid; grid-template-columns: minmax(0, 1fr) 380px; gap: 56px; align-items: start; margin-top: 8px; }
  .fcols > div { min-width: 0; }
  .sec.lead { margin-top: 20px; }
  .para { padding: 16px 0 4px; font-size: 17px; }
  .swap { display: grid; grid-template-columns: 1fr auto 1fr; gap: 24px; align-items: center; padding: 22px 0; border-bottom: 1px solid var(--rule); }
  .swap .lab { font-size: 13px; color: var(--ink-3); }
  .swap b { display: block; font: 500 30px/1.15 var(--serif); letter-spacing: -0.01em; margin-top: 4px; overflow-wrap: anywhere; }
  .swap small { color: var(--ink-2); font-size: 13.5px; }
  .swap > :global(.ic) { width: 22px; height: 22px; color: var(--ink-3); }
  .share { padding: 20px 0 6px; }
  .share .row { display: grid; grid-template-columns: 90px 1fr 60px; gap: 14px; align-items: center; padding: 7px 0; font-size: 14.5px; }
  .share .bar { position: relative; height: 10px; background: var(--sunk); border-radius: 2px; }
  .share .bar i { position: absolute; left: 0; top: 0; bottom: 0; background: var(--ink); border-radius: 2px; }
  .share .bar i.over { background: var(--red-solid); }
  .share .bar u { position: absolute; top: -5px; bottom: -5px; width: 0; border-left: 1.5px dashed var(--ink); }
  .share .lim { font-size: 13px; color: var(--ink-3); padding-left: 104px; }
  .share .row b { font-weight: 600; text-align: right; }
  .chk4 > li { grid-template-columns: 26px minmax(0, 1fr) auto; align-items: start; }
  .chk4 > li.amb { background: var(--amber-wash); box-shadow: -12px 0 0 var(--amber-wash), 12px 0 0 var(--amber-wash); }
  .chk4 b { font-weight: 600; display: block; }
  .chk4 small { display: block; color: var(--ink-2); font-size: 14px; margin-top: 2px; }
  .chk4 .n { color: var(--ink-2); font-size: 14px; text-align: right; white-space: nowrap; }
  .side { border: 1.5px solid var(--ink); border-radius: var(--r-lg); background: var(--sheet); padding: 22px 24px; position: sticky; top: 84px; }
  .side h2 { font: 600 12px var(--sans); letter-spacing: 0.08em; text-transform: uppercase; color: var(--ink-3); }
  .side .n { font: 500 30px/1.1 var(--serif); margin: 8px 0 12px; }
  .sig { list-style: none; margin: 0 0 16px; padding: 0; }
  .sig li { display: grid; grid-template-columns: 26px 1fr auto; gap: 10px; align-items: center; padding: 9px 0; border-top: 1px solid var(--rule); font-size: 14px; }
  .sig i { width: 22px; height: 22px; border-radius: 50%; border: 1.5px solid var(--ink); display: grid; place-items: center; }
  .sig i.on { background: var(--ink); color: var(--sheet); }
  .sig i :global(.ic) { width: 11px; height: 11px; stroke-width: 2.4; }
  .sig .t { color: var(--ink-3); font-size: 13px; }
  .side .btn { width: 100%; justify-content: center; }
  .side .note { margin-top: 12px; }
  .hist > li { grid-template-columns: 150px 1fr; }
  .hist .t { color: var(--ink-3); font-size: 14px; }
  .endbar { margin-top: 22px; padding: 12px 16px; border-left: 3px solid var(--ink); background: var(--sunk); font-size: 15px; }
  .endbar.red { border-color: var(--red-solid); background: var(--red-wash); }
  @media (max-width: 1000px) {
    .fcols { grid-template-columns: 1fr; gap: 28px; }
    .side { position: static; order: -1; }
  }
  @media (max-width: 860px) {
    .swap { grid-template-columns: 1fr; gap: 10px; }
    .swap > :global(.ic) { transform: rotate(90deg); }
    .share .row { grid-template-columns: 82px 1fr 52px; }
    .share .lim { padding-left: 96px; }
    .chk4 > li { grid-template-columns: 26px 1fr; }
    .chk4 > li.amb { box-shadow: -20px 0 0 var(--amber-wash), 20px 0 0 var(--amber-wash); }
    .chk4 .n { grid-column: 2; text-align: left; }
    .hist > li { grid-template-columns: 1fr; gap: 2px; }
  }
  .credits { display: flex; gap: 6px 20px; flex-wrap: wrap; align-items: baseline; }
  .credits .jup { margin: 10px 0 0; font-size: 13px; color: var(--ink-3); }
</style>
