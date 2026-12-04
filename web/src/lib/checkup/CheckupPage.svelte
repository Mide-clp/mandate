<!-- S15 Check-up. Public, no sign-in, never indexed. The verdict, "The check-up in four lines", each part opened
     (Signing setup, Money, Runway, If this day happened again), The fix, the "Keep this checked every hour" band, then
     "Watch this for us" and "See the fix". Every figure is dotted and opens where it came from, in the check-up's own
     scope. States: starting (from the front door's ?a=), loading with the 5 reads, ready, partial, plain wallet,
     shared (/r/{token}, and the maker's view of a shared link), failed, notfound and limit. -->
<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { goto } from '$app/navigation';
  import { ApiError } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { Evidence, setEvidence } from '$lib/state/evidence.svelte';
  import type { FactFull } from '$lib/types';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Fig from '$lib/ui/Fig.svelte';
  import Help from '$lib/ui/Help.svelte';
  import Banner from '$lib/ui/Banner.svelte';
  import Dialog from '$lib/ui/Dialog.svelte';
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import FourLines from './FourLines.svelte';
  import Grade from './Grade.svelte';
  import { day, hhmm, pct, short, tokens, usd } from '$lib/format';
  import {
    MARKET_DAYS, READS, about, factsBase, fid, follow, fv, getShared, isEmpty, isPartial, isWallet, joinAnd, keep, looksLikeAddress, parts, readsDone,
    retryPart, sampleAddresses, share, startCheckup, stopSharing, verdict, makerSecret, type CheckupView, type Figure, type GradeKey, type Holding, type Part
  } from '$lib/checkup';

  let { id = null, address = null, token = null }: { id?: string | null; address?: string | null; token?: string | null } = $props();

  // svelte-ignore state_referenced_locally
  const ev = new Evidence(factsBase(id ?? token ?? 'none'));
  setEvidence(ev);

  type Err = { kind: 'failed' | 'notfound' | 'limit' | 'badinput' | 'nolink'; line: string; sub: string };
  let cu = $state<CheckupView | null>(null);
  let err = $state<Err | null>(null);
  let sharedLink = $state<{ token: string; views: number | null; canStop: boolean } | null>(null);
  let dialog = $state<'share' | 'unshare' | null>(null);
  let said = $state('');
  let busy = $state('');
  let fixEl = $state<HTMLElement | null>(null);
  let flash = $state(false);
  const shared = $derived(!!token);
  const sq = $derived(sampleAddresses(app.mode).squads);

  function fail(e: unknown) {
    if (e instanceof ApiError && e.code === 'checkup_limit') {
      const [first, ...rest] = e.sentence.split(/(?<=\.)\s+/);
      err = { kind: 'limit', line: first, sub: rest.join(' ') };
    } else if (e instanceof ApiError && e.code === 'bad_address') err = { kind: 'badinput', line: 'This is not a Solana address.', sub: e.sentence };
    else if (e instanceof ApiError && e.code === 'no_checkup') err = { kind: 'nolink', line: 'There is no check-up at this link.', sub: 'Check it was copied whole, or check the address again.' };
    else err = { kind: 'failed', line: 'Mandate could not read this address just now.', sub: e instanceof ApiError ? e.sentence : 'Nothing was saved, and this did not count against your check-ups. Try again in a minute.' };
  }
  let stop: (() => void) | undefined;
  function watch(cid: string) {
    stop?.();
    ev.team = factsBase(cid);
    stop = follow(cid, (v) => (cu = v), fail, shared ? getShared : undefined);
  }
  onMount(() => {
    if (token) watch(token);
    else if (id) watch(id);
    else if (address) {
      if (!looksLikeAddress(address) && !(import.meta.env.DEV && address.startsWith('fixture'))) err = { kind: 'badinput', line: 'This is not a Solana address.', sub: 'A Solana address is 32 to 44 letters and numbers. Check it was copied whole.' };
      else startCheckup(address).then((r) => goto(keep(`/checkup/${r.id}`), { replaceState: true }), fail);
    }
    return () => stop?.();
  });
  // a new id (after Check it again) follows the new check-up
  let followed = '';
  $effect(() => {
    const k = token ?? id ?? '';
    if (k && followed && k !== followed) {
      cu = null;
      err = null;
      sharedLink = null;
      watch(k);
    }
    followed = k;
  });

  const rep = $derived(cu?.status === 'ready' ? cu.report : null);
  $effect(() => {
    if (rep && isEmpty(rep)) err = { kind: 'notfound', line: 'There is nothing to check at this address.', sub: 'It is not a Squads, and it holds no tokens Mandate can price. If you copied it from the Squads app, copy the address under Settings, then paste it again.' };
    if (cu?.status === 'could_not_finish') err = { kind: 'failed', line: 'Mandate could not read this address just now.', sub: cu.sentence || 'Nothing was saved, and this did not count against your check-ups. Try again in a minute.' };
  });
  const loading = $derived(!err && !rep);
  const wallet = $derived(rep ? isWallet(rep) : cu?.kind === 'wallet');
  const partial = $derived(rep ? isPartial(rep) : false);
  const ps = $derived(rep ? parts(rep) : []);
  const vd = $derived(rep ? verdict(rep, ps) : null);
  const holder = $derived(wallet ? 'wallet' : 'treasury');
  const addrNow = $derived(rep?.address ?? cu?.address ?? address ?? '');
  const done = $derived(cu ? (cu.status === 'ready' ? 5 : readsDone(cu.step)) : 0);
  const kindWord = $derived(cu?.kind === 'wallet' ? 'wallet ' : cu?.kind?.startsWith('squads') ? 'Squads ' : '');
  const title = $derived(addrNow ? `Check-up of ${short(addrNow)} · Mandate` : 'Check-up · Mandate');

  // facts the page knows itself: the published standard, BlockSec's report, and the signing rows worked out from Solana
  $effect(() => {
    const s = rep?.setup;
    if (!s) return;
    const base = { name: '', subject_label: '', value: null, text_value: null, unit: '', as_of: rep!.as_of, fetched_at: null, response_hash: null, json_path: null, worked: null, parents: [], recorded: false, slot: null };
    const t = s.grade.tier;
    const local = (f: Partial<FactFull> & { id: number }) => ev.register({ ...base, label: '', display: '', source: 'derived', endpoint: null, formula: null, ...f } as FactFull);
    local({ id: -1, label: 'What the standard asks', display: `At least ${t.min_threshold} of ${t.min_signers}`, formula: `Solana Operational Security Standard, Squads page: ${t.name} needs at least ${t.min_threshold} of ${t.min_signers}; never 1 of N.`, source: 'standard', endpoint: s.grade.source_url.replace(/^https?:\/\//, '') });
    local({ id: -2, label: "Drift's setup", display: '2 of 5, no time lock', formula: 'As reported by BlockSec after the loss on 1 April 2026.', source: 'report', endpoint: 'blocksec.com/blog/drift-protocol-incident-multisig-governance-compromise-via-durable-nonce-exploitation' });
    const row = (k: string) => s.grade.rows.find((r) => r.key === k);
    [['threshold', -3, 'solana_rpc'], ['spare', -4, 'derived'], ['timelock', -5, 'solana_rpc'], ['config', -6, 'solana_rpc'], ['limits', -7, 'solana_rpc']].forEach(([k, i, src]) => {
      const r = row(k as string);
      if (r) local({ id: i as number, label: r.what, display: r.here, formula: r.formula, source: src as string });
    });
  });
  const rowFact = (k: string) => {
    const s = rep?.setup;
    if (!s) return null;
    if (k === 'threshold') return fid(s.threshold) ?? -3;
    if (k === 'timelock') return fid(s.time_lock) ?? -5;
    return ({ spare: -4, config: -6, limits: -7 } as Record<string, number>)[k] ?? null;
  };
  const rowGrade = (g: string, k: string): GradeKey => (g === 'unknown' ? (k === 'people' ? 'none' : 'unknown') : (g as GradeKey));

  // the treasury as one bar: the largest token first, the slice over the suggested limit in red
  const bar = $derived.by(() => {
    if (!rep) return null;
    const m = rep.money, lg = m.largest, lim = m.limits.largest_share * 100;
    const hs = m.holdings.filter((h) => h.share?.value != null).sort((a, b) => (b.symbol === lg?.symbol ? 1 : 0) - (a.symbol === lg?.symbol ? 1 : 0) || b.share!.value! - a.share!.value!);
    return { lim, hs: hs.map((h) => ({ sym: h.symbol, p: h.share!.value! * 100, over: lg?.above && h.symbol === lg.symbol ? h.share!.value! * 100 - lim : 0 })) };
  });
  const note = (h: Holding) => {
    const m = rep!.money;
    if (m.largest?.above && h.symbol === m.largest.symbol) return `Over the ${pct(m.limits.largest_share, 0)} Mandate suggests`;
    if (h.value == null && m.unpriced.includes(h.symbol)) return h.flag_sentence || 'No price from CoinGecko. Left out of the total';
    return h.flag_sentence ?? '';
  };
  const daysCol = $derived(!!rep?.money.holdings.some((h) => h.days_to_sell !== undefined));
  const sellDays = (f: Figure | null | undefined) => (f?.value == null ? '' : f.value < 1 ? 'Within a day' : fv(f));
  const pos = (m: number) => Math.max(0, Math.min(100, (m / 18) * 100));
  const move = (f: Figure | null) => (f?.value == null ? null : f.value === 0 ? '0%' : String.fromCharCode(0x2212) + Math.abs(f.value).toFixed(1) + '%');

  async function toFix() {
    await tick();
    const f = fixEl;
    if (!f) return;
    f.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start' });
    flash = false;
    await tick();
    flash = true;
  }
  const watchUs = () => app.openSignIn(); // TODO S16: Watch this for us (watch.html) replaces the sign-in dialog
  async function again(part = '') {
    if (!cu && !addrNow) return;
    busy = part || 'all';
    try {
      const r = part && cu ? await retryPart(cu, part) : await startCheckup(addrNow);
      if (r.id === (id ?? token)) watch(r.id);
      else goto(keep(`/checkup/${r.id}`));
    } catch (e) {
      fail(e);
    } finally {
      busy = '';
    }
  }
  async function makeLink() {
    if (!cu) return;
    try {
      const s = await share(cu.id);
      await navigator.clipboard?.writeText(`${location.origin}/r/${s.token}`).catch(() => {});
      sharedLink = s;
      said = 'Link copied. Anyone with it can see this report.';
    } catch (e) {
      said = e instanceof ApiError ? e.sentence : 'The link could not be made just now. Try again.';
    }
    dialog = null;
  }
  async function unshare() {
    if (!cu) return;
    try {
      await stopSharing(cu.id);
      sharedLink = null;
      if (cu.share) cu = { ...cu, share: null };
      said = 'Sharing stopped. The link no longer opens this report.';
    } catch (e) {
      said = e instanceof ApiError ? e.sentence : 'Sharing could not be stopped just now. Try again.';
    }
    dialog = null;
  }
  const shareNow = $derived(cu?.share ?? sharedLink);
  const isMaker = $derived(!!cu && (!!makerSecret(cu.id) || !!cu.share || import.meta.env.DEV));
  onMount(() => {
    if (location.hash === '#fix') setTimeout(toFix, 400);
  });
  const href = (p: Part) => `#${p.id}`;
  const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
</script>

<svelte:head><meta name="robots" content="noindex, nofollow" /></svelte:head>

{#snippet actions()}
  {#if err}
    {#if err.kind === 'failed'}<button class="btn lg" disabled={!!busy} onclick={() => again()}><Icon name="refresh" />Check it again</button>
    {:else if err.kind === 'limit' && sq}<a class="btn lg" href={keep(`/checkup?a=${encodeURIComponent(sq)}`)}><Icon name="eye" />See the sample check-up</a>
    {:else}<a class="btn lg" href={keep('/')}><Icon name="look" />Check another address</a>{/if}
  {:else if rep && shared}
    <a class="btn lg" href={keep('/')}><Icon name="look" />Check your own Squads</a>
  {:else if rep}
    {#if rep.fix}<a class="btn alt lg" href="#fix" onclick={(e) => (e.preventDefault(), toFix())}><Icon name="pen" />See the fix</a>{/if}
    <button class="btn lg" onclick={watchUs}><Icon name="eye" />Watch this for us</button>
  {/if}
{/snippet}

{#snippet sec(p: Part, body: import('svelte').Snippet)}
  <section class="sheet part" id={p.id} aria-label={p.name}><div class="bar"><span>{p.name} <Help label={p.name} /></span><Grade g={p.g} /></div><div class="in">{@render body()}</div></section>
{/snippet}
{#snippet wait(name: string)}
  <section class="sheet part" aria-busy="true"><div class="bar"><span>{name}</span></div><div class="sk"><span class="skel" style="width:40%;height:20px"></span><span class="skel" style="width:70%;height:14px"></span><span class="skel" style="height:40px"></span></div></section>
{/snippet}

<PublicFrame title={title}>
  <Screen title="Check-up" sample={false} pin={!!rep}
    verdict={err ? err.line : rep && vd ? vd.line : `Checking ${kindWord}${short(addrNow)}.`}
    sub={err ? err.sub : rep && vd ? vd.sub : cu?.step === 'waiting' && cu.step_sentence ? cu.step_sentence : 'The report appears as soon as it is ready. This takes about a minute. You can leave this page and come back to this link.'}
    acts={err || rep ? actions : undefined}>
    {#snippet notices()}
      {#if shared && rep}
        <Banner kind="demo" icon="link"><b>Shared check-up.</b> Figures from {day(rep.as_of)}, {hhmm(rep.as_of)} UTC, not updating. Only people with this link can see it; it is not listed or searchable.
          {#snippet action()}<button class="btn sm alt" disabled={!!busy} onclick={() => again()}>Check it again now</button>{/snippet}</Banner>
      {:else if rep?.sample && rep.banner && !err}
        <Banner kind="demo" icon="eye"><b>Sample data.</b> {rep.banner.replace(/^Sample data\.\s*/, '')}</Banner>
      {/if}
    {/snippet}

    {#if err}
      {#if err.kind === 'limit' || err.kind === 'notfound'}
        <div class="below"><section class="sheet"><div class="bar"><span>{err.kind === 'limit' ? 'Why there is a limit' : 'What Mandate tried'}</span></div>
          <div class="pad"><p class="say">{err.kind === 'limit' ? 'The limit keeps the free check-up running for everyone. Check-ups you already ran, and shared links, still open.' : 'Mandate read the address on Solana. It is a plain address with no tokens, and no Squads points at it. A Squads address and its treasury address both work; either one finds the other.'}</p></div></section></div>
      {/if}
    {:else}
      <div class="meta">
        {#if rep}
          {#if rep.kind === 'wallet'}<span>Wallet <span class="addr">{short(rep.address)}</span></span>
          {:else}<span>Squads <span class="addr">{short(rep.multisig ?? rep.address)}</span></span><span>Treasury <span class="addr">{short(rep.vault)}</span></span>{/if}
          {#if rep.money.total}<span><Fig id={fid(rep.money.total)} text={usd(rep.money.total.value)} /> {rep.money.unpriced.length ? `priced, ${joinAnd(rep.money.unpriced)} left out` : `in the ${holder}`}</span>{/if}
          <span>Checked {day(rep.as_of)}, {hhmm(rep.as_of)} UTC</span>
        {:else if addrNow}<span>{kindWord ? cap(kindWord) : ''}<span class="addr">{short(addrNow)}</span></span>{/if}
        <span class="sp"></span>
        {#if rep && !shared && isMaker}
          {#if shareNow}
            <span class="shared"><Icon name="link" />Shared{#if shareNow.views != null} · {shareNow.views} {shareNow.views === 1 ? 'view' : 'views'}{/if}</span>
            {#if cu?.share || sharedLink?.canStop}<button class="link" onclick={() => (dialog = 'unshare')}>Stop sharing</button>{/if}
          {:else}<button class="btn alt sm" onclick={() => (dialog = 'share')}><Icon name="link" />Copy a link to this report</button>{/if}
        {/if}
      </div>
      <p class="sr-only" role="status">{said}</p>
      {#if said}<p class="said" aria-hidden="true">{said}</p>{/if}

      <section class="sheet" aria-label="The check-up in four lines">
        <div class="bar"><span>The check-up in four lines <Help label="The check-up in four lines" /></span></div>
        {#if rep}<FourLines parts={ps} {href} />
        {:else}<FourLines parts={[{ id: 'signing', name: 'Signing setup', g: 'good', line: '', say: '' }, { id: 'money', name: 'Money', g: 'good', line: '', say: '' }, { id: 'runway', name: 'Runway', g: 'good', line: '', say: '' }, { id: 'days', name: 'If this day happened again', g: 'good', line: '', say: '' }]} href={() => '#'} pending={['signing', 'money', 'runway', 'days']} />{/if}
      </section>

      {#if loading}
        <section class="sheet" style="margin-top:var(--s4)" aria-label="What Mandate is doing">
          <div class="bar"><span>What Mandate is doing <Help label="What Mandate is doing" /></span><span class="faint" style="font-weight:500">{done} of 5 done</span></div>
          <div class="prog">
            {#each READS as [a, b], i (a)}
              {@const st = i < done ? 'done' : i === done ? 'run' : ''}
              <div class={st}><i>{#if i < done}<Icon name="check" />{/if}</i><b>{wallet && i === 0 ? 'Read the address from Solana' : a}</b><small>{i === 4 ? 'Not checked yet' : i === done && cu?.step_sentence && cu.step !== 'waiting' ? cu.step_sentence : b}</small></div>
            {/each}
          </div>
          <p class="prog-foot">{#if cu?.step === 'waiting' && cu.waiting}{cu.waiting} {cu.waiting === 1 ? 'check-up is' : 'check-ups are'} ahead of this one. {/if}Mandate reads only what anyone can see on Solana and CoinGecko. It never asks for a key.</p>
        </section>
        <div class="below">{@render wait('Signing setup')}{@render wait('Money')}{@render wait('Runway')}{@render wait('If this day happened again')}</div>
      {:else if rep}
        {@const m = rep.money}
        {@const lg = m.largest}
        {@const rw = rep.runway}
        <div class="below">
          <!-- 1. Signing setup -->
          {#snippet signing()}
            {#if wallet || !rep.setup}
              <p class="lead2">One key signs alone.</p>
              <p>A plain wallet has one key, so whoever holds it can move everything. Mandate grades signing only for a Squads. The Solana security standard asks that a team's money never sit behind one key.</p>
              <div class="tray"><span class="lab">If this is a team's money</span><p class="say">Move it into a Squads with at least 2 of 3 signers, then check that Squads here.</p></div>
            {:else}
              {@const s = rep.setup}
              {@const g = s.grade}
              <p class="lead2"><Fig id={rowFact('threshold')} text="{fv(s.threshold)} of {fv(s.signers)}" /> signatures, <Fig id={rowFact('timelock')} text={s.time_lock.value ? 'a time lock of ' + (g.rows.find((r) => r.key === 'timelock')?.here ?? '').toLowerCase() : 'no time lock'} />.</p>
              {#if (s.threshold.value ?? 0) <= 1}<p>{g.say}</p>
              {:else}<p>For a treasury of {#if m.total}<Fig id={fid(m.total)} text={usd(m.total.value)} />{:else}{g.tier.name}{/if}, the Solana security standard asks for <Fig id={-1} text="at least {g.tier.min_threshold} of {g.tier.min_signers}" />.</p>{/if}
              {#if g.drift}
                {@const [what, rest] = g.drift.split(/ (?=is how)/)}
                <div class="drift"><Icon name="shield" /><span><b>Like Drift.</b> <Fig id={-2} text={what} /> {rest}</span></div>
              {/if}
              <div class="rows" role="table" aria-label="Signing setup against the standard">
                <div class="r h" role="row"><span role="columnheader">What</span><span role="columnheader">This Squads</span><span role="columnheader">The standard asks</span><span role="columnheader">Result</span></div>
                {#each g.rows as r (r.key)}
                  <div class="r" role="row"><span role="cell">{r.what}</span><span role="cell">{#if rowFact(r.key) != null}<Fig id={rowFact(r.key)} text={r.here} />{:else}{r.here}{/if}</span><span class="std" role="cell">{r.standard}</span><span role="cell"><Grade g={rowGrade(r.grade, r.key)} shown /></span></div>
                {/each}
              </div>
              {#if g.change.length}
                <div class="tray"><span class="lab">What to change in Squads <Help label="What to change in Squads" /></span><ol class="steps3">{#each g.change as c (c)}<li>{c}</li>{/each}</ol>
                  <p class="note2">Your signers make these changes in Squads. Mandate does not propose changes to who can sign. <a class="ext" href={g.source_url} target="_blank" rel="noopener noreferrer">Read the Solana security standard</a></p></div>
              {/if}
            {/if}
          {/snippet}
          {@render sec(ps[0], signing)}

          <!-- 2. Money -->
          {#snippet money()}
            {#if !m.prices_known || !lg}
              <p class="lead2">The tokens could not be priced.</p>
              <p>{m.sentence || 'CoinGecko did not answer, so the tokens have amounts but no values.'}</p>
            {:else}
              <p class="lead2"><Fig id={fid(lg.share)} text={fv(lg.share)} />{m.unpriced.length ? ' of what could be priced is in one token, ' : ' is in one token, '}{lg.symbol}.</p>
              <p>{#if m.unpriced.length}{joinAnd(m.unpriced)} had no price from CoinGecko, so the shares leave {m.unpriced.length === 1 ? 'it' : 'them'} out. {/if}Mandate suggests no token above {pct(m.limits.largest_share, 0)} of the {holder}.{#if m.exit?.known && m.exit.price_move}{' '}Selling a quarter of the {m.exit.symbol} would move its price <Fig id={fid(m.exit.price_move)} text={about(m.exit.price_move)} />.{/if}</p>
            {/if}
            {#if bar && bar.hs.length}
              <div class="tbar" role="img" aria-label="The {holder} as one bar: {bar.hs.map((h) => `${h.sym} ${h.p.toFixed(1)}%`).join(', ')}. Suggested limit {bar.lim.toFixed(0)}%.">
                <div class="lim" style="left:{bar.lim}%"><span>Suggested limit {bar.lim.toFixed(0)}%</span></div>
                <div class="blocks">
                  {#each bar.hs as h (h.sym)}
                    {#if h.over > 0}<span class="blk" style="flex:0 0 calc({bar.lim}% - 3px)"></span><span class="blk over" style="flex:0 0 calc({h.over}% - 3px)"></span>
                    {:else}<span class="blk" style="flex:1 1 {h.p}%"></span>{/if}
                  {/each}
                </div>
                <div class="labs">{#each bar.hs as h (h.sym)}<span class:tiny={h.p < 10} style="flex:{h.over > 0 ? `0 0 calc(${h.p}% - 3px)` : `1 1 ${h.p}%`}"><b>{h.sym}</b>{h.p.toFixed(1)}%</span>{/each}</div>
              </div>
            {/if}
            <table class="tbl tok"><thead><tr><th>Token <Help label="Token" /></th><th class="num">Value</th><th class="num">Share of the {holder} <Help label="Share of the {holder}" /></th>{#if daysCol}<th class="num hide-p">Days to sell <Help label="Days to sell" /></th>{/if}<th class="hide-p">Note</th></tr></thead>
              <tbody>
                {#each m.holdings as h (h.mint)}
                  <tr><td><b>{h.symbol}</b></td><td class="num">{#if h.value == null}<span class="faint">Not known</span>{:else}<Fig id={fid(h.value)} text={usd(h.value.value)} />{/if}</td><td class="num">{#if h.share}<Fig id={fid(h.share)} text={fv(h.share)} />{/if}</td>{#if daysCol}<td class="num hide-p">{#if h.days_to_sell?.value != null}{sellDays(h.days_to_sell)}{:else}<span class="faint">Could not check</span>{/if}</td>{/if}<td class="hide-p muted">{note(h)}</td></tr>
                {/each}
              </tbody></table>
            {#if m.exit && !m.exit.known && m.prices_known}
              <div class="tray"><span class="lab">Could not check</span><p class="say">How far a sale would move the {m.exit.symbol} price: {m.exit.sentence || `CoinGecko returned no pool depth at ${hhmm(rep.as_of)} UTC. Mandate does not guess it.`}</p>
                {#if !shared}<button class="btn alt sm" style="justify-self:start" disabled={!!busy} onclick={() => again('money')}><Icon name="refresh" />Check the money again</button>{/if}</div>
            {/if}
            {#if m.not_read}<p class="note2">{m.not_read.sentence}</p>{/if}
            {#each m.notes as n (n)}<p class="note2">{n}</p>{/each}
          {/snippet}
          {@render sec(ps[1], money)}

          <!-- 3. Runway -->
          {#snippet runway()}
            {#if rw.known && rw.months}
              {@const mo = rw.months.value ?? 0}
              <div class="rnum">
                <div><span class="lab">Runway <Help label="Runway" /></span><span class="big"><Fig id={fid(rw.months)} text={fv(rw.months)} /></span></div>
                {#if rw.monthly_spend}<div><span class="lab">Monthly spending <Help label="Monthly spending" /></span><span class="big"><Fig id={fid(rw.monthly_spend)} text={usd(rw.monthly_spend.value)} /></span></div>{/if}
                {#if rw.stablecoins}<div><span class="lab">Stablecoins</span><span class="big"><Fig id={fid(rw.stablecoins)} text={usd(rw.stablecoins.value)} /></span></div>{/if}
              </div>
              <div class="rscale" role="img" aria-label="Runway {fv(rw.months)} on a scale of 0 to 18 months. Suggested minimum {m.limits.runway_months} months.">
                <span class="trk"></span><span class="ok" style="left:{pos(m.limits.runway_months)}%;right:0"></span><span class="tk" style="left:{pos(m.limits.runway_months)}%"></span><span class="dot" class:bad={rw.below} style="left:{pos(mo)}%"></span>
                <span class="t k" style="left:{pos(mo)}%">{fv(rw.months)}</span><span class="t" style="left:{pos(m.limits.runway_months)}%">Suggested minimum {m.limits.runway_months} months</span><span class="t" style="left:0;transform:none">0</span><span class="t" style="left:auto;right:0;transform:none">18 months</span>
              </div>
              <p class="note2">{rw.spend_from === 'estimated' || !rw.spend_sentence ? `Spending is the average that left the ${holder} each month over the last ${rw.days || 90} days, read from Solana. Swaps between tokens are not counted as spending.` : rw.spend_sentence}</p>
            {:else}
              <p class="lead2">Runway is not known.</p><p>{rw.sentence}</p>
            {/if}
          {/snippet}
          {@render sec(ps[2], runway)}

          <!-- 4. If this day happened again -->
          {#snippet days()}
            <p>The holdings at the check-up, moved as each token moved on two named days: from its price at 00:00 UTC to its lowest hourly price that day. Prices from CoinGecko.</p>
            <div class="days">
              {#if !rep.replays.length}
                {#each MARKET_DAYS as d (d.id)}
                  <div class="day"><span class="dt"><Icon name="calendar" />{d.date}: {d.name}</span><p class="wh">{d.what}</p><Grade g="notyet" /><p class="say">Mandate has not run this day on these holdings yet.</p></div>
                {/each}
              {:else}
                {#each rep.replays as d (d.id)}
                  {#if !d.known}
                    <div class="day"><span class="dt"><Icon name="calendar" />{d.date}</span><p class="wh">{d.what}</p><Grade g="unknown" /><p class="say">{d.sentence || `CoinGecko did not answer for this day at ${hhmm(rep.as_of)} UTC. Mandate does not guess a day it could not read.`}</p>
                      {#if !shared}<button class="btn alt sm" style="justify-self:start" disabled={!!busy} onclick={() => again('days')}><Icon name="refresh" />Run this day again</button>{/if}</div>
                  {:else}
                    <div class="day"><span class="dt"><Icon name="calendar" />{d.date}: {d.name}</span><p class="wh">{d.what}</p>
                      <div class="lost"><span class="lab">Would have lost, with these holdings <Help label="Would have lost, with these holdings" /></span><span class="big"><Fig id={fid(d.lost)} text={about(d.lost)} /></span></div>
                      <p class="says">{d.says}</p>
                      <table class="tbl"><thead><tr><th>Token</th><th class="num">That day <Help label="That day" /></th></tr></thead><tbody>
                        {#each d.moves as mv (mv.symbol)}<tr><td>{mv.symbol}</td><td class="num">{#if move(mv.move) == null}<span class="faint">No price then</span>{:else}{move(mv.move)}{/if}</td></tr>{/each}
                        {#if d.runway_before && d.runway_after}<tr><td>Runway</td><td class="num">{d.runway_before.value === d.runway_after.value ? `${fv(d.runway_before)}, no change` : `${(d.runway_before.value ?? 0).toFixed(1)} to ${fv(d.runway_after)}`}</td></tr>{/if}
                      </tbody></table>
                      {#if d.fix_line}<p class="fixl" class:flat={!(d.fix_saves?.value && d.fix_saves.value > 0)}><Icon name={d.fix_saves?.value && d.fix_saves.value > 0 ? 'check' : 'dot'} /><span>{d.fix_line}</span></p>{/if}
                      {#if d.note}<p class="note2">{d.note}</p>{/if}
                    </div>
                  {/if}
                {/each}
              {/if}
            </div>
          {/snippet}
          {@render sec(ps[3], days)}

          <!-- the fix -->
          {#if rep.fix}
            {@const F = rep.fix}
            <section class="sheet part" class:flash id="fix" aria-label="The fix" bind:this={fixEl} onanimationend={() => (flash = false)}>
              <div class="bar"><span>The fix <Help label="The fix" /></span><StatusPill text={wallet ? 'You make it yourself' : 'Ready to propose'} kind={wallet ? 'ink' : 'ok'} /></div>
              <div class="fixc">
                <div><span class="lab">What it fixes <Help label="What it fixes" /></span><div class="now"><Fig id={fid(F.share_now)} text={fv(F.share_now)} /><small>of the {holder} is {F.sell_symbol}. Suggested limit {pct(F.limit.value, 0)}.</small></div>
                  {#if !wallet}<p class="note2">The signing setup is not part of this fix. Your signers change it in Squads (see Signing setup).</p>{/if}</div>
                <div><span class="lab">The fix</span><p class="what">Sell <b>{tokens(F.sell_amount)} {F.sell_symbol}</b> for at least <b>{tokens(F.min_received)} {F.buy_symbol}</b>.</p>
                  <p class="muted">Worth <Fig id={fid(F.worth)} text={about(F.worth)} />. {F.sell_symbol} would then be {fv(F.share_after)} of the {holder}, inside a {pct(F.limit.value, 0)} limit. Before proposing it, Mandate runs its {F.checks} safety checks again.</p>
                  {#if wallet}<p class="say">Mandate proposes fixes only into a Squads. For a plain wallet it shows the sale, and you make it yourself.</p>
                  {:else}
                    <span class="lab">To have it proposed <Help label="To have it proposed" /></span>
                    <ol class="path"><li>Watch this for us: sign in with a wallet that can sign for this Squads, and choose your rules.</li><li>Add the agent's key in Squads. Mandate only ever proposes with it.</li><li>The agent proposes the fix. Your signers approve or reject it in Squads.</li></ol>
                    <p class="proposed-by"><Icon name="robot" />The agent can never sign or move money.</p>
                  {/if}
                </div>
              </div>
            </section>
          {/if}

          <!-- watch this for us -->
          <section class="watch" aria-label="Watch this for us"><div><h2>{shared ? (wallet ? 'Is this your wallet?' : 'Is this your Squads?') : 'Keep this checked every hour'}</h2>
            <p>{wallet ? 'Mandate turns this check-up into rules, checks them every hour and messages you when one breaks.' : 'Mandate turns this check-up into rules and checks them every hour. When one breaks, the agent looks into it and proposes a fix in your Squads. Your signers approve or reject it there.'} <span class="fixed">The agent can never sign or move money.</span></p></div>
            <button class="btn lg" class:alt={!shared} onclick={watchUs}><Icon name="eye" />Watch this for us</button></section>
        </div>
        <p class="faint" style="margin-top:var(--s5);font-size:13px">Times are UTC · Balances and signers from Solana · Data by CoinGecko API{#if !wallet} · Signing graded against the Solana Operational Security Standard{/if}</p>
      {/if}
    {/if}
  </Screen>
</PublicFrame>

{#if dialog === 'share' && rep}
  <Dialog kicker="Share" title="Copy a link to this report?" onclose={() => (dialog = null)}>
    <p class="say">Anyone with the link sees this report as it is now, from {day(rep.as_of)}, {hhmm(rep.as_of)} UTC. It is not listed or searchable, and it never shows a team's name.</p>
    <p class="muted">You can stop sharing from this page, in this browser, at any time.</p>
    {#snippet actions()}<button class="btn alt" onclick={() => (dialog = null)}>Not now</button><button class="btn" onclick={makeLink}><Icon name="link" />Copy the link</button>{/snippet}
  </Dialog>
{:else if dialog === 'unshare'}
  <Dialog title="Stop sharing this report?" onclose={() => (dialog = null)}>
    <p class="say">The link stops working at once for everyone who has it. You can make a new link later.</p>
    {#snippet actions()}<button class="btn alt" onclick={() => (dialog = null)}>Keep sharing</button><button class="btn danger" onclick={unshare}>Stop sharing</button>{/snippet}
  </Dialog>
{/if}

<style>
  /* S15, from the prototype's checkup.html */
  .meta { display: flex; flex-wrap: wrap; gap: 6px 16px; align-items: center; font-size: 13px; color: var(--ink-soft); margin: -8px 0 var(--s4); }
  .meta .addr { font-size: 12px; }
  .meta .sp { flex: 1; }
  .meta .shared { color: var(--accent-ink); font-weight: 600; display: inline-flex; gap: 6px; align-items: center; }
  .meta :global(svg) { width: 14px; height: 14px; vertical-align: -2px; }
  .said { font-size: 13px; color: var(--accent-ink); margin: -8px 0 var(--s3); }
  .pad { padding: 4px 18px 18px; }
  .part { scroll-margin-top: calc(var(--top, 56px) + 16px); }
  .part .bar { display: flex; align-items: center; gap: 12px; }
  .part .bar > span:first-child { flex: 1; }
  .part .in { padding: 14px 18px 18px; display: grid; gap: 16px; }
  .lead2 { font: 600 19px/1.35 var(--f-form); letter-spacing: -0.01em; text-wrap: balance; }
  .lead2 + p { color: var(--ink-soft); margin-top: -8px; line-height: 1.5; max-width: 70ch; }
  .drift { display: grid; grid-template-columns: 22px 1fr; gap: 10px; background: var(--stamp-tint); border-radius: var(--r-lg); padding: 12px 14px; line-height: 1.5; }
  .drift :global(svg) { width: 18px; height: 18px; color: var(--stamp); margin-top: 2px; }
  .drift b { color: var(--stamp); }
  .rows { display: grid; }
  .rows .r { display: grid; grid-template-columns: minmax(0, 1.25fr) minmax(0, 0.9fr) minmax(0, 1.5fr) 132px; gap: 16px; align-items: center; padding: 11px 0; border-top: 1px solid var(--rule); font-size: 14px; }
  .rows .r.h { color: var(--ink-faint); font-size: 13px; font-weight: 500; border-top: 0; padding-top: 0; }
  .rows .r > :first-child { font-weight: 600; }
  .rows .r.h > :first-child { font-weight: 500; }
  .rows .r .std { color: var(--ink-soft); }
  .rows .r > :last-child { justify-self: end; }
  .steps3 { margin: 0; padding: 0 0 0 20px; display: grid; gap: 6px; line-height: 1.5; }
  .tray { background: var(--stock); border-radius: var(--r-lg); padding: 12px 14px; display: grid; gap: 8px; }
  .tray .lab { margin: 0; display: inline-flex; align-items: center; gap: 6px; }
  .note2 { font-size: 13px; color: var(--ink-faint); line-height: 1.5; }
  a.ext { color: var(--accent-ink); font-weight: 600; }
  .tbar { position: relative; padding-top: 26px; }
  .tbar .blocks { display: flex; gap: 3px; height: 40px; }
  .tbar .blk { border-radius: 6px; background: var(--stock-deep); position: relative; min-width: 6px; }
  .tbar .blk:nth-child(2) { background: color-mix(in oklch, var(--stock-deep), var(--ink) 10%); }
  .tbar .blk:nth-child(3) { background: color-mix(in oklch, var(--stock-deep), var(--ink) 20%); }
  .tbar .blk.over { background: var(--stamp-tint); box-shadow: inset 0 0 0 2px var(--stamp); }
  .tbar .lim { position: absolute; top: 18px; bottom: -6px; width: 2px; background: var(--ink); }
  .tbar .lim span { position: absolute; top: -20px; left: 0; transform: translateX(-50%); white-space: nowrap; font-size: 12px; font-weight: 600; background: var(--field); padding: 0 4px; }
  .tbar .labs { display: flex; gap: 3px; margin-top: 6px; font-size: 13px; }
  .tbar .labs span { min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: clip; color: var(--ink-soft); }
  .tbar .labs b { color: var(--ink); font-weight: 600; margin-right: 4px; }
  .tok { width: 100%; }
  .tok td, .tok th { padding: 10px 8px; }
  .tok td:first-child, .tok th:first-child { padding-left: 0; }
  .rscale { position: relative; height: 56px; margin: 8px 6px 0; }
  .rscale .trk { position: absolute; left: 0; right: 0; top: 18px; height: 10px; border-radius: 5px; background: var(--stock-deep); }
  .rscale .ok { position: absolute; top: 18px; height: 10px; border-radius: 0 5px 5px 0; background: var(--band-ok, var(--accent-tint)); }
  .rscale .tk { position: absolute; top: 12px; width: 2px; height: 22px; background: var(--ink); }
  .rscale .dot { position: absolute; top: 14px; width: 18px; height: 18px; margin-left: -9px; border-radius: 50%; background: var(--accent); box-shadow: 0 0 0 3px var(--field); }
  .rscale .dot.bad { background: var(--stamp); }
  .rscale .t { position: absolute; top: 36px; font-size: 12px; color: var(--ink-faint); transform: translateX(-50%); white-space: nowrap; }
  .rscale .t.k { color: var(--ink); font-weight: 600; top: -6px; }
  .rnum { display: flex; gap: 24px; flex-wrap: wrap; }
  .rnum div { display: grid; gap: 2px; }
  .rnum .lab { display: inline-flex; align-items: center; gap: 6px; }
  .rnum .big { font: 600 28px/1.1 var(--f-form); letter-spacing: -0.02em; }
  .days { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; }
  .day { background: var(--stock); border-radius: var(--r-lg); padding: 14px 16px; display: grid; gap: 10px; align-content: start; justify-items: start; }
  .day > * { justify-self: stretch; }
  .day > :global(.stampmark) { justify-self: start; }
  .day .dt { display: flex; gap: 8px; align-items: center; font-weight: 650; font-size: 16px; }
  .day .dt :global(svg) { width: 16px; height: 16px; color: var(--ink-faint); }
  .day .wh { color: var(--ink-soft); font-size: 14px; line-height: 1.45; margin-top: -6px; }
  .day .lost { display: grid; gap: 2px; }
  .day .lost .lab { display: inline-flex; align-items: center; gap: 6px; }
  .day .lost .big { font: 600 26px/1.1 var(--f-form); letter-spacing: -0.02em; color: var(--stamp); }
  .day .says { line-height: 1.5; }
  .day table { width: 100%; font-size: 13px; }
  .day td, .day th { padding: 6px 0; }
  .day .fixl { background: var(--field); border-radius: var(--r-md); padding: 8px 10px; font-size: 14px; line-height: 1.45; display: grid; grid-template-columns: 18px 1fr; gap: 8px; }
  .day .fixl :global(svg) { width: 16px; height: 16px; margin-top: 2px; color: var(--accent-ink); }
  .day .fixl.flat :global(svg) { color: var(--ink-faint); }
  .fixc { display: grid; grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.1fr); gap: 0; }
  .fixc > div { padding: 16px 18px 18px; display: grid; gap: 12px; align-content: start; }
  .fixc > div + div { background: var(--stock); border-radius: 0 0 var(--r-xl) 0; }
  .fixc .lab { display: inline-flex; align-items: center; gap: 6px; }
  .fixc .what { font: 600 19px/1.35 var(--f-form); letter-spacing: -0.01em; }
  .fixc .what b { font-weight: 700; }
  .fixc .now { font: 600 34px/1 var(--f-form); letter-spacing: -0.03em; display: flex; align-items: baseline; gap: 10px; flex-wrap: wrap; }
  .fixc .now small { font: 500 14px var(--f-form); letter-spacing: 0; color: var(--ink-soft); }
  .path { margin: 0; padding: 0; list-style: none; display: grid; gap: 8px; counter-reset: p; }
  .path li { display: grid; grid-template-columns: 26px 1fr; gap: 10px; line-height: 1.45; counter-increment: p; }
  .path li::before { content: counter(p); width: 26px; height: 26px; border-radius: 50%; display: grid; place-items: center; font: 600 13px var(--f-form); background: var(--accent-tint); color: var(--accent-ink); }
  .part.flash { animation: flash 1.4s var(--e-out) 1; }
  @keyframes flash { 0%, 40% { box-shadow: 0 0 0 3px var(--accent), var(--sh-card); } 100% { box-shadow: var(--sh-card); } }
  @media (prefers-reduced-motion: reduce) { .part.flash { animation: none; box-shadow: 0 0 0 3px var(--accent), var(--sh-card); } }
  .watch { background: var(--accent-tint); border-radius: var(--r-xl); padding: 20px 22px; display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 16px 24px; align-items: center; }
  .watch h2 { font: 550 22px/1.25 var(--f-hand); letter-spacing: -0.01em; }
  .watch p { margin-top: 6px; color: var(--ink-soft); line-height: 1.5; max-width: 72ch; }
  .watch .fixed { color: var(--ink); font-weight: 600; }
  .prog { display: grid; gap: 0; padding: 4px 18px 14px; }
  .prog div { display: grid; grid-template-columns: 22px minmax(0, 1fr) auto; gap: 10px; align-items: center; padding: 9px 0; border-top: 1px solid var(--rule); font-size: 14px; }
  .prog div:first-child { border-top: 0; }
  .prog i { width: 18px; height: 18px; border-radius: 50%; box-shadow: inset 0 0 0 2px var(--edge); display: grid; place-items: center; }
  .prog .done i { background: var(--accent); box-shadow: none; color: var(--on-accent, #fff); }
  .prog .done i :global(svg) { width: 12px; height: 12px; }
  .prog .run i { box-shadow: inset 0 0 0 2px var(--accent); }
  .prog small { color: var(--ink-faint); font-size: 13px; text-align: right; }
  .prog b { font-weight: 500; color: var(--ink-soft); }
  .prog .done b, .prog .run b { color: var(--ink); }
  .prog-foot { padding: 0 18px 16px; font-size: 14px; color: var(--ink-soft); }
  .sk { display: grid; gap: 10px; padding: 4px 18px 18px; }
  @media (prefers-reduced-motion: no-preference) { :global(html:not(.rm)) .prog .run i { animation: spin 900ms linear infinite; background: conic-gradient(var(--accent) 0 25%, transparent 0); -webkit-mask: radial-gradient(circle 6px, transparent 98%, #000); mask: radial-gradient(circle 6px, transparent 98%, #000); box-shadow: none; } }
  @keyframes spin { to { rotate: 1turn; } }
  @media (pointer: coarse) { .meta .link, a.ext { display: inline-flex; align-items: center; min-height: 44px; } }
  @media (max-width: 1023px) {
    .meta { margin-top: 0; }
    .part .in { padding: 4px 14px 14px; }
    .rows .r { grid-template-columns: minmax(0, 1fr) auto; gap: 2px 12px; }
    .rows .r.h { display: none; }
    .rows .r > :nth-child(2) { grid-column: 1; grid-row: 2; color: var(--ink); }
    .rows .r > :nth-child(3) { grid-column: 1 / -1; grid-row: 3; font-size: 13px; }
    .rows .r > :last-child { grid-column: 2; grid-row: 1 / 3; }
    .days { grid-template-columns: minmax(0, 1fr); }
    .fixc { grid-template-columns: minmax(0, 1fr); }
    .fixc > div + div { border-radius: 0 0 var(--r-xl) var(--r-xl); }
    .watch { grid-template-columns: minmax(0, 1fr); padding: 16px; }
    .watch .btn { display: none; }
    .tok .hide-p { display: none; }
    .tbar .labs .tiny { visibility: hidden; }
    .tbar .labs span { font-size: 12px; }
    .prog small { display: none; }
  }
</style>
