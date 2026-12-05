<!-- Sign in: a wallet signs one message that proves the address is its own. The message is shown in full, as the
     server wrote it, before the wallet asks. Mandate then reads that wallet's coins from Solana. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { api, ApiError, send } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { findWallets, KNOWN, base64, refused, type Wallet } from '$lib/wallet';
  import { short, plural } from '$lib/format';
  import Dialog from './Dialog.svelte';
  import Mark from './Mark.svelte';

  type Nonce = { message: string; nonce: string; issued_at: string; expires_at: string };
  let wallets = $state<Wallet[] | null>(null);
  let chosen = $state<Wallet | null>(null);
  let address = $state('');
  let nonce = $state<Nonce | null>(null);
  let failure = $state('');
  let minutes = $state(5);
  let timer: ReturnType<typeof setInterval> | undefined;
  let attempt = 0;
  let flowSigned = $state<{ say: string; next?: { label: string; href: string } } | null>(null);
  const flow = $derived(app.signin.flow);
  const st = $derived(app.signin.state);
  const set = (s: typeof app.signin.state) => (app.signin = { ...app.signin, open: true, state: s });

  const titles: Record<string, string> = { choose: 'Sign in with your wallet', connecting: 'Sign in with your wallet', waiting: 'Sign the message', signed: 'You are signed in', refused: 'Not signed in', none: 'Sign in with your wallet', expired: 'The message expired', failed: 'Not signed in' };
  const list = $derived.by(() => {
    const found = wallets ?? [];
    const rows: { name: string; w: Wallet | null }[] = KNOWN.map((n) => ({ name: n, w: found.find((w) => w.name === n) ?? null }));
    for (const w of found) if (!KNOWN.includes(w.name as (typeof KNOWN)[number])) rows.push({ name: w.name, w });
    return rows;
  });

  onMount(() => {
    findWallets().then((ws) => {
      wallets = ws;
      if (!ws.length && app.signin.state === 'choose') set('none');
    });
    return () => clearInterval(timer);
  });

  async function start(w: Wallet) {
    const mine = ++attempt;
    chosen = w;
    failure = '';
    nonce = null;
    set('connecting');
    try {
      address = await w.connect();
      if (mine !== attempt) return;
      await sign(mine);
    } catch (e) {
      if (mine !== attempt) return;
      if (refused(e)) set('refused');
      else fail(e);
    }
  }

  async function sign(mine: number) {
    if (!chosen) return;
    nonce = await api<Nonce>('/auth/nonce', send('POST', { address }));
    minutes = Math.max(1, Math.round((Date.parse(nonce.expires_at) - Date.parse(nonce.issued_at)) / 60000));
    set('waiting');
    clearInterval(timer);
    timer = setInterval(() => {
      if (nonce && Date.now() > Date.parse(nonce.expires_at) && app.signin.state === 'waiting') {
        attempt++;
        set('expired');
        clearInterval(timer);
      }
    }, 1000);
    try {
      const sig = await chosen.signMessage(nonce.message);
      if (mine !== attempt) return;
      await api('/auth/verify', send('POST', { address, message: nonce.message, signature: base64(sig) }));
      clearInterval(timer);
      app.setWalletApp(chosen.name);
      await app.refresh();
      if (app.signin.flow) {
        const f = await app.signin.flow.onSigned().catch(() => null);
        if (mine !== attempt) return;
        if (!f) return close();
        flowSigned = f;
        return set('signed');
      }
      // signed in: Your coins is this wallet's holdings
      close();
      goto('/');
    } catch (e) {
      clearInterval(timer);
      if (mine !== attempt) return;
      if (e instanceof ApiError && /expired/i.test(e.sentence)) set('expired');
      else if (refused(e)) set('refused');
      else fail(e);
    }
  }

  function fail(e: unknown) {
    failure = e instanceof ApiError ? e.sentence : 'Your wallet did not sign the message. You are not signed in, and nothing was saved.';
    set('failed');
  }

  async function again() {
    if (!chosen) return set('choose');
    const mine = ++attempt;
    set('connecting');
    try {
      await sign(mine);
    } catch (e) {
      fail(e);
    }
  }

  function close() {
    attempt++;
    clearInterval(timer);
    app.closeSignIn();
  }
  function go(href: string) {
    close();
    goto(href);
  }
