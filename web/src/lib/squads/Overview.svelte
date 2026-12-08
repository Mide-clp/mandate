<!-- The Overview of one Squads, for every visitor. First the items that need attention.
     Then its vaults and their coins, who must sign, and its newest check-up.
     Members and vaults come from Solana. The rest comes from the newest check-up. The Overview never starts a check-up.
     A member of a kept team also sees the open suggestions and the broken rules. -->
<script lang="ts">
  import { app } from '$lib/state/app.svelte';
  import { ApiError, getCheckup, latestCheckup, type CheckupView } from '$lib/checkup';
  import { pct, short, tokens, usd } from '$lib/format';
  import { dd } from '$lib/desk';
  import { FIXED, gradeSt, getPolicy, getSuggestions, openSuggestions, teamAt, type Suggestion, type TeamAt } from './team';
  import { getChainProposals, getMembers, getVaults, type Members, type Vaults } from './one';
  import type { Policy } from '$lib/types';
  import type { St } from '$lib/kit/icons';
  import Mark from '$lib/kit/Mark.svelte';
  import Icon from '$lib/kit/Icon.svelte';
  import Foot from '$lib/kit/Foot.svelte';
  import Credit from '$lib/research/Credit.svelte';

  let { address }: { address: string } = $props();
  const base = $derived(`/check/${encodeURIComponent(address)}`);

  let m = $state<Members | null>(null);
  let mErr = $state('');
  let v = $state<Vaults | null | undefined>(undefined);
  let cu = $state<CheckupView | null | undefined>(undefined);
  let team = $state<TeamAt | null>(null);
  let policy = $state<Policy | null>(null);
  let sugg = $state<Suggestion[]>([]);
  let chainWaiting = $state(0);
  let turn = $state(0);
  $effect(() => {
    const a = address;
    void turn;
    const who = app.wallet ?? '';
    m = null;
    mErr = '';
    v = undefined;
    cu = undefined;
    team = null;
    policy = null;
    sugg = [];
    chainWaiting = 0;
    getMembers(a, who).then(
      (x) => {
        if (a !== address) return;
        m = x;
        if (x.you_member) getChainProposals(a).then((p) => a === address && (chainWaiting = p.counts.waiting), () => {});
      },
      (e) => a === address && (mErr = e instanceof ApiError && e.sentence ? e.sentence : 'Mandate could not read this Squads from Solana just now.')
    );
    getVaults(a).then((x) => a === address && (v = x), () => a === address && (v = null));
    latestCheckup(a)
      .then((l) => (l?.id && l.status === 'ready' ? getCheckup(l.id) : null))
      .then((c) => a === address && (cu = c), () => a === address && (cu = null));
    teamAt(a).then((t) => {
      if (a !== address || !t) return;
      team = t;
      getPolicy(t.id).then((p) => a === address && (policy = p), () => {});
      getSuggestions(t.id).then((ss) => a === address && (sugg = ss), () => {});
    }, () => {});
  });

  const rep = $derived(cu?.report ?? null);
  const opened = $derived(openSuggestions(sugg));
  const brokenRules = $derived((policy?.lines ?? []).filter((l) => l.state === 'breached'));
  type Need = { st: St; head: string; line: string; href: string; go: string };
  const needs = $derived.by<Need[]>(() => {
    const out: Need[] = [];
    // A broken rule first, then the suggestion. Each has its own line.
    // A rule's own suggestion opens from the rule's line. With none, the line says the core's reason.
    for (const l of brokenRules)
      out.push(l.suggestion_id != null
        ? { st: 'broken', head: 'A rule is broken', line: `${l.sentence.replace(/\.?$/, '.')} A change is suggested for it.`, href: `${base}/suggestions/${l.suggestion_id}`, go: 'See the suggestion' }
        : { st: 'broken', head: 'A rule is broken', line: `${l.sentence.replace(/\.?$/, '.')}${l.no_suggestion ? ' ' + l.no_suggestion : ''}`, href: `${base}/rules?r=${l.number}`, go: 'Open the rule' });
    const ruleIds = new Set(brokenRules.map((l) => l.suggestion_id).filter((x) => x != null));
    for (const s of opened.filter((s) => !ruleIds.has(s.id))) out.push({ st: 'out', head: 'A change is suggested', line: `${s.title.replace(/\.?$/, '.')} A member proposes it in Squads.`, href: `${base}/suggestions/${s.id}`, go: 'See the suggestion' });
    if (chainWaiting) out.push({ st: 'out', head: chainWaiting === 1 ? 'A proposal waits for your signers' : `${chainWaiting} proposals wait for your signers`, line: 'Your team made it in Squads; your signers approve it there.', href: `${base}/suggestions`, go: 'See proposals' });
    for (const p of rep?.parts ?? []) if (p.grade === 'work') out.push({ st: 'broken', head: `${p.name} needs work`, line: p.line, href: `${base}/checkup`, go: 'Open the check-up' });
    return out;
  });
  const head = $derived.by(() => {
    if (!m) return '';
    // with no check-up yet, Mandate cannot say nothing needs attention
    if (!needs.length) return rep ? 'Nothing needs attention.' : cu === null ? 'Not checked yet. Run a check-up to see what needs attention.' : '';
    const n = needs[0];
    if (needs.length === 1) return `${n.head}.`;
    return `${n.head}, and ${needs.length - 1} more ${needs.length === 2 ? 'thing needs' : 'things need'} attention.`;
  });
  const checkedOn = $derived(rep ? dd(rep.as_of) : '');
  const PARTS = ['signing', 'money', 'runway', 'days'];
  const SWORD: Record<Suggestion['state'], string> = { open: 'Open', done: 'Done', dismissed: 'Dismissed' };
  // A small amount of a coin never shows as "0". Under 0.01, it has two significant figures (0.00042 SOL).
  const amt = (n: number) => (n > 0 && n < 0.01 ? String(Number(n.toPrecision(2))) : tokens(n));
  const coinsLine = (cs: Vaults['vaults'][number]['coins']) => cs.slice(0, 3).map((c) => `${c.amount != null ? amt(c.amount) + ' ' : ''}${c.symbol || short(c.mint)}`).join(' · ');
