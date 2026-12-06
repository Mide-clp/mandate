<!-- A team Mandate already checks: the one boxed thing is the fix waiting for signatures (what it does, why, the
     seats, "Open it in Squads"); then the team's rules, each with its number and state; then what happened. -->
<script lang="ts">
  import { getTreasuryCoins } from '$lib/holdings';
  import Credit from '$lib/research/Credit.svelte';
  import { api, teamPath } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { every, plural, short, usd } from '$lib/format';
  import { ddt } from '$lib/desk';
  import { fixOf, gets, sends } from '$lib/fix';
  import { getAgentKey, type AgentKey } from '$lib/watch';
  import type { Activity, Policy, Proposal, ProposalDetail } from '$lib/types';
  import { FIXED, LINE_WORD, actMark, getControls, getProposals, getTeamActivity, say, teamTitle, lineNow, lineSt, lineSub, lineText, openFix, when, type Controls, type TeamAt } from './team';
  import Icon from '$lib/kit/Icon.svelte';
  import Mark from '$lib/kit/Mark.svelte';
  import Foot from '$lib/kit/Foot.svelte';

  let { team, policy }: { team: TeamAt; policy: Policy } = $props();
  // the treasury's coins that need a look: tied to a broken rule or a waiting proposal first, then a broken or
  // outside condition. undefined while reading, null when the read stopped.
  let coins = $state<Awaited<ReturnType<typeof getTreasuryCoins>> | null | undefined>(undefined);
  $effect(() => {
    const m = team.treasury.multisig;
    coins = undefined;
    getTreasuryCoins(m).then((c) => m === team.treasury.multisig && (coins = { ...c, judged: c.judged ?? [] }), () => m === team.treasury.multisig && (coins = null));
  });
  const nCoins = $derived(coins?.judged.length ?? 0);
  const look = $derived((coins?.judged ?? []).filter((r) => r.tie || r.worst === 'broken' || r.worst === 'out').sort((a, b) => Number(!!b.tie) - Number(!!a.tie)).slice(0, 4));

  let proposals = $state<Proposal[]>([]);
  let prop = $state<ProposalDetail | null>(null);
  let acts = $state<Activity[] | null>(null);
  let ctl = $state<Controls | null>(null);
  let key = $state<AgentKey | null>(null);
  let copied = $state(false);
  $effect(() => {
    const id = team.id;
    prop = null;
    getProposals(id).then((ps) => {
      proposals = ps;
      const o = openFix(ps);
      if (o) api<ProposalDetail>(teamPath(id, `proposals/${o.id}`)).then((p) => (prop = p), () => {});
    }, () => {});
    getTeamActivity(id).then((a) => (acts = a), () => (acts = []));
    getControls(id).then((c) => (ctl = c), () => {});
    getAgentKey(id).then((k) => (key = k), () => {});
  });

  const base = $derived(`/check/${encodeURIComponent(team.treasury.multisig)}`);
  const lines = $derived(policy.lines);
  const broken = $derived(lines.filter((l) => l.state === 'breached').length);
  const outside = $derived(lines.filter((l) => l.state === 'tripping').length);
  const open = $derived(openFix(proposals));
  // a fix Mandate put in Squads proves its key is there, whatever the last read of the key said
  const proposed = $derived(proposals.some((p) => ['filed', 'approved', 'executed'].includes(p.status)));
  const paused = $derived(!!ctl?.killed || !!policy.watch_paused);
  const fix = $derived(fixOf(prop?.plan, prop));
  const fixLine = $derived(fix ? (fix.sentence ? say(fix.sentence, lines).replace(/\.$/, '') : `${sends(fix)} ${gets(fix)}`) + '.' : open ? say(open.title, lines).replace(/\.?$/, '.') : '');
  const filedAt = $derived(prop?.events.find((e) => e.kind === 'filed')?.at ?? open?.created_at ?? null);
  const need = $derived(open?.threshold ?? 0);
  const signed = $derived(Math.min(open?.approvals ?? 0, need));
  const lastSigned = $derived((prop?.events ?? []).filter((e) => e.kind === 'signed').sort((a, b) => (a.at < b.at ? 1 : -1))[0] ?? null);
  const NUM = ['No', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine'];
  const count = (n: number, one: string, many: string) => `${NUM[n] ?? n} ${n === 1 ? one : many}`;
  const head = $derived(
    paused
      ? 'Mandate is paused for this team. Nothing is checked or proposed.'
      : broken
        ? `${count(broken, 'rule is', 'rules are')} broken.${open ? ' A fix is waiting for your signers.' : ''}`
        : outside
          ? `${count(outside, 'rule is outside its limit', 'rules are outside their limits')}. None is broken.`
          : lines.every((l) => l.state === 'holding')
            ? 'Every rule is within its limit.'
            : 'No rule is outside its limit.'
  );
  async function copy() {
    if (!key?.address) return;
    await navigator.clipboard?.writeText(key.address).catch(() => {});
    copied = true;
  }
</script>

<svelte:head><title>{teamTitle(team)} · Mandate</title></svelte:head>
<header class="ph">
  <p class="eyebrow"><a href="/check?all=1">Squads</a>{#if team.name}{' · '}{team.name}{/if} · <span class="mono">{short(team.treasury.multisig)}</span>{#if policy.last_check}{' · '}checked {ddt(policy.last_check.at)}{/if}</p>
  <h1 class="h1">{head}</h1>
  <p class="lede">{team.name || 'This Squads'} keeps {plural(lines.length, 'rule', 'rules')}. {paused ? 'The rules and their history stay as they are.' : `Mandate checks them ${every(app.mode?.check_minutes)}.`}</p>
</header>

{#if open}
  <div class="fixbox">
    <div>
      <p class="eyebrow">A fix, proposed by Mandate{filedAt ? ` on ${ddt(filedAt)}` : ''}</p>
      <h3>{fixLine}</h3>
      {#if prop?.reason}<p class="muted">{say(prop.reason, lines)}</p>{:else if open.sentence}<p class="muted">{say(open.sentence, lines)}</p>{/if}
      <p class="fixed-line">{FIXED}</p>
    </div>
    <div>
      <span class="eyebrow">Signatures in Squads</span>
      <div class="seats" role="img" aria-label={`${signed} of ${need} signatures`}>{#each Array(need) as _, i (i)}<i class:on={i < signed}>{#if i < signed}<Icon name="check" />{/if}</i>{/each}</div>
      <p class="sm"><b>{signed} of {need}.</b>{#if lastSigned}{' '}Last signed {when(lastSigned.at)} UTC.{/if}</p>
      <p class="btns">
        {#if prop?.squads?.squads_url}<a class="btn go" href={prop.squads.squads_url} target="_blank" rel="noopener">Open it in Squads<Icon name="out" /></a>{/if}
        <a class="btn" href={`${base}/fix/${open.id}`}>See the whole fix</a>
      </p>
      <p class="note">If nobody signs, nothing moves.</p>
    </div>
  </div>
{/if}
{#if key && key.address && !proposed && (key.state === 'waiting' || key.state === 'toomuch')}
  <p class="err keyline" role="status">
    {#if key.state === 'waiting'}<b>Mandate's key is not in your Squads yet.</b> Until a signer adds <span class="mono">{short(key.address)}</span> in Squads as a proposer, Mandate checks the rules and says what broke here, and proposes nothing.
    {:else}<b>Mandate's key can do more than propose.</b> In Squads, leave <span class="mono">{short(key.address)}</span> the proposer permission only.{/if}
    <button class="btn sm" onclick={copy}>{copied ? 'Address copied' : "Copy the key's address"}</button>
  </p>
{/if}

<section class="sec">
  <header><h2 class="h2">The rules this team keeps</h2><a class="more" href={`${base}/rules`}>Rules, limits and what Mandate may do</a></header>
  <ul class="rows rules">
    {#each lines as l (l.id)}
      {@const s = lineSt(l)}
      {@const sub = paused ? '' : lineSub(l)}
      <li class:brk={s === 'broken' && !paused}>
        <span class="r"><a href={`${base}/rules?r=${l.number}`}>{lineText(l, lines)}</a></span>
        <span><b>{lineNow(l)}</b></span>
        <span>{#if paused}<span class="mk unknown"><Icon name="dash" />Not checked</span>{:else}<Mark st={s} word={LINE_WORD[s]} />{/if}{#if sub}<small>{sub}</small>{/if}</span>
      </li>
    {/each}
  </ul>
  <!-- a rule's reading is worked out from the treasury on Solana and CoinGecko's prices -->
  <Credit kind="price" />
</section>

<section class="sec">
  <header><h2 class="h2">Research on the treasury</h2><a class="more" href={`${base}/coins`}>Treasury research</a></header>
  {#if coins === undefined}
    <div class="skrows flat" aria-hidden="true"><div><span class="skel" style="width:20%"></span><span class="skel" style="width:40%"></span></div></div>
  {:else if coins === null}
    <p class="muted pad">Mandate could not read the treasury's coins just now. <a href={`${base}/coins`}>Open Treasury research</a> to try again.</p>
  {:else if !look.length}
    <p class="muted pad">{nCoins ? `No coin in the treasury needs a look. Mandate researches ${plural(nCoins, 'coin', 'coins')} here.` : 'The treasury holds no coin Mandate researches.'}</p>
  {:else}
    <ul class="rows tcoins">
      {#each look as r (r.mint)}
        <li class:brk={!!r.tie}><a href="/coin/{encodeURIComponent(r.mint)}"><b>{r.symbol || r.name}</b></a><span>{r.value_usd != null ? usd(r.value_usd) : 'No price'}</span><span>{#if r.tie}<b>{r.tie.line}</b>{:else}{r.tally}{/if}</span></li>
      {/each}
    </ul>
  {/if}
</section>

<section class="sec">
  <header><h2 class="h2">What happened in this team</h2><span class="by">Newest first</span></header>
  {#if acts === null}
    <p class="wait">Opening…</p>
  {:else if !acts.length}
    <p class="muted none">Nothing yet. The first line appears after the first check.</p>
  {:else}
    <ul class="rows tact">
      {#each acts as a (a.id)}
        {@const [st, word] = actMark(a)}
        <li><span class="t">{when(a.at)}</span><Mark {st} {word} /><span>{say(a.sentence, lines)}</span></li>
      {/each}
    </ul>
  {/if}
  <p class="note">Each fix and <a href={`${base}/rules`}>each rule</a> keep their own history.</p>
</section>
<Foot />

<style>
  .fixbox { margin-top: 28px; border: 1.5px solid var(--ink); border-radius: var(--r-lg); padding: 24px 28px; background: var(--sheet); display: grid; grid-template-columns: minmax(0, 1fr) 280px; gap: 32px; }
  .fixbox h3 { font: 500 26px/1.2 var(--serif); margin: 8px 0; }
  .fixbox .fixed-line { margin-top: 14px; }
  .fixbox .sm { font-size: 14px; }
  .fixbox .btns { margin-top: 14px; display: flex; gap: 8px; flex-wrap: wrap; }
  .seats { display: flex; gap: 8px; margin: 10px 0; flex-wrap: wrap; }
  .seats i { width: 26px; height: 26px; border-radius: 50%; border: 1.5px solid var(--ink); display: grid; place-items: center; }
  .seats i.on { background: var(--ink); color: var(--sheet); }
  .seats i :global(.ic) { width: 13px; height: 13px; stroke-width: 2.4; }
  .keyline { margin-top: 20px; }
  .keyline .btn { margin-left: 8px; vertical-align: baseline; }
  .rules > li { grid-template-columns: minmax(0, 1fr) 150px 190px; align-items: center; }
  .rules .r { font: 400 17px var(--serif); }
  .rules .r a { color: var(--ink); text-decoration: none; }
  .rules .r a:hover { text-decoration: underline; }
  .rules small { display: block; font: 400 13px var(--sans); color: var(--ink-3); }
  .rules li.brk { background: var(--red-wash); box-shadow: -12px 0 0 var(--red-wash), 12px 0 0 var(--red-wash); }
  .tact > li { grid-template-columns: 130px 170px minmax(0, 1fr); }
  .tact .t { color: var(--ink-3); font-size: 14px; }
  .none { padding: 16px 0; }
  @media (max-width: 860px) {
    .fixbox { grid-template-columns: 1fr; padding: 20px; }
    .rules > li, .tact > li { grid-template-columns: 1fr; gap: 6px; }
    .tact > li { gap: 4px; }
    .rules li.brk { box-shadow: -20px 0 0 var(--red-wash), 20px 0 0 var(--red-wash); }
    .keyline .btn { margin: 8px 0 0; display: flex; }
  }
  .pad { padding: 16px 0; }
  .skrows.flat { margin-top: 0; border-top: 0; }
  .tcoins > li { display: grid; grid-template-columns: 150px 130px 1fr; gap: 16px; padding: 14px 0; }
  .tcoins > li.brk { background: var(--red-wash); margin: 0 -12px; padding: 14px 12px; }
  @media (max-width: 860px) { .tcoins > li { grid-template-columns: 1fr; gap: 2px; } }
</style>
