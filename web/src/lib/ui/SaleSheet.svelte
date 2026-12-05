<!-- S21 The prepared sale (PLAN-v3 M7 and 1g item 6, HANDOFF 4 and 5 Dec): a sheet over the broken condition, a bottom
     sheet on the phone, focus on Not now. Mandate works the sale out in code (POST /api/sales); for the wallet signed in
     it hands over the transaction unsigned, the person's own wallet shows it, signs it and sends it, and this sheet then
     shows the signature with its link on Solana. Every number opens where it came from. A visitor, or the sample wallet,
     sees the same numbers read-only. States: preparing, ready, read-only, waiting for the wallet, sent, sold, did not
     go through, you did not sign, out of date, and each state the core reports (not held, no pool deep enough, Jupiter
     found no pools, Jupiter or Solana not answering, Mandate refusing the transaction, sample data only, limit). -->
<script lang="ts">
  import { tick } from 'svelte';
  import Dialog from './Dialog.svelte';
  import Icon from './Icon.svelte';
  import { app } from '$lib/state/app.svelte';
  import { ApiError } from '$lib/api';
  import { hhmm, short } from '$lib/format';
  import { keep } from '$lib/checkup';
  import { explorerTx } from '$lib/coin';
  import { findWallets, refused as saidNo } from '$lib/wallet';
  import { prepareSale, saleLanded, txBytes, tooOld, type Sale, type SaleSource, type Landed } from '$lib/sale';

  let { mint, condition, symbol, wallet, others = 0, onclose }: {
    mint: string;
    condition: number;
    symbol: string;
    /** an address, 'sample' for the sample wallet, or '' with none */
    wallet: string;
    /** the note's other conditions, still checked every day */
    others?: number;
    onclose: () => void;
  } = $props();

  type Phase = 'loading' | 'error' | 'sheet' | 'waiting' | 'sent' | 'done' | 'failed' | 'refused' | 'expired' | 'walleterr';
  let phase = $state<Phase>('loading');
  let s = $state<Sale | null>(null);
  let err = $state('');
  let open = $state('');
  let now = $state(Date.now());
  let signature = $state('');
  let landed = $state<Landed | null>(null);
  let gen = 0;

  const sym = $derived(s?.symbol || symbol);
  const isSample = $derived(wallet === 'sample');
  const yours = $derived(s?.state === 'ready');
  const left = $derived(s?.expires_at ? Math.max(0, Math.round((Date.parse(s.expires_at) - now) / 1000)) : 0);
  const at = (iso: string | null | undefined) => (iso ? `${hhmm(iso)} UTC` : '');
  const keepLine = $derived(others > 0 ? ` Mandate keeps checking its other ${others === 1 ? 'condition' : `${others} conditions`} every day.` : '');
  const holdingsHref = $derived(wallet ? keep(`/wallet/${encodeURIComponent(wallet)}`) : keep('/'));

  async function load() {
    const g = ++gen;
    phase = 'loading';
    open = '';
    signature = '';
    landed = null;
    try {
      const r = await prepareSale(wallet, mint, condition);
      if (g !== gen) return;
      s = r;
      phase = 'sheet';
    } catch (e) {
      if (g !== gen) return;
      err = e instanceof ApiError && e.sentence ? e.sentence : 'Mandate could not prepare this sale just now. Nothing was prepared. Try again in a minute.';
      phase = 'error';
    }
  }
  $effect(() => {
    void wallet;
    void app.wallet; // signing in with this wallet turns the read-only sheet into a real one
    load();
  });

  // the clock for "lasts 1 minute"; out of date once it runs out
  $effect(() => {
    if (phase !== 'sheet' || !yours) return;
    const t = setInterval(() => {
      now = Date.now();
      if (left <= 0) phase = 'expired';
    }, 1000);
    return () => clearInterval(t);
  });

  // a new state moves focus to its first action, the safe one
  let first = true;
  $effect(() => {
    void phase;
    if (first) {
      first = false;
      return;
    }
    tick().then(() => document.querySelector<HTMLElement>('.dlg .acts button, .dlg .acts a')?.focus());
  });

  async function sign() {
    if (!s?.transaction) return;
    if (left <= 0) {
      phase = 'expired';
      return;
    }
    const tx = txBytes(s.transaction);
    phase = 'waiting';
    try {
      const all = await findWallets();
      const can = all.filter((w) => w.signAndSend);
      const w = can.find((x) => x.name === app.walletApp) ?? can[0];
      if (!w || !w.signAndSend) {
        err = all.length
          ? 'Your wallet cannot show a sale from this page. Open Mandate in your wallet app\'s own browser and try again.'
          : 'Mandate found no wallet in this browser. Install Phantom, Solflare or Backpack, or open Mandate in your wallet app\'s own browser.';
        phase = 'walleterr';
        return;
      }
      const addr = await w.connect();
      if (addr !== wallet) {
        err = `Your wallet is open on another account, ${short(addr)}. Switch it to ${short(wallet)}, the wallet this sale is for, and try again.`;
        phase = 'walleterr';
        return;
      }
      signature = await w.signAndSend(tx, `solana:${app.mode?.network === 'devnet' ? 'devnet' : 'mainnet'}`);
      phase = 'sent';
      watch(signature);
    } catch (e) {
      if (saidNo(e)) phase = 'refused';
      else if (tooOld(e)) phase = 'expired';
      else {
        const m = (e as { message?: string })?.message;
        err = `Your wallet said: ${m ? m.replace(/\.$/, '') : 'it could not send the sale'}. Nothing was sold.`;
        phase = 'walleterr';
      }
    }
  }

  // read what the sent sale did, every 2 seconds for up to 2 minutes
  async function watch(sig: string) {
    const g = gen;
    for (let i = 0; i < 60 && g === gen && phase === 'sent'; i++) {
      await new Promise((r) => setTimeout(r, 2000));
      try {
        const r = await saleLanded(sig, mint, sym);
        if (g !== gen) return;
        if (r.state === 'done') {
          landed = r;
          phase = 'done';
          return;
        }
        if (r.state === 'failed') {
          landed = r;
          phase = 'failed';
          return;
        }
      } catch {
        /* Solana did not answer this time: ask again */
      }
    }
  }

  const close = () => {
    gen++;
    onclose();
  };
  const toggle = (k: string) => (open = open === k ? '' : k);

  const title = $derived.by(() => {
    switch (phase) {
      case 'loading':
        return `Preparing a sale of ${sym}`;
      case 'error':
        return 'Mandate could not prepare this sale';
      case 'waiting':
        return 'Waiting for your wallet';
      case 'sent':
        return 'Sent from your wallet';
      case 'done':
        return landed?.received ? `Sold. This wallet received ${landed.received.display}.` : 'Sold.';
      case 'failed':
        return 'The sale did not go through. Nothing was sold.';
      case 'refused':
        return 'You did not sign in your wallet. Nothing was sold.';
      case 'expired':
        return 'This sale is out of date';
      case 'walleterr':
        return 'Your wallet could not show the sale';
    }
    if (!s) return 'Prepared sale';
    if (s.state === 'ready') return `Sell your ${sym} for USDC`;
    if (s.state === 'sample') return `Sell this wallet's ${sym} for USDC`;
    return s.sentence;
  });
  const retry = $derived(phase === 'sheet' && !!s && ['jupiter', 'solana', 'no_route', 'limit', 'refused'].includes(s.state));