</script>

<Dialog title={titles[st]} onclose={close}>
  {#if st === 'choose' || st === 'connecting'}
    <p class="muted">{flow ? flow.chooseSay : 'You sign a message, not a transaction. Mandate then reads the coins in that wallet from Solana and researches the ones worth researching.'}</p>
    <p class="fixed-line">Mandate never asks for a key.</p>
    <ul class="rows wl">
      {#each list as row (row.name)}
        <li>
          <span class="wn">{#if row.w?.icon}<img src={row.w.icon} alt="" width="20" height="20" />{/if}<b>{row.name}</b></span>
          {#if row.w}
            {@const w = row.w}
            <button class="btn sm" class:go={!chosen} disabled={st === 'connecting'} onclick={() => start(w)}>{st === 'connecting' && chosen?.name === row.name ? 'Approve it in your wallet' : 'Choose'}</button>
          {:else}<span class="faint">{wallets ? 'Not installed' : ''}</span>{/if}
        </li>
      {/each}
    </ul>
  {:else if st === 'waiting' && nonce}
    <p class="muted">Your wallet is showing this message. Read it there, then sign.</p>
    <pre class="msg mono">{nonce.message}</pre>
    <p class="faint small">Waiting for you to sign. The message expires in {plural(minutes, 'minute', 'minutes')}.</p>
  {:else if st === 'signed' && flowSigned}
    <p>{flowSigned.say}</p>
    <p><Mark st="holds" word="Signed in as" /> <span class="mono">{short(address || app.wallet)}</span></p>
  {:else if st === 'refused'}
    <p>Your wallet did not sign the message. You are not signed in, and nothing was saved.</p>
    <p class="muted">You can try again.</p>
  {:else if st === 'none'}
    <p>No Solana wallet was found in this browser.</p>
    <p class="muted">Mandate works with Phantom, Solflare and Backpack. You sign a message, not a transaction. Without a wallet here, you can still enter any address.</p>
  {:else if st === 'expired'}
    <p>The message expired before it was signed.</p>
    <p class="muted">For safety a message only lasts {plural(minutes, 'minute', 'minutes')}. Make a new one and sign it.</p>
  {:else if st === 'failed'}
    <p>{failure}</p>
    <p class="muted">Nothing was signed in. You can try again.</p>
  {/if}

  <div class="acts">
    {#if st === 'waiting'}
      <button class="btn" onclick={close}>Cancel</button>
    {:else if st === 'signed' && flowSigned}
      {#if flowSigned.next}{@const n = flowSigned.next}<button class="btn go" onclick={() => go(n.href)}>{n.label}</button>{:else}<button class="btn" onclick={close}>Close</button>{/if}
    {:else if st === 'refused' || st === 'failed'}
      <button class="btn go" onclick={() => set('choose')}>Try again</button>
      <button class="btn" onclick={close}>Close</button>
    {:else if st === 'expired'}
      <button class="btn go" onclick={again}>Make a new message</button>
      <button class="btn" onclick={close}>Close</button>
    {:else}
      <button class="btn" onclick={close}>{st === 'none' ? 'Close' : 'Not now'}</button>
    {/if}
  </div>
</Dialog>

<style>
  .fixed-line { margin-top: 14px; }
  .wl { margin-top: 14px; border-top: 1px solid var(--rule); }
  .wl li { grid-template-columns: 1fr auto; align-items: center; padding: 10px 0; }
  .wn { display: inline-flex; align-items: center; gap: 10px; }
  .wn img { border-radius: 5px; }
  .msg { background: var(--sunk); padding: 12px; margin: 14px 0 10px; white-space: pre-wrap; font-size: 12px; line-height: 1.6; border-radius: var(--r); overflow-wrap: anywhere; }
  .small { font-size: 13px; }
</style>
