<!-- S19 Holdings (PLAN-v3 M3 and M5, HANDOFF 5 Dec "Holdings (item 2, in plain words)"): a pasted wallet's largest
     holdings, worst first. The headline leads with what happened to this wallet. "Since your last visit" lists what
     changed since this browser last opened the page (the last visit is kept here, never on the server). Each judged
     holding shows its call and its conditions as marks, a glyph in each so the row reads without colour (Within limit,
     Close to its limit, Broken, Could not check), with the tally in words. SOL and stablecoins are listed, not judged.
     A visitor sees the largest 5; signed in with the wallet, the largest 12. States: first visit (no since), writing,
     no notes yet, nothing (only SOL and stablecoins), many (capped at 5), empty, sample only, limit. A holding whose
     condition broke links to the prepared sale (M7, S21) over that condition. The sentences at the top are the core's.
     On a copy with no keys, the sample wallet may be the snapshot's (p.snapshot, its line): the demo wallet's holdings as
     the snapshot carries them, each with its amount, labelled with the snapshot's line, read-only and never read again,
     so it offers no prepared sale. -->
<script lang="ts">
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { app } from '$lib/state/app.svelte';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Help from '$lib/ui/Help.svelte';
  import Banner from '$lib/ui/Banner.svelte';
  import { usd, day, hhmm, tokens } from '$lib/format';
  import { keep, looksLikeAddress } from '$lib/checkup';
  import { ApiError } from '$lib/api';
  import { STATE } from '$lib/coin';
  import { getHoldings, lastVisit, rememberVisit, SAMPLE_WALLET, type HoldingsPage, type HoldingRow } from '$lib/holdings';

  const address = $derived((page.params.address ?? '').trim());
  let p = $state<HoldingsPage | null>(null);
  let err = $state<{ line: string; sub: string } | null>(null);
  let loading = $state(true);

  const RANK: Record<string, number> = { broken: 0, close: 1, unknown: 2, holds: 3 };
  function load(a: string) {
    loading = true;
    p = null;
    err = null;
    if (!looksLikeAddress(a) && a !== SAMPLE_WALLET) {
      err = { line: 'This is not a Solana address.', sub: 'A Solana address is 32 to 44 letters and numbers. Check it was copied whole.' };
      loading = false;
      return;
    }
    const since = lastVisit(a);
    getHoldings(a, since).then(
      (r) => {
        if (a !== address) return;
        p = r;
        loading = false;
        if (r.state !== 'sample_only' && r.state !== 'limit') rememberVisit(a);
      },
      (e) => {
        if (a !== address) return;
        err = { line: 'Mandate could not open this wallet just now.', sub: e instanceof ApiError && e.sentence ? e.sentence : 'Nothing was saved. Try again in a minute.' };
        loading = false;
      }
    );
  }
  // a new address, or signing in with this wallet (the largest 12), reloads the page
  $effect(() => {
    const a = address;
    void app.wallet;
    load(a);
  });

  const shortAddr = $derived(p?.wallet || (address.length > 11 ? address.slice(0, 4) + '…' + address.slice(-4) : address));
  const title = $derived(`Holdings of ${shortAddr}`);
  const at = (iso: string | null) => (iso ? `${day(iso)}, ${hhmm(iso)} UTC` : '');
  const visitAt = (iso: string) => `${day(iso).replace(/ \d{4}$/, '')}, ${hhmm(iso)} UTC`;
  const share = (v: number | null) => (v == null ? '' : `${(v * 100).toFixed(1)}% of the wallet`);
  // a snapshot's sample wallet carries each holding's amount: "493.8 SYNC, 12.3% of the wallet"
  const held = (r: HoldingRow) => [r.amount != null ? `${tokens(r.amount)} ${r.symbol}` : '', share(r.share)].filter(Boolean).join(', ');
  const sorted = (r: HoldingRow) => (r.note?.conditions ?? []).slice().sort((a, b) => (RANK[a.state] ?? 2) - (RANK[b.state] ?? 2));
  const firstBroken = $derived(p?.judged.find((r) => r.worst === 'broken') ?? null);
  const bad = $derived(p?.state === 'sample_only' || p?.state === 'limit');
  const coinHref = (r: HoldingRow) => keep(`/coin/${encodeURIComponent(r.mint)}`);
  // the sample wallet is opened by name (/wallet/sample): its address never reaches the browser, so it has no check-up link
  const checkupHref = $derived(address === SAMPLE_WALLET ? '' : keep(`/checkup?a=${encodeURIComponent(address)}`));
  const open = (r: HoldingRow) => goto(coinHref(r));
  // the prepared sale over the broken condition, for this wallet (the sample wallet by name)
  const saleHref = (r: HoldingRow) => keep(`/coin/${encodeURIComponent(r.mint)}/broken/${r.broken_condition_id}?sale=1&w=${encodeURIComponent(address)}`);