</script>

{#snippet src(k: string, x: SaleSource | undefined)}
  {#if x && open === k}
    <p class="srcline">{x.from}, {at(x.at)}. {x.detail}{#if x.answer} <a class="link" href={x.answer} target="_blank" rel="noopener noreferrer">See what CoinGecko said</a>{/if}</p>
  {/if}
{/snippet}
{#snippet num(k: string, text: string)}
  <button class="fig" aria-expanded={open === k} title="Where this number comes from" onclick={() => toggle(k)}>{text}</button>
{/snippet}
{#snippet sigLink()}
  {#if signature}<a class="link" href={explorerTx(signature)} target="_blank" rel="noopener noreferrer">See the sale on Solana</a> <span class="mono faint">{short(signature)}</span>{/if}
{/snippet}

{#snippet actions()}
  {#if phase === 'loading'}
    <button class="btn alt" onclick={close}>Not now</button>
  {:else if phase === 'error' || phase === 'walleterr'}
    <button class="btn alt" onclick={close}>Close</button>
    <button class="btn" onclick={phase === 'error' ? load : sign}><Icon name="refresh" />Try again</button>
  {:else if phase === 'waiting' || phase === 'sent'}
    <button class="btn alt" onclick={close}>Not now</button>
  {:else if phase === 'done'}
    <a class="btn" href={holdingsHref} onclick={close}>Back to Holdings</a>
  {:else if phase === 'failed' || phase === 'refused'}
    <button class="btn alt" onclick={close}>Close</button>
    <button class="btn" onclick={load}>Prepare it again</button>
  {:else if phase === 'expired'}
    <button class="btn alt" onclick={close}>Not now</button>
    <button class="btn" onclick={load}><Icon name="refresh" />Prepare it again</button>
  {:else if s?.state === 'ready'}
    <button class="btn alt" onclick={close}>Not now</button>
    <button class="btn" onclick={sign}><Icon name="wallet" />Sign in your wallet</button>
  {:else if s?.state === 'sample' && !isSample}
    <button class="btn alt" onclick={close}>Not now</button>
    <button class="btn" onclick={() => app.openSignIn('choose')}><Icon name="wallet" />Sign in with this wallet</button>
  {:else if s?.state === 'sign_in'}
    <button class="btn alt" onclick={close}>Not now</button>
    <button class="btn" onclick={() => app.openSignIn('choose')}><Icon name="wallet" />Sign in with your wallet</button>
  {:else if retry}
    <button class="btn alt" onclick={close}>Close</button>
    <button class="btn" onclick={load}><Icon name="refresh" />{s?.state === 'refused' ? 'Prepare it again' : 'Try again'}</button>
  {:else}
    <button class="btn alt" onclick={close}>{s?.state === 'sample' ? 'Not now' : 'Close'}</button>
  {/if}
{/snippet}

<Dialog kicker="Prepared sale" {title} onclose={close} {actions}>
  {#if phase === 'loading'}
    <div class="sk" aria-busy="true"><span class="skel" style="width:70%;height:14px"></span><span class="skel" style="height:120px"></span></div>
    <p class="fine">Mandate is checking the wallet on Solana and asking Jupiter for the pools.</p>
  {:else if phase === 'error' || phase === 'walleterr'}
    <p class="say">{err}</p>
  {:else if phase === 'waiting' && s}
    <div class="waitw"><Icon name="wallet" /><span>Your wallet is showing the sale. Check that it sells {s.sells?.display} for at least {s.least?.display}, then sign there.</span></div>
    <p class="fine">Nothing is sold until you sign. If you close your wallet, nothing is sold.</p>
  {:else if phase === 'sent'}
    <p class="say">Your wallet signed the sale and sent it to Solana. Mandate is waiting for Solana to confirm it.</p>
    <p class="say">{@render sigLink()}</p>
  {:else if phase === 'done' && landed}
    <p class="say">{landed.sold ? `The ${landed.sold.display}` : `The ${sym}`} sold{landed.at ? ` at ${at(landed.at)}` : ''}. {@render sigLink()}</p>
    <p class="fine">{sym} leaves the holdings at the next daily check. The call stays on the Record, and Mandate checks whether it was right, like every call.</p>
  {:else if phase === 'failed'}
    <p class="say">Solana turned the sale down, most often because the price moved below the least it accepts. This wallet paid only the network fee. {@render sigLink()}</p>
  {:else if phase === 'refused'}
    <p class="say">This wallet still holds all its {sym}.{keepLine}</p>
  {:else if phase === 'expired' && s}
    <p class="say">Mandate prepared it at {at(s.prepared_at)}, and the price may have moved since. Mandate prepares it again with the new price before your wallet shows it.</p>
  {:else if s && (s.state === 'ready' || s.state === 'sample') && s.sells && s.least && s.drop && s.pools && s.fee}
    <div class="sale">
      <div class="hi"><span>It sells</span><b>{@render num('sells', s.all ? `All ${s.sells.display} in this wallet` : `${s.sells.display} of ${s.held_display}`)}<small>{s.usd?.display}</small></b>{@render src('sells', s.sells.source)}</div>
      <div><span>For</span><b>{@render num('for', 'USDC')}<small>Jupiter expects {s.expected?.display}</small></b>{@render src('for', s.expected?.source)}</div>
      <div><span>What it moves in the pool</span><b>{@render num('drop', s.drop.display)}<small>{s.drop.pool_line}</small></b>{@render src('drop', s.drop.source)}</div>
      <div class="hi"><span>The least it accepts</span><b>{@render num('least', s.least.display)}<small>If the price drops further before it lands, nothing is sold.</small></b>{@render src('least', s.least.source)}</div>
      <div><span>Pools</span><b>{@render num('pools', s.pools.display)}</b>{@render src('pools', s.pools.source)}</div>
      <div><span>Network fee</span><b>{@render num('fee', s.fee.display)}{#if s.fee.account_display}<small>{s.fee.account_display}</small>{/if}</b>{@render src('fee', s.fee.source)}</div>
    </div>
    <p class="say">{s.why}</p>
    {#if yours}
      <p class="fine">Prepared at {at(s.prepared_at)}. It lasts 1 minute, because prices move{left > 0 ? `: ${left} ${left === 1 ? 'second' : 'seconds'} left` : ''}. Your wallet shows it again before you sign. Mandate only ever prepares; you sign in your own wallet.</p>
    {:else}
      <p class="fine">Sign in with this wallet to prepare a real sale.{isSample ? ' This is the sample wallet, so only its owner could sign one.' : ''} Mandate only ever prepares; you sign in your own wallet.</p>
    {/if}
  {:else if s}
    {#if s.sub}<p class="say">{s.sub}</p>{/if}
    {#if s.state === 'refused' && s.refusal}<p class="fine">Mandate checks every transaction before your wallet sees it, and this one did not pass. The reason: {s.refusal.sentence}</p>{/if}
    {#if s.state === 'not_held' || s.state === 'not_broken'}<p class="fine">Mandate only ever prepares; you sign in your own wallet.</p>{/if}
  {/if}
</Dialog>

<style>
  .sale { display: grid; gap: 0; border: 1px solid var(--rule); border-radius: 12px; overflow: hidden; }
  .sale > div { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 4px 12px; padding: 10px 14px; border-top: 1px solid var(--rule); font-size: 14px; align-items: baseline; }
  .sale > div:first-child { border-top: 0; }
  .sale > div > span:first-child { color: var(--ink-soft); }
  .sale > div > b { text-align: right; font-weight: 600; }
  .sale > div > b small { display: block; font-weight: 400; font-size: 12px; color: var(--ink-faint); }
  .sale .hi { background: var(--stock); }
  .srcline { grid-column: 1 / -1; margin: 4px 0 0; font-size: 12px; color: var(--ink-soft); line-height: 1.5; }
  .say { margin: 0; font-size: 15px; line-height: 1.55; }
  .fine { margin: 0; font-size: 13px; color: var(--ink-faint); line-height: 1.5; }
  .waitw { display: flex; gap: 10px; align-items: center; font-size: 14px; padding: 12px 14px; background: var(--stock); border-radius: 10px; }
  .waitw :global(svg) { flex: none; width: 18px; height: 18px; }
  .sk { display: grid; gap: 10px; }
  .faint { color: var(--ink-faint); font-size: 12px; }
  @media (max-width: 1023px) {
    .sale > div { grid-template-columns: 1fr; gap: 2px; }
    .sale > div > b { text-align: left; }
  }
</style>
