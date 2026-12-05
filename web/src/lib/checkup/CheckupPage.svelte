<!-- S15 Check-up. Public, no sign-in, never indexed. The verdict, "The check-up in four lines", each part opened
     (Who must sign, Money, Runway, On a bad market day), The fix, the "Keep this checked every hour" band, then
     "Check this every hour" and "See the fix". Every figure is dotted and opens where it came from, in the check-up's own
     scope (facts_base). The verdict, the four lines and the grades are the core's words. States: starting (the front
     door's ?a=), loading with the 5 reads, ready, partial, plain wallet, shared (/r/{token}, and the maker's view of a
     shared link: views and Stop sharing), failed, notfound and limit. -->
<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { goto } from '$app/navigation';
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
  import { short } from '$lib/format';
  import {
    ApiError, READS, about, factsBase, fid, fixShown, follow, fv, getShared, isWallet, keep, limitWords, looksLikeAddress,
    retryPart, SAMPLE_ONLY, sampleAddresses, share, startCheckup, stopSharing, type CheckupView, type Figure, type Part
  } from '$lib/checkup';

  let { id = null, address = null, token = null }: { id?: string | null; address?: string | null; token?: string | null } = $props();

  // svelte-ignore state_referenced_locally
  const ev = new Evidence(token ? `/api/shares/${encodeURIComponent(token)}/` : factsBase(id ?? 'none'));
  setEvidence(ev);

  type Err = { kind: 'failed' | 'notfound' | 'limit' | 'badinput' | 'nolink' | 'sampleonly'; line: string; sub: string };
  let cu = $state<CheckupView | null>(null);
  let startErr = $state<Err | null>(null);
  let dialog = $state<'share' | 'unshare' | null>(null);
  let said = $state('');
  let busy = $state('');
  let fixEl = $state<HTMLElement | null>(null);
  let flash = $state(false);
  const shared = $derived(!!token);
  const sq = $derived(sampleAddresses(app.mode).squads);

  function toErr(e: unknown): Err {
    if (e instanceof ApiError && e.status === 429 && e.code === 'limit') {
      const [first, ...rest] = e.sentence.split(/(?<=\.)\s+/);
      return { kind: 'limit', line: first, sub: rest.join(' ') };
    }
    // product review 2, N1: a copy with no Solana connection says so, never that Solana did not answer
    if (e instanceof ApiError && e.code === 'sample_only') return { kind: 'sampleonly', line: SAMPLE_ONLY.line, sub: SAMPLE_ONLY.sub };
    if (e instanceof ApiError && e.code === 'bad_address') return { kind: 'badinput', line: 'This is not a Solana address.', sub: e.sentence };
    if (e instanceof ApiError && (e.code === 'no_checkup' || e.code === 'no_share')) return { kind: 'nolink', line: 'This link does not open a check-up.', sub: 'The link may be cut short, or the person who made it stopped sharing. Check it was copied whole, or ask them for a new link.' };
    return { kind: 'failed', line: 'Mandate could not check this address just now.', sub: e instanceof ApiError ? e.sentence : 'Nothing was saved, and this try does not use up one of your check-ups for today. Try again in a minute.' };
  }
  let stop: (() => void) | undefined;
  function watch(cid: string) {
    stop?.();
    stop = follow(cid, (v) => {
      cu = v;
      if (v.facts_base) ev.team = v.facts_base;
    }, (e) => (startErr = toErr(e)), shared ? getShared : undefined);
  }
  onMount(() => {
    if (token) watch(token);
    else if (id) watch(id);
    else if (address) {
      if (!looksLikeAddress(address) && !(import.meta.env.DEV && address.startsWith('fixture'))) startErr = { kind: 'badinput', line: 'This is not a Solana address.', sub: 'A Solana address is 32 to 44 letters and numbers. Check it was copied whole.' };
      else startCheckup(address).then((r) => goto(keep(`/checkup/${r.id}`), { replaceState: true }), (e) => (startErr = toErr(e)));
    }
    if (location.hash === '#fix') setTimeout(toFix, 600);
    // from S16's not-a-member step: open the share dialog once the check-up is here
    if (id && new URLSearchParams(location.search).get('share') === '1') dialog = 'share';
    return () => stop?.();
  });
  // a new id (Check it again) follows the new check-up
  let followed = '';
  $effect(() => {
    const k = token ?? id ?? '';
    if (k && followed && k !== followed) {
      cu = null;
      startErr = null;
      watch(k);
    }
    followed = k;
  });

  const rep = $derived(cu?.status === 'ready' ? cu.report : null);
  const err = $derived<Err | null>(
    startErr ??
      (cu?.status === 'could_not_finish'
        ? cu.error === 'notfound'
          ? { kind: 'notfound', line: 'There is nothing to check at this address.', sub: cu.sentence || 'It is not a Squads, and it holds no tokens Mandate has a price for.' }
          : { kind: 'failed', line: 'Mandate could not check this address just now.', sub: cu.sentence || 'Nothing was saved, and this try does not use up one of your check-ups for today. Try again in a minute.' }
        : null)
  );
  const loading = $derived(!err && !rep);
  const wallet = $derived(rep ? isWallet(rep) : cu?.kind === 'wallet');
  const holder = $derived(wallet ? 'wallet' : 'treasury');
  const addrNow = $derived(cu?.address ?? address ?? '');
  const reads = $derived(cu?.reads?.length ? cu.reads : READS);
  const done = $derived(reads.filter((r) => r.state === 'done').length);
  const kindWord = $derived(cu?.kind === 'wallet' ? 'wallet ' : cu?.kind?.startsWith('squads') ? 'Squads ' : '');
  const title = $derived(addrNow ? `Check-up of ${short(addrNow)} · Mandate` : 'Check-up · Mandate');
  const part = (k: string) => rep?.parts.find((p) => p.id === k) ?? null;
  const ps = $derived(rep?.parts ?? []);

  // the signing rows, the standard and Like Drift open their facts; rows with none open a figure built from their formula
  $effect(() => {
    const s = rep?.signing;
    if (!s) return;
    const base = { name: '', subject_label: '', value: null, text_value: null, unit: '', as_of: rep!.as_of, fetched_at: null, response_hash: null, json_path: null, worked: null, parents: [], recorded: false, slot: null };
    const local = (f: Partial<FactFull> & { id: number }) => ev.register({ ...base, label: '', display: '', source: 'derived', endpoint: null, formula: null, ...f } as FactFull);
    const t = s.tier;
    if (!s.facts?.std?.length) local({ id: -1, label: 'What the standard asks', display: `At least ${t.min_threshold} of ${t.min_signers}`, formula: `Solana Operational Security Standard, Squads page: ${t.name} needs at least ${t.min_threshold} of ${t.min_signers}; never 1 of N.`, source: 'standard', endpoint: s.source_url.replace(/^https?:\/\//, '') });
    if (!s.facts?.drift?.length) local({ id: -2, label: "Drift's setup", display: '2 of 5, no waiting time', formula: 'As reported by BlockSec after the loss on 1 April 2026.', source: 'report', endpoint: 'blocksec.com/blog/drift-protocol-incident-multisig-governance-compromise-via-durable-nonce-exploitation' });
    s.rows.forEach((r, i) => { if (!s.facts?.[r.key]?.length && r.formula) local({ id: -10 - i, label: r.what, display: r.here, formula: r.formula }); });
  });
  const sf = (k: string) => rep?.signing?.facts?.[k]?.[0] ?? ({ std: -1, drift: -2 } as Record<string, number>)[k] ?? null;
  const rowFact = (k: string, i: number) => sf(k) ?? (rep?.signing?.rows[i]?.formula ? -10 - i : null);

  // the treasury as one bar: the largest token first, the slice over the suggested limit in red
  const bar = $derived.by(() => {
    if (!rep) return null;
    const m = rep.money, lg = m.largest, lim = (m.limit?.value ?? 0.4) * 100;
    const hs = m.holdings.filter((h) => h.share?.value != null).sort((a, b) => (b.symbol === lg?.symbol ? 1 : 0) - (a.symbol === lg?.symbol ? 1 : 0) || b.share!.value! - a.share!.value!);
    return { lim, hs: hs.map((h) => ({ sym: h.symbol, p: h.share!.value! * 100, over: lg?.above && h.symbol === lg.symbol ? h.share!.value! * 100 - lim : 0 })) };
  });
  const daysCol = $derived(!!rep?.money.holdings.some((h) => h.days_to_sell != null));
  const pos = (m: number) => Math.max(0, Math.min(100, (m / (rep?.runway.scale_months || 18)) * 100));
  const MINUS = String.fromCharCode(0x2212);
  const move = (f: Figure | null) => (f?.value == null ? null : f.value === 0 ? '0%' : MINUS + Math.abs(f.value).toFixed(1) + '%');
  const sale = $derived(rep?.fix.title.match(/^Sell (.+?) for at least (.+)$/) ?? null);

  async function toFix() {
    await tick();
    const f = fixEl;
    if (!f) return;
    f.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start' });
    flash = false;
    await tick();
    flash = true;
  }
  // S16: a Squads goes to "Check this every hour" (/watch/{address}) with the check-up its rules come from; a plain
  // wallet to its Holdings. A shared link passes its token, since it shows the address shortened.
  function watchUs() {
    if (wallet && addrNow && !shared) return goto(keep(`/wallet/${encodeURIComponent(addrNow)}`));
    if (shared && token) return goto(keep(`/watch/${encodeURIComponent(addrNow)}?share=${encodeURIComponent(token)}`));
    if (addrNow) return goto(keep(`/watch/${encodeURIComponent(addrNow)}${cu?.id ? `?checkup=${encodeURIComponent(cu.id)}` : ''}`));
    app.openSignIn('choose', rep?.sample ? rep.as_of : undefined);
  }
  async function again() {
    if (!addrNow || !looksLikeAddress(addrNow)) return goto(keep('/'));
    busy = 'all';
    try {
      const r = await startCheckup(addrNow);
      goto(keep(`/checkup/${r.id}`));
    } catch (e) {
      startErr = toErr(e);
    } finally {
      busy = '';
    }
  }
  async function retry(p: string) {
    if (!cu?.id) return;
    busy = p;
    said = '';
    try {
      await retryPart(cu.id, p);
      watch(cu.id);
    } catch (e) {
      said = e instanceof ApiError ? e.sentence : 'Mandate could not check this part again just now. Try again in a minute.';
    } finally {
      busy = '';
    }
  }
  async function makeLink() {
    if (!cu) return;
    try {
      const s = await share(cu.id);
      await navigator.clipboard?.writeText(`${location.origin}${s.path || '/r/' + s.token}`).catch(() => {});
      cu = { ...cu, share: s };
      said = 'Link copied. Anyone who has it can see this check-up.';
    } catch (e) {
      said = e instanceof ApiError ? e.sentence : 'The link could not be made just now. Try again.';
    }
    dialog = null;
  }
  async function unshare() {
    if (!cu) return;
    try {
      await stopSharing(cu.id);
      cu = { ...cu, share: null };
      said = 'Sharing stopped. The link no longer opens this check-up.';
    } catch (e) {
      said = e instanceof ApiError ? e.sentence : 'Sharing could not be stopped just now. Try again.';
    }
    dialog = null;
  }
  const href = (p: Pick<Part, 'id'>) => `#${p.id}`;
  const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
  const dot = (s: string) => (/[.!?]$/.test(s) ? s : s + '.');
  const PENDING = [
    { id: 'signing', name: 'Who must sign' },
    { id: 'money', name: 'Money' },
    { id: 'runway', name: 'Runway' },
    { id: 'days', name: 'On a bad market day' }
  ].map((p) => ({ ...p, grade: 'good', line: '', say: '' })) as Pick<Part, 'id' | 'name' | 'grade' | 'line' | 'say'>[];
</script>

<svelte:head><meta name="robots" content="noindex, nofollow" /></svelte:head>

{#snippet actions()}
  {#if err}
    {#if err.kind === 'sampleonly'}{#if sq}<a class="btn lg" href={keep(`/checkup?a=${encodeURIComponent(sq)}`)}><Icon name="eye" />{SAMPLE_ONLY.button}</a>{/if}{@render home()}
    {:else if err.kind === 'failed' && addrNow}<button class="btn lg" disabled={!!busy} onclick={again}><Icon name="refresh" />Check it again</button>{@render another()}
    {:else if err.kind === 'limit'}{#if sq}<a class="btn lg" href={keep(`/checkup?a=${encodeURIComponent(sq)}`)}><Icon name="eye" />See the sample check-up</a>{/if}{@render home()}
    {:else}<a class="btn lg" href={keep('/')}><Icon name="look" />Check another address</a>{/if}
  {:else if rep && shared}
    <a class="btn lg" href={keep('/')}><Icon name="look" />Check your own Squads</a>
  {:else if rep}
    {#if fixShown(rep)}<a class="btn alt lg" href="#fix" onclick={(e) => (e.preventDefault(), toFix())}><Icon name="pen" />See the fix</a>{/if}
    <!-- product review 2, B6: a plain wallet's next step is "Check this wallet every day", leading to Holdings (S19) -->
    {#if wallet && addrNow}
      <a class="btn lg" href={keep(`/wallet/${encodeURIComponent(addrNow)}`)}><Icon name="eye" />Check this wallet every day</a>
    {:else}
      <button class="btn lg" onclick={watchUs}><Icon name="eye" />Check this every hour</button>
    {/if}
    {@render another()}
  {/if}
{/snippet}
<!-- product review 2, N4: after a check-up, finished or not, there is always somewhere to go -->
{#snippet another()}<a class="btn alt lg" href={keep('/')}><Icon name="look" />Check another address</a>{/snippet}
<!-- N1 and N4 (HANDOFF 5 Dec): with sample data only, or at the day's limit, the way out is Home -->
{#snippet home()}<a class="btn alt lg" href={keep('/')}><Icon name="look" />Go to Home</a>{/snippet}

{#snippet sec(p: Part | null, body: import('svelte').Snippet)}
  {#if p}<section class="sheet part" id={p.id} aria-label={p.name}><div class="bar"><span>{p.name} <Help label={p.name} /></span><Grade g={p.grade} /></div><div class="in">{@render body()}</div></section>{/if}
{/snippet}
{#snippet wait(name: string)}
  <section class="sheet part" aria-busy="true"><div class="bar"><span>{name}</span></div><div class="sk"><span class="skel" style="width:40%;height:20px"></span><span class="skel" style="width:70%;height:14px"></span><span class="skel" style="height:40px"></span></div></section>
{/snippet}
{#snippet again_(p: string, label: string)}
  {#if !shared && cu?.id}<button class="btn alt sm" style="justify-self:start" disabled={!!busy} onclick={() => retry(p)}><Icon name="refresh" />{label}</button>{/if}
{/snippet}

<PublicFrame title={title}>
  <Screen title="Check-up" sample={false} pin={!!rep}
    verdict={err ? err.line : rep ? rep.verdict.sentence : addrNow ? `Checking ${kindWord}${short(addrNow)}.` : 'Checking this address.'}
    sub={err ? err.sub : rep ? rep.verdict.sub : cu?.step === 'waiting' && cu.step_sentence ? cu.step_sentence : 'Mandate is checking this address. It takes about a minute. You can leave and come back to this link.'}
    acts={err || rep ? actions : undefined}>
    {#snippet notices()}
      {#if shared && rep}
        <Banner kind="demo" icon="link"><b>Shared check-up.</b> These numbers are from {rep.as_of_words} and do not update. Only people with this link can see it.</Banner>
      {:else if rep?.sample && !err}
        <Banner kind="demo" icon="eye"><b>Sample data.</b> This is a made-up {wallet ? 'wallet' : 'team'} so you can try Mandate. Its numbers are from {rep.as_of_words} and do not update.</Banner>
      {/if}
    {/snippet}

    {#if err}
      {#if err.kind === 'limit' || err.kind === 'notfound'}
        <div class="below"><section class="sheet"><div class="bar"><span>{err.kind === 'limit' ? 'Why there is a limit' : 'What Mandate tried'}</span></div>
          <div class="pad"><p class="say">{err.kind === 'limit' ? 'The limit keeps the free check-up running for everyone.' : 'Mandate found this address on Solana. It holds no tokens and belongs to no Squads. You can paste a Squads address or its treasury address. Either one works.'}</p></div></section></div>
      {/if}
    {:else}
      <div class="meta">
        {#if rep}
          {#if rep.kind === 'wallet'}<span>Wallet <span class="addr">{short(rep.address)}</span></span>
          {:else}<span>Squads <span class="addr">{short(rep.multisig ?? rep.address)}</span></span><span>Treasury <span class="addr">{short(rep.vault)}</span></span>{/if}
          {#if rep.money.total}<span><Fig id={fid(rep.money.total)} text={fv(rep.money.total)} /> {rep.money.total_words || `in the ${holder}`}</span>{/if}
          <span>Checked {rep.as_of_words}</span>
        {:else if addrNow}<span>{kindWord ? cap(kindWord) : ''}<span class="addr">{short(addrNow)}</span></span>{/if}
        <span class="sp"></span>
        {#if rep && !shared && cu?.mine}
          {#if cu.share}
            <span class="shared"><Icon name="link" />Shared · {cu.share.views} {cu.share.views === 1 ? 'view' : 'views'}</span>
            <button class="link" onclick={() => (dialog = 'unshare')}>Stop sharing</button>
          {:else}<button class="btn alt sm" onclick={() => (dialog = 'share')}><Icon name="link" />Share this check-up</button>{/if}
        {/if}
      </div>
      <!-- one line, read out and shown once (review 2, N6: it was there twice) -->
      <p class="said" role="status">{said}</p>

      <section class="sheet" aria-label="Your check-up in four parts">
        <div class="bar"><span>Your check-up in four parts <Help label="Your check-up in four parts" /></span></div>
        {#if rep}<FourLines parts={ps} {href} />{:else}<FourLines parts={PENDING} href={() => '#'} pending={['signing', 'money', 'runway', 'days']} />{/if}
      </section>

      {#if loading}
        <section class="sheet" style="margin-top:var(--s4)" aria-label="What Mandate is checking">
          <div class="bar"><span>What Mandate is checking <Help label="What Mandate is checking" /></span><span class="faint" style="font-weight:500">{done} of {reads.length} done</span></div>
          <div class="prog">
            {#each reads as r (r.step)}
              {@const st = r.state === 'done' ? 'done' : r.state === 'now' ? 'run' : ''}
              <div class={st}><i>{#if r.state === 'done'}<Icon name="check" />{/if}</i><b>{r.title}</b><small>{r.state === 'now' && cu?.step_sentence && cu.step !== 'waiting' ? cu.step_sentence : r.detail}</small></div>
            {/each}
          </div>
          <p class="prog-foot">{#if cu?.step === 'waiting' && cu.waiting}{cu.waiting} {cu.waiting === 1 ? 'check-up is' : 'check-ups are'} ahead of yours.{' '}{/if}Mandate only looks at what is public on Solana and CoinGecko. It never asks for a key.</p>
        </section>
        <div class="below">{@render wait('Who must sign')}{@render wait('Money')}{@render wait('Runway')}{@render wait('On a bad market day')}</div>
      {:else if rep}
        {@const m = rep.money}
        {@const lg = m.largest}
        {@const rw = rep.runway}
        {@const F = rep.fix}
        <div class="below">
          <!-- 1. Signing setup -->
          {#snippet signing()}
            {#if wallet || !rep.signing}
              <p class="lead2">One key controls this wallet.</p>
              <p>Whoever holds that key can move everything. Mandate only checks who must sign for a Squads. The Solana security standard says a team's money should never depend on one key.</p>
              <div class="tray"><span class="lab">If this is a team's money</span><p class="say">Move it into a Squads with at least 2 of 3 signers, then check that Squads here.</p></div>
            {:else}
              {@const s = rep.signing}
              {@const thr = s.rows.find((r) => r.key === 'threshold')}
              {@const tl = s.rows.find((r) => r.key === 'timelock')}
              {@const [need, of] = (thr?.here ?? '').split(' of ')}
              <p class="lead2"><Fig id={sf('threshold')} text="{need} of your {of} signers" /> must approve before money moves.</p>
              {#if thr?.here.startsWith('1 of')}<p>{s.say}</p>
              {:else}<p>That {thr?.grade === 'good' ? 'meets' : 'is below'} the Solana security standard, which asks for <Fig id={sf('std')} text="at least {s.tier.min_threshold} of {s.tier.min_signers}" /> for a treasury {#if m.total}of <Fig id={fid(m.total)} text={fv(m.total)} />{:else}{s.tier.name}{/if}. There is <Fig id={sf('timelock')} text={!tl || tl.here === 'None' ? 'no waiting time' : 'a waiting time of ' + tl.here.toLowerCase()} /> before money moves.</p>{/if}
              {#if s.drift}
                {@const [what, rest] = s.drift.split(/ (?=is how)/)}
                <div class="drift"><Icon name="shield" /><span><b>Like Drift.</b> <Fig id={sf('drift')} text={what} /> {rest}</span></div>
              {/if}
              <div class="rows" role="table" aria-label="Who must sign, against the standard">
                <div class="r h" role="row"><span role="columnheader">What Mandate looked at</span><span role="columnheader">This Squads</span><span role="columnheader">The standard asks for</span><span role="columnheader">Result</span></div>
                {#each s.rows as r, i (r.key)}
                  <div class="r" role="row"><span role="cell">{r.what}</span><span role="cell">{#if rowFact(r.key, i) != null}<Fig id={rowFact(r.key, i)} text={r.here} />{:else}{r.here}{/if}</span><span class="std" role="cell">{r.standard}</span><span role="cell"><Grade g={r.grade === 'unknown' && r.key === 'people' ? 'none' : r.grade} shown /></span></div>
                {/each}
              </div>
              {#if s.retry}{@render again_('signing', 'Check who must sign again')}{/if}
              {#if s.change.length}
                <div class="tray"><span class="lab">What to change in Squads <Help label="What to change in Squads" /></span><ol class="steps3">{#each s.change as c (c)}<li>{c}</li>{/each}</ol>
                  <p class="note2">Your signers make these changes in Squads. Mandate does not propose changes to who can sign. <a class="ext" href={s.source_url} target="_blank" rel="noopener noreferrer">Read the Solana security standard</a></p></div>
              {/if}
            {/if}
          {/snippet}
          {@render sec(part('signing'), signing)}

          <!-- 2. Money -->
          {#snippet money()}
            {#if !m.prices_known || !lg}
              <!-- the core's own words: no prices (and why), everything in stablecoins, or a share it could not work out -->
              <p class="lead2">{dot(m.line)}</p>
              {#if m.say}<p>{m.say}</p>{/if}
            {:else}
              <p class="lead2"><Fig id={fid(lg.share)} text={fv(lg.share)} />{m.partial ? ' of the tokens Mandate has prices for is in one token, ' : ` of your ${holder} is in one token, `}{lg.symbol}.</p>
              <!-- the core says the one sale: the fix's when there is one, so money, the fix and the problem agree -->
              <p>{m.say}</p>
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
            <table class="tbl tok"><thead><tr><th>Token</th><th class="num">Value</th><th class="num">Share of the {holder} <Help label="Share of the {holder}" /></th>{#if daysCol}<th class="num hide-p">Days to sell <Help label="Days to sell" /></th>{/if}<th class="hide-p">Note</th></tr></thead>
              <tbody>
                {#each m.holdings as h (h.mint)}
                  <tr><td><b>{h.symbol}</b></td><td class="num">{#if h.value == null}<span class="faint">Not known</span>{:else}<Fig id={fid(h.value)} text={fv(h.value)} />{/if}</td><td class="num">{#if h.share}<Fig id={fid(h.share)} text={fv(h.share)} />{/if}</td>{#if daysCol}<td class="num hide-p">{#if h.days_to_sell}<Fig id={fid(h.days_to_sell)} text={fv(h.days_to_sell)} />{:else}<span class="faint">Could not check</span>{/if}</td>{/if}<td class="hide-p muted">{h.note}</td></tr>
                {/each}
              </tbody></table>
            {#if m.could_not_check.length}
              <div class="tray"><span class="lab">Could not check</span>{#each m.could_not_check as c (c)}<p class="say">{c}</p>{/each}
                {#if part('money')?.retry}{@render again_('money', 'Check the money again')}{/if}</div>
            {/if}
            {#if m.not_read}<p class="note2">{m.not_read.sentence}</p>{/if}
          {/snippet}
          {@render sec(part('money'), money)}

          <!-- 3. Runway -->
          {#snippet runway()}
            {#if rw.known && rw.months}
              {@const mo = rw.months.value ?? 0}
              {@const min = rw.minimum?.value ?? 9}
              <div class="rnum">
                <div><span class="lab">Runway <Help label="Runway" /></span><span class="big"><Fig id={fid(rw.months)} text={fv(rw.months)} /></span></div>
                {#if rw.monthly_spend}<div><span class="lab">Monthly spending <Help label={rw.spend_from === 'given' ? 'Monthly spending you gave' : rw.spend_from === 'team' ? 'Monthly spending the team set' : 'Monthly spending'} /></span><span class="big"><Fig id={fid(rw.monthly_spend)} text={fv(rw.monthly_spend)} /></span></div>{/if}
                {#if rw.stablecoins}<div><span class="lab">Stablecoins</span><span class="big"><Fig id={fid(rw.stablecoins)} text={fv(rw.stablecoins)} /></span></div>{/if}
              </div>
              <div class="rscale" role="img" aria-label="Runway {fv(rw.months)} on a scale of 0 to {rw.scale_months || 18} months. Suggested minimum {fv(rw.minimum) || '9 months'}.">
                <span class="trk"></span><span class="ok" style="left:{pos(min)}%;right:0"></span><span class="tk" style="left:{pos(min)}%"></span><span class="dot" class:bad={rw.grade === 'work'} style="left:{pos(mo)}%"></span>
                <span class="t k" style="left:{pos(mo)}%">{fv(rw.months)}</span><span class="t" style="left:{pos(min)}%">Suggested minimum {fv(rw.minimum) || '9 months'}</span><span class="t" style="left:0;transform:none">0</span><span class="t" style="left:auto;right:0;transform:none">{rw.scale_months || 18} months</span>
              </div>
              <p class="note2">{rw.spend_from === 'estimated' ? `Mandate worked out your spending from what left the ${holder} in the last ${rw.days || 90} days. Swapping one token for another is not counted as spending.` : part('runway')?.say}{#if rw.note}{' '}{rw.note}{/if}</p>
            {:else}
              <p class="lead2">Mandate could not work out your runway.</p><p>{part('runway')?.say}{#if rw.note}{' '}{rw.note}{/if}</p>
              {#if rw.retry}{@render again_('runway', 'Work out the spending again')}{/if}
            {/if}
          {/snippet}
          {@render sec(part('runway'), runway)}

          <!-- 4. On a bad market day -->
          {#snippet days()}
            <!-- bug 12: while the part is not checked, say so once (the part's grade), not again on each day -->
            <p>{part('days')?.grade === 'not_checked' ? 'Mandate has not put these holdings through the two days. When it does, it takes' : 'Mandate takes'} what {wallet ? 'the wallet' : 'the treasury'} holds now and plays two of the worst market days again. Each token falls as far as it fell that day, from 00:00 UTC to its lowest hourly price. Prices from CoinGecko.</p>
            <div class="days">
              {#each rep.market_days as d (d.id)}
                {#if !d.lost}
                  <!-- the sentence already says "Could not check: ..." or "not put through", so no grade beside it -->
                  <div class="day"><span class="dt"><Icon name="calendar" />{d.date}: {d.name}</span><p class="wh">{d.what}</p>{#if d.grade !== 'not_checked' && d.sentence}<p class="say">{d.sentence}</p>{/if}</div>
                {:else}
                  <div class="day"><span class="dt"><Icon name="calendar" />{d.date}: {d.name}</span><p class="wh">{d.what}</p>
                    <div class="lost"><span class="lab">Would have lost <Help label="Would have lost" /></span><span class="big"><Fig id={fid(d.lost)} text={about(d.lost)} /></span></div>
                    {#if d.says}<p class="says">{d.says}</p>{/if}
                    {#if d.moves?.length}
                      <table class="tbl"><thead><tr><th>Token</th><th class="num">Fell that day <Help label="Fell that day" /></th></tr></thead><tbody>
                        {#each d.moves as mv (mv.symbol)}<tr><td>{mv.symbol}</td><td class="num">{#if move(mv.move) == null}<span class="faint">No price then</span>{:else}{move(mv.move)}{/if}</td></tr>{/each}
                        {#if d.runway_before && d.runway_after}<tr><td>Runway</td><td class="num">{d.runway_before.value === d.runway_after.value ? `${fv(d.runway_before)}, no change` : `${(d.runway_before.value ?? 0).toFixed(1)} to ${fv(d.runway_after)}`}</td></tr>{/if}
                      </tbody></table>
                    {/if}
                    {#if d.fix_line}<p class="fixl" class:flat={!(d.fix_saves?.value && d.fix_saves.value > 0)}><Icon name={d.fix_saves?.value && d.fix_saves.value > 0 ? 'check' : 'dot'} /><span>{d.fix_line}</span></p>{/if}
                    {#if d.note}<p class="note2">{d.note}</p>{/if}
                  </div>
                {/if}
              {/each}
            </div>
          {/snippet}
          {@render sec(part('days'), days)}

          <!-- the fix -->
          {#if F.status !== 'not_needed'}
            <section class="sheet part" class:flash id="fix" aria-label="The fix" bind:this={fixEl} onanimationend={() => (flash = false)}>
              <div class="bar"><span>The fix <Help label="The fix" /></span><StatusPill text={F.status_words} kind={F.status === 'ready' ? 'ok' : 'ink'} /></div>
              {#if fixShown(rep)}
                <div class="fixc">
                  <div><span class="lab">What it fixes <Help label="What it fixes" /></span><div class="now"><Fig id={fid(F.fixes)} text={fv(F.fixes)} /><small>of the {holder} is {F.sell_symbol}. Suggested limit {limitWords(F.limit)}.</small></div>
                    {#if !wallet}<p class="note2">Who must sign is not part of this fix. Your signers change it in Squads (see Who must sign).</p>{/if}</div>
                  <div><span class="lab">The fix</span>
                    <p class="what">{#if sale}Sell <b>{sale[1]}</b> for at least <b>{sale[2]}</b>.{:else}{F.title}.{/if}</p>
                    <p class="muted">That is <Fig id={fid(F.worth)} text={about(F.worth)} /> of {F.sell_symbol}. Afterwards {F.sell_symbol} would be {fv(F.after)} of the {holder}, within the {limitWords(F.limit)} limit. Mandate runs its 4 safety checks again before it proposes this.</p>
                    {#if wallet}<p class="say">This is a plain wallet, so Mandate cannot propose the fix. It shows you the sale and you make it yourself.</p>
                    {:else}
                      <span class="lab">To have it proposed <Help label="To have it proposed" /></span>
                      <ol class="path">{#each F.path as s (s)}<li>{s}</li>{/each}</ol>
                      <p class="proposed-by"><Icon name="robot" />The agent can never sign or move money.</p>
                    {/if}
                  </div>
                </div>
              {:else}<div class="in"><p class="say">{F.sentence}</p></div>{/if}
            </section>
          {/if}

          <!-- watch this for us -->
          <section class="watch" aria-label="Check this every hour"><div><h2>{shared ? (wallet ? 'Is this your wallet?' : 'Is this your Squads?') : 'Keep this checked every hour'}</h2>
            <p>{wallet ? 'Mandate can turn this check-up into rules, check them every hour and message you if one breaks.' : 'Mandate can turn this check-up into rules and check them every hour. If a rule breaks, the agent looks into it and proposes a fix in your Squads. Your signers approve or reject it there.'} <span class="fixed">The agent can never sign or move money.</span></p></div>
            <button class="btn lg" class:alt={!shared} onclick={watchUs}><Icon name="eye" />Check this every hour</button></section>
        </div>
        <p class="faint" style="margin-top:var(--s5);font-size:13px">Times are UTC · {(rep.sources.length ? rep.sources : ['Balances and signers from Solana', 'Data by CoinGecko API']).join(' · ')}</p>
      {/if}
    {/if}
  </Screen>
</PublicFrame>

{#if dialog === 'share' && rep}
  <Dialog kicker="Share" title="Share this check-up?" onclose={() => (dialog = null)}>
    <p class="say">Anyone with the link sees this check-up as it is now, from {rep.as_of_words}. Nobody can find it without the link. It never shows your team's name.</p>
    <p class="muted">You can stop sharing from this page, in this browser, at any time.</p>
    {#snippet actions()}<button class="btn alt" onclick={() => (dialog = null)}>Not now</button><button class="btn" onclick={makeLink}><Icon name="link" />Copy the link</button>{/snippet}
  </Dialog>
{:else if dialog === 'unshare'}
  <Dialog title="Stop sharing this check-up?" onclose={() => (dialog = null)}>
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
  .said:empty { display: none; }
  .pad { padding: 14px 18px 18px; }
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