</script>

<svelte:head><meta name="robots" content="noindex" /><meta name="referrer" content="no-referrer" /></svelte:head>

{#snippet actions()}
  {#if firstBroken}
    <a class="btn lg" href={coinHref(firstBroken)}><Icon name="look" />See what changed on {firstBroken.symbol}</a>
  {:else if p?.state === 'sample_only' || p?.state === 'limit'}
    <a class="btn alt lg" href={keep('/')}><Icon name="look" />Go to Home</a>
  {:else if p?.state === 'nothing'}
    <a class="btn alt lg" href={keep('/coin/JUP')}><Icon name="look" />See a call on JUP</a>
  {:else if err}
    <a class="btn alt lg" href={keep('/')}><Icon name="look" />Check another address</a>
  {/if}
{/snippet}

{#snippet snapline()}<Banner kind="demo" icon="eye">{p?.snapshot}</Banner>{/snippet}

{#snippet mark(state: string)}
  {@const w = STATE[state] ?? STATE.unknown}
  <i class={state in STATE ? state : 'unknown'} title={w[0]}><Icon name={w[1]} /></i>
{/snippet}

<PublicFrame title="{title} · Mandate">
  <Screen title="Holdings" sample={false} pin={!!firstBroken}
    verdict={err ? err.line : p ? p.sentence : `Opening the wallet ${shortAddr}.`}
    sub={err ? err.sub : p ? p.sub : ''}
    acts={p || err ? actions : undefined} notices={p?.snapshot ? snapline : undefined}>
    {#if loading}
      <section class="sheet" aria-busy="true"><div class="sk"><span class="skel" style="width:40%;height:20px"></span><span class="skel" style="width:70%;height:14px"></span><span class="skel" style="height:40px"></span></div></section>
    {:else if p && !bad}
      <div class="meta">
        <span>Wallet <span class="addr">{p.wallet}</span></span>
        {#if p.total_usd != null}<span>{usd(p.total_usd)} in {p.count > p.total_of ? `its largest ${p.total_of}` : p.total_of} {p.total_of === 1 ? 'holding' : 'holdings'}</span>{/if}
        {#if p.checked_at}<span>Checked {at(p.checked_at)}, once a day</span>{:else if p.read_at}<span>Read {at(p.read_at)}</span>{/if}
        <span>Data by CoinGecko API</span>
      </div>

      {#if p.since}
        <section class="sheet since" aria-label="Since your last visit">
          <div class="bar"><span>Since your last visit <Help label="Since your last visit" /></span><span class="faint" style="font-weight:500">Last visit {visitAt(p.since.last_visit)}</span></div>
          {#each p.since.changes as c (c.mint + c.at + c.words)}
            {@const w = STATE[c.state] ?? STATE.unknown}
            <div class="it"><span class="stw {c.state}" title={w[0]}><Icon name={w[1]} /></span><span>{#if c.words.startsWith(c.symbol + ' ')}<b>{c.symbol}</b>{c.words.slice(c.symbol.length)}{:else}{c.words}{/if}</span><a class="link" href={keep(`/coin/${encodeURIComponent(c.mint)}`)}>See {c.symbol}</a></div>
          {:else}
            <p class="muted none">No condition has changed since your last visit.</p>
          {/each}
        </section>
      {/if}

      {#if p.state === 'writing'}
        <div class="below"><section class="sheet" aria-label="Where the notes are up to">
          <div class="bar"><span>Where the notes are up to <Help label="Where the notes are up to" /></span><span class="faint" style="font-weight:500">{p.judged.filter((r) => r.state === 'ready').length} of {p.judged.length} notes done</span></div>
          <div class="steps3">
            {#each p.judged as r (r.mint)}
              <div>{#if r.state === 'ready'}<span class="stw holds"><Icon name="check" /></span>{:else}<span class="stw wait"><Icon name={r.state === 'writing' ? 'clock' : 'dot'} /></span>{/if}<span class:soft={r.state !== 'ready'}><b>{r.symbol}</b> {r.state === 'ready' ? `written, ${r.note?.conditions.length ?? 0} conditions` : r.state === 'writing' ? 'being written' : 'no note yet'}</span></div>
            {/each}
          </div>
          <p class="note3">Each note's fingerprint goes to Solana when it is written, so nobody can change the note later.</p>
        </section></div>
      {/if}

      {#if p.state !== 'empty'}
      <div class="below"><section class="sheet" aria-label="Every holding">
        <div class="bar"><span>Every holding <Help label="Every holding" /></span><span class="faint" style="font-weight:500">Worst first</span></div>
        {#if !p.judged.length}
          <div class="empty2"><h3>No coins to judge.</h3><p class="muted">Mandate writes a call on any coin it can check on CoinGecko, except SOL and stablecoins.</p><a class="btn alt" href={keep('/coin/JUP')}>See a call on JUP</a></div>
        {/if}
        {#if p.judged.length || p.listed.length}
          <table class="tbl hold"><thead><tr><th>Holding</th><th>Value</th><th>The call <Help label="The call" /></th><th>Conditions <Help label="Conditions" /></th><th>State</th><th></th></tr></thead><tbody>
            {#each p.judged as r (r.mint)}
              {@const conds = sorted(r)}
              <tr class="pick {r.worst}" tabindex="0" onclick={(e) => { if (!(e.target as HTMLElement).closest('a')) open(r); }} onkeydown={(e) => { if (e.key === 'Enter') open(r); }}>
                <td class="cn"><b>{r.symbol}</b><span>{r.name}</span></td>
                <td class="v"><b>{usd(r.value_usd)}</b><small>{held(r)}</small></td>
                {#if r.note}
                  <td class="sd">{r.note.call?.said_words ?? ''}{#if r.note.call}<small>How sure: {r.note.call.confidence} of 100</small>{/if}{#if r.note.written_at}<small>Written {day(r.note.written_at).replace(/ \d{4}$/, '')}</small>{/if}</td>
                  <td class="mk"><span class="marks" role="img" aria-label="Conditions: {r.tally}">{#each conds as c (c.n)}{@render mark(c.state)}{/each}</span><small>{r.tally}</small></td>
                  <td class="st">{#if r.worst}{@const w = STATE[r.worst] ?? STATE.unknown}<span class="stw {r.worst}"><Icon name={w[1]} />{w[0]}</span>{/if}</td>
                {:else}
                  <td class="sd soft">{r.state === 'writing' ? 'Mandate is writing a note now' : 'No note yet'}</td>
                  <td class="mk"></td>
                  <td class="st"></td>
                {/if}
                <td class="go">{#if r.worst === 'broken' && r.broken_condition_id && !p.snapshot}<a class="link" href={saleHref(r)}>See the prepared sale <Icon name="right" /></a>{:else}<a class="link" href={coinHref(r)}>See {r.symbol} <Icon name="right" /></a>{/if}</td>
              </tr>
            {/each}
            {#if p.listed.length}
              <tr class="sep"><td colspan="6">Listed, not judged <Help label="Listed, not judged" /></td></tr>
              {#each p.listed as r (r.mint)}
                <tr class="nj"><td class="cn"><b>{r.symbol}</b><span>{r.name}</span></td><td class="v"><b>{usd(r.value_usd)}</b><small>{held(r)}</small></td><td class="sd"></td><td class="mk"></td><td class="st" colspan="2">{r.why_not}</td></tr>
              {/each}
            {/if}
          </tbody></table>
        {/if}
        <p class="note3">{#if p.capped}Showing the largest {p.shown} of {p.count} holdings. Sign in with this wallet to see the largest 12.{:else if p.count > p.shown}Mandate judges the largest {p.shown} holdings. This wallet has {p.count}.{:else}Mandate judges the largest 12 holdings. This wallet has {p.count}.{/if} Each mark is one condition, worst first, with its state drawn in it. Mandate only ever prepares; you sign in your own wallet.</p>
      </section></div>

      {/if}

      {#if !p.owner && !p.demo && p.state !== 'empty'}
        <div class="below"><section class="sheet" aria-label="Check this wallet every day"><div class="pad band">
          <span><b>Check this wallet every day.</b> <span class="muted">Sign in with the wallet to see its largest 12 holdings here. Mandate checks each condition once a day and shows what changed. You sign a message, not a transaction.</span></span>
          <button class="btn alt" onclick={() => app.openSignIn('choose')}><Icon name="wallet" />Sign in with this wallet</button>
        </div></section></div>
      {/if}

      <p class="foot2">{#if checkupHref}<a class="link" href={checkupHref}>See this wallet's check-up</a> · {/if}Times are UTC · Data by CoinGecko API{#if p.read_at} · Prices at {at(p.read_at)}{/if}</p>
    {:else if p && checkupHref}
      <p class="foot2"><a class="link" href={checkupHref}>See this wallet's check-up</a></p>
    {/if}
  </Screen>
</PublicFrame>

<style>
  /* S19, from the prototype's holdings.html */
  .meta { display: flex; flex-wrap: wrap; gap: 6px 18px; font-size: 13px; color: var(--ink-soft); margin: -8px 0 var(--s4); }
  .meta .addr { font-size: 12px; }
  .sk { display: grid; gap: 10px; padding: 18px; }
  .since .it { display: grid; grid-template-columns: 22px minmax(0, 1fr) auto; gap: 10px; align-items: baseline; padding: 10px 18px; border-top: 1px solid var(--rule); font-size: 14px; }
  .since .bar + .it { border-top: 0; }
  .since .it a { white-space: nowrap; font-size: 13px; }
  .since .it .stw { justify-self: center; }
  .since .none { padding: 12px 18px; margin: 0; }
  .stw { display: inline-flex; gap: 6px; align-items: center; font-weight: 600; white-space: nowrap; }
  .stw :global(svg) { width: 15px; height: 15px; flex: none; }
  .stw.holds { color: var(--accent-ink); }
  .stw.close, .stw.unknown { color: var(--warn); }
  .stw.broken { color: var(--stamp); }
  .stw.wait { color: var(--ink-faint); }
  .soft { color: var(--ink-soft); }
  .hold td, .hold th { vertical-align: middle; padding: 10px; }
  .hold td:first-child, .hold th:first-child { padding-left: 18px; }
  .hold td { height: auto; }
  .hold .cn b { display: block; font-size: 15px; }
  .hold .cn span { font-size: 12px; color: var(--ink-faint); }
  .hold .v b { display: block; font-weight: 600; }
  .hold .v small, .hold .sd small { display: block; font-size: 12px; color: var(--ink-faint); }
  .hold tr.broken td { background: var(--stamp-tint); }
  .hold tr.pick { cursor: pointer; }
  .hold tr.pick:hover td { background: var(--stock); }
  .hold tr.broken.pick:hover td { background: var(--stamp-tint); }
  .hold .go { text-align: right; white-space: nowrap; }
  .hold .go :global(svg) { width: 16px; height: 16px; vertical-align: -3px; }
  .marks { display: inline-flex; gap: 3px; vertical-align: middle; }
  .marks i { width: 20px; height: 20px; border-radius: 5px; display: inline-grid; place-items: center; border: 1px solid var(--edge); background: var(--field); }
  .marks i :global(svg) { width: 12px; height: 12px; }
  .marks i.holds { color: var(--accent-ink); border-color: color-mix(in oklab, var(--accent-ink) 35%, transparent); }
  .marks i.close, .marks i.unknown { color: var(--warn); border-color: color-mix(in oklab, var(--warn) 45%, transparent); }
  .marks i.broken { color: #fff; background: var(--stamp); border-color: var(--stamp); }
  .mk small { display: block; font-size: 12px; color: var(--ink-faint); margin-top: 4px; }
  .hold tr.sep td { background: var(--stock); font-size: 12px; font-weight: 600; color: var(--ink-soft); padding-top: 8px; padding-bottom: 8px; }
  .hold tr.nj td { color: var(--ink-soft); }
  .note3 { font-size: 13px; color: var(--ink-faint); padding: 10px 18px 14px; border-top: 1px solid var(--rule); margin: 0; }
  .steps3 { padding: 6px 18px 16px; display: grid; gap: 8px; font-size: 14px; }
  .steps3 div { display: flex; gap: 10px; align-items: center; }
  .empty2 { padding: 26px 18px; display: grid; gap: 8px; justify-items: start; }
  .empty2 h3 { margin: 0; font-size: 17px; }
  .band { display: flex; gap: 16px; align-items: center; flex-wrap: wrap; justify-content: space-between; }
  .foot2 { font-size: 13px; color: var(--ink-faint); margin-top: var(--s4); }
  @media (max-width: 1023px) {
    .hold thead { display: none; }
    .hold tr { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 6px 12px; padding: 12px 14px; border-top: 1px solid var(--rule); }
    .hold tr.broken { background: var(--stamp-tint); }
    .hold td { padding: 0 !important; border: 0 !important; display: block; height: auto !important; background: none !important; min-width: 0; }
    .hold td.cn { order: 1; }
    .hold td.v { order: 2; text-align: right; }
    .hold td.st { order: 3; }
    .hold td.mk { order: 4; text-align: right; }
    .hold td.sd { order: 5; grid-column: 1 / -1; }
    .hold td.go { display: none; }
    .hold tr.sep { display: block; padding: 0; }
    .hold tr.sep td { padding: 8px 14px !important; background: var(--stock) !important; }
    .hold tr.nj td.st { grid-column: 1 / -1; }
    .since .it { padding: 10px 14px; grid-template-columns: 22px minmax(0, 1fr); }
    .since .it a { grid-column: 2; }
  }
</style>
