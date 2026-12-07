<!-- A sale that follows your pattern, prepared for your own wallet to sign. Mandate builds it and shows its numbers;
     only your wallet signs and sends it. Mandate never signs and never sells by itself. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import Dialog from './Dialog.svelte';
  import { app } from '$lib/state/app.svelte';
  import { ApiError } from '$lib/api';
  import { findWallets, refused } from '$lib/wallet';
  import { prepareSale, landed, txBytes, type Sale, type Landed } from '$lib/pattern';

  let { mint, heading, onclose }: { mint: string; heading: string; onclose: () => void } = $props();
  let s = $state<Sale | null>(null);
  let err = $state('');
  let step = $state<'numbers' | 'signing' | 'sent' | 'no' | 'nowallet'>('numbers');
  let res = $state<Landed | null>(null);
  let left = $state(0);
  let tick: ReturnType<typeof setInterval> | undefined;
  let poll: ReturnType<typeof setTimeout> | undefined;

  function prepare() {
    s = null;
    err = '';
    step = 'numbers';
    prepareSale(app.wallet ?? '', mint).then(
      (x) => {
        s = x;
        clearInterval(tick);
        if (x.expires_at) {
          const end = new Date(x.expires_at).getTime();
          const t = () => (left = Math.max(0, Math.round((end - Date.now()) / 1000)));
          t();
          tick = setInterval(t, 1000);
        }
      },
      (e) => (err = e instanceof ApiError && e.sentence ? e.sentence : 'Mandate could not prepare this sale just now. Nothing was prepared. Try again in a minute.')
    );
  }
  onMount(() => {
    prepare();
    return () => (clearInterval(tick), clearTimeout(poll));
  });

  async function sign() {
    if (!s?.transaction) return;
    step = 'signing';
    const ws = await findWallets();
    const w = ws.find((x) => x.name === app.walletApp) ?? (ws.length === 1 ? ws[0] : undefined);
    if (!w?.signAndSend) {
      step = 'nowallet';
      return;
    }
    try {
      await w.connect();
      const sig = await w.signAndSend(txBytes(s.transaction), 'solana:mainnet');
      step = 'sent';
      clearInterval(tick);
      watch(sig, 0);
    } catch (e) {
      step = refused(e) ? 'no' : 'numbers';
      if (!refused(e)) err = 'Your wallet did not send the sale. Nothing was sold.';
    }
  }
  function watch(sig: string, n: number) {
    if (!s) return;
    landed(s, sig).then(
      (r) => {
        res = r;
        if (r.state === 'waiting' && n < 40) poll = setTimeout(() => watch(sig, n + 1), 3000);
      },
      () => { if (n < 40) poll = setTimeout(() => watch(sig, n + 1), 3000); }
    );
  }
  const ready = $derived(s?.state === 'ready' && !!s.transaction);
  const expired = $derived(ready && step === 'numbers' && left === 0 && !!s?.expires_at);
</script>

<Dialog title={s?.state === 'ready' ? s.sentence : heading} {onclose}>
  {#if err && !s}
    <p class="say">{err}</p>
    <p class="acts"><button class="btn go" onclick={prepare}>Try again</button><button class="btn" onclick={onclose}>Not now</button></p>
  {:else if !s}
    <p class="say" role="status">Mandate is preparing the sale…</p>
  {:else if s.state !== 'ready'}
    <p class="say"><b>{s.sentence}</b></p>
    {#if s.sub}<p class="faint">{s.sub}</p>{/if}
    <p class="acts"><button class="btn" onclick={onclose}>Close</button></p>
  {:else if step === 'sent'}
    {#if !res || res.state === 'waiting'}
      <p class="say" role="status">Your wallet sent the sale. Mandate is waiting to see it on Solana…</p>
    {:else if res.state === 'done'}
      <p class="say"><b>Sold.</b> {#if res.sold && res.received}You sold {res.sold.display} for {res.received.display}.{/if}</p>
    {:else}
      <p class="say"><b>The sale failed on Solana.</b> Nothing was sold. Your wallet paid only the network fee.</p>
    {/if}
    <p class="acts"><button class="btn" onclick={onclose}>Close</button></p>
  {:else}
    {#if s.line}<p class="say">{s.line}</p>{/if}
    <dl class="nums">
      <div><dt>You sell</dt><dd><b>{s.sells?.display}</b>{#if s.held_display && !s.all}<small> of the {s.held_display} you hold</small>{/if}</dd></div>
      <div><dt>You get about</dt><dd>{s.expected?.display}{#if s.usd}<small> ({s.usd.display})</small>{/if}</dd></div>
      <div><dt>The least it accepts</dt><dd>{s.least?.display}<small> If the price moves more, the sale does not happen.</small></dd></div>
      <div><dt>What it does to the price</dt><dd>{s.drop?.display}{#if s.drop?.pool_line}<small> {s.drop.pool_line}</small>{/if}</dd></div>
      <div><dt>Network fee</dt><dd>{s.fee?.display}{#if s.fee?.account_display}<small> {s.fee.account_display}</small>{/if}</dd></div>
    </dl>
    {#if s.why}<p class="faint">{s.why}</p>{/if}
    {#if step === 'no'}<p class="faint" role="status">You did not sign it. Nothing was sold.</p>{/if}
    {#if step === 'nowallet'}<p class="faint" role="status">Open Mandate in the wallet app you signed in with{app.walletApp ? ` (${app.walletApp})` : ''} to sign this sale. Nothing was sold.</p>{/if}
    {#if err}<p class="faint" role="status">{err}</p>{/if}
    {#if expired}
      <p class="faint">This sale's price is no longer current. Prepare it again for a fresh one.</p>
      <p class="acts"><button class="btn go" onclick={prepare}>Prepare it again</button><button class="btn" onclick={onclose}>Not now</button></p>
    {:else}
      <p class="acts"><button class="btn go" disabled={!ready || step === 'signing'} onclick={sign}>{step === 'signing' ? 'Waiting for your wallet…' : 'Sign in your wallet'}</button><button class="btn" onclick={onclose}>Not now</button></p>
      <p class="faint small">Mandate prepares the change; you approve it in your own wallet. Your wallet shows the sale before you sign.{#if left > 0} This price holds for {left} seconds.{/if}</p>
    {/if}
  {/if}
</Dialog>

<style>
  .say { margin-top: 8px; }
  .nums { margin: 16px 0 8px; }
  .nums > div { display: grid; grid-template-columns: 170px minmax(0, 1fr); gap: 12px; padding: 9px 0; border-bottom: 1px solid var(--rule); }
  .nums dt { color: var(--ink-3); font-size: 14px; }
  .nums dd { margin: 0; }
  .nums small { display: block; color: var(--ink-3); font-size: 13px; }
  .acts { display: flex; gap: 10px; flex-wrap: wrap; margin-top: 16px; }
  .faint { color: var(--ink-2); font-size: 14.5px; margin-top: 8px; }
  .small { font-size: 13px; }
  @media (max-width: 560px) { .nums > div { grid-template-columns: 1fr; gap: 2px; } }
</style>