</script>

<svelte:head><title>{m?.name || 'Squads'} {short(address)} · Mandate</title><meta name="robots" content="noindex, nofollow" /></svelte:head>

{#if mErr}
  <header class="ph">
    <p class="eyebrow"><a href="/check?all=1">Squads</a> · <span class="mono">{short(address)}</span></p>
    <h1 class="h1">{mErr.split(/(?<=\.)\s+/)[0]}</h1>
    <p class="lede">{mErr.split(/(?<=\.)\s+/).slice(1).join(' ') || 'Nothing was changed. Try again in a minute.'}</p>
    <p class="act"><button class="btn go" onclick={() => turn++}>Try again</button><a class="btn" href={`${base}/checkup`}>Open the check-up</a></p>
  </header>
  <Foot />
{:else if !m}
  <header class="ph" aria-busy="true"><p class="eyebrow">Squads · <span class="mono">{short(address)}</span></p><h1 class="h1"><span class="skel h" aria-hidden="true"></span><span class="vh">Reading this Squads from Solana</span></h1><p class="lede">Reading this Squads from Solana…</p></header>
  <div class="skrows" aria-hidden="true">{#each [0, 1, 2] as i (i)}<div><span class="skel" style="width:{[18, 24, 15][i]}%"></span><span class="skel" style="width:{[42, 35, 48][i]}%"></span></div>{/each}</div>
{:else}
  <header class="ph">
    <p class="eyebrow"><a href="/check?all=1">Squads</a> · <span class="mono">{short(m.multisig)}</span> · {m.read_words.replace(/^Read/, 'read')}</p>
    <h1 class="h1">{head || 'Reading what needs attention…'}</h1>
    <p class="lede">{m.sentence} {m.time_lock_words}</p>
  </header>

  <div class="kpis" style="--n:3">
    <div>
      <span class="lab">Total value</span>
      <p class="v">{#if v === undefined}<span class="skel" style="width:6ch"></span>{:else if v?.total_usd != null}{usd(v.total_usd)}{:else}<span class="muted">Not known</span>{/if}</p>
      <p class="s">{v === undefined ? 'Reading the vaults…' : v ? v.sentence : 'Mandate could not read the vaults just now.'}</p>
    </div>
    <div>
      <span class="lab">Signers</span>
      <p class="v">{m.threshold} <small>of {m.voters} must approve</small></p>
      <p class="s"><a href={`${base}/members`}>{m.members_count} {m.members_count === 1 ? 'member' : 'members'}</a></p>
    </div>
    <div>
      <span class="lab">Check-up</span>
      {#if cu === undefined}<p class="v"><span class="skel" style="width:6ch"></span></p>
      {:else if rep}<p class="v ck"><Mark st={rep.verdict.need_work ? 'broken' : rep.verdict.could_not_check ? 'unknown' : 'holds'} word={rep.verdict.need_work ? `${rep.verdict.need_work} ${rep.verdict.need_work === 1 ? 'part needs' : 'parts need'} work` : 'No part needs work'} /></p><p class="s">Read on {checkedOn} · <a href={`${base}/checkup`}>Open it</a></p>
      {:else}<p class="v"><span class="muted">Not checked yet</span></p><p class="s"><a href={`${base}/checkup`}>Check it now</a></p>{/if}
    </div>
  </div>

  <section class="sec">
    <header><h2 class="h2">What needs attention</h2><span class="by">{m.read_words}</span></header>
    {#if needs.length}
      <ul class="rows need">
        {#each needs as n, i (i)}
          <li class:brk={n.st === 'broken'}><span><Mark st={n.st} word={n.head} /></span><span class="say">{n.line}</span><a class="more" href={n.href}>{n.go}<Icon name="right" /></a></li>
        {/each}
      </ul>
    {:else if cu === undefined}
      <p class="muted pad">Reading the check-up…</p>
    {:else}
      <p class="muted pad">{rep ? `Nothing needs attention. The check-up of ${checkedOn} found nothing to change.` : 'Not checked yet. Run a check-up to see what needs attention.'}</p>
    {/if}
  </section>

  {#if team && sugg.length}
    <section class="sec">
      <header><h2 class="h2">Recent suggestions</h2><a class="more" href={`${base}/suggestions`}>Every suggestion</a></header>
      <ul class="rows fixes">
        {#each [...sugg].sort((x, y) => y.created_at.localeCompare(x.created_at)).slice(0, 5) as f (f.id)}
          <a href={`${base}/suggestions/${f.id}`}><span class="fno"><b>Suggestion {f.id}</b><small>{dd(f.created_at)}</small></span><span class="say">{f.title.replace(/\.?$/, '.')}</span><span class="fst">{SWORD[f.state]}<Icon name="right" /></span></a>
        {/each}
      </ul>
    </section>
  {/if}

  <section class="sec">
    <header><h2 class="h2">Vaults</h2><span class="by">{v?.total_usd != null ? `${usd(v.total_usd)} in all` : ''}</span></header>
    {#if v === undefined}
      <div class="skrows" aria-hidden="true">{#each [0, 1] as i (i)}<div><span class="skel" style="width:20%"></span><span class="skel" style="width:40%"></span></div>{/each}</div>
    {:else if !v}
      <p class="muted pad">Mandate could not read the vaults just now. <button class="btn sm" onclick={() => turn++}>Try again</button></p>
    {:else}
      <ul class="rows vaults">
        {#each v.vaults as x (x.index)}
          <li>
            <span class="vn"><b>{x.name}</b><small class="mono">{short(x.address)}</small></span>
            <span class="vc">{#if x.state !== 'ok'}<span class="muted">{x.sentence}</span>{:else if x.coins.length}{coinsLine(x.coins)}{#if x.coins.length > 3 || x.more}<small>and {x.coins.length - Math.min(3, x.coins.length) + x.more} more</small>{/if}{:else}<span class="muted">No coins</span>{/if}</span>
            <span class="vv"><b>{x.total_usd != null ? usd(x.total_usd) : ''}</b>{#if x.share != null && v.vaults.length > 1}<small>{pct(x.share, 0)} of the treasury</small>{/if}</span>
          </li>
        {/each}
      </ul>
      <p class="note"><a href={`${base}/coins`}>See the treasury's coins and their research</a></p>
    {/if}
  </section>

  <section class="sec">
    <header><h2 class="h2">Who must sign</h2><a class="more" href={`${base}/members`}>See members</a></header>
    <dl class="kv">
      <dt>Threshold</dt><dd>{m.sentence}</dd>
      <dt>Time lock</dt><dd>{m.time_lock_words}</dd>
      <dt>Settings</dt><dd>{m.settings_words}</dd>
    </dl>
  </section>

  <section class="sec">
    <header><h2 class="h2">The check-up</h2>{#if rep}<span class="by">Read from Solana {rep.as_of_words}</span>{/if}</header>
    {#if rep}
      <ul class="rows parts">
        {#each PARTS as id (id)}
          {@const p = rep.parts.find((x) => x.id === id)}
          {#if p}<li><span class="pn">{p.name}</span><span>{#if p.grade === 'days'}<Mark st="holds" word="Checked" />{:else}<Mark st={gradeSt(p.grade)} word={p.grade_words} />{/if}</span></li>{/if}
        {/each}
      </ul>
      <p class="act"><a class="btn" href={`${base}/checkup`}>Open the check-up</a></p>
    {:else if cu === null}
      <p class="muted pad">Nobody has checked this Squads yet.</p>
      <p class="act"><a class="btn go" href={`${base}/checkup`}>Check it now</a></p>
    {/if}
  </section>

  <p class="fixed-line fx">{FIXED}</p>
  {#if v?.total_usd != null}<Credit kind="price" />{/if}
  <Foot />
{/if}

<style>
  .act { margin-top: 16px; display: flex; gap: 10px; flex-wrap: wrap; }
  .pad { padding: 16px 0 4px; }
  .ck { font-size: 20px; padding-top: 6px; }
  .need > li { grid-template-columns: 280px minmax(0, 1fr) auto; }
  .need > li.brk { background: var(--red-wash, transparent); margin: 0 -12px; padding-left: 12px; padding-right: 12px; }
  .need .say { font: 400 17px/1.45 var(--serif); }
  .need :global(.mk) { white-space: normal; align-items: flex-start; }
  .need :global(.mk .ic) { flex: none; margin-top: 3px; }
  .more { display: inline-flex; gap: 6px; align-items: center; white-space: nowrap; }
  .vaults > li { grid-template-columns: 200px minmax(0, 1fr) 180px; }
  .vaults small, .vn small { display: block; color: var(--ink-3); font-size: 13px; margin-top: 2px; }
  .vn b { font-weight: 600; }
  .vv { text-align: right; }
  .vv b { font: 500 20px var(--serif); }
  .kv { display: grid; grid-template-columns: 160px minmax(0, 1fr); margin: 0; }
  .kv dt, .kv dd { padding: 14px 0; border-bottom: 1px solid var(--rule); margin: 0; }
  .kv dt { color: var(--ink-3); font-size: 14px; }
  .kv dd { font: 400 17px/1.45 var(--serif); }
  .parts > li { grid-template-columns: 220px 1fr; }
  .fixes > a { grid-template-columns: 140px minmax(0, 1fr) auto; }
  .fixes small { display: block; color: var(--ink-3); font-size: 13px; }
  .fixes .say { font: 400 17px/1.45 var(--serif); }
  .fst { display: inline-flex; gap: 6px; align-items: center; white-space: nowrap; color: var(--ink-2); font-size: 14px; }
  .pn { font: 500 18px var(--serif); }
  .fx { margin-top: 40px; }
  @media (max-width: 860px) {
    .need > li, .vaults > li, .parts > li, .fixes > a { grid-template-columns: 1fr; gap: 6px; }
    .vv { text-align: left; }
    .kv { grid-template-columns: 1fr; }
    .kv dt { border-bottom: 0; padding-bottom: 0; }
  }
</style>
