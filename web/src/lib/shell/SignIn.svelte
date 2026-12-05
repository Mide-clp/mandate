<!-- S02 Sign in: a wallet signs one message that proves the address is its own. The message is shown in full, as
     the server wrote it, before the wallet asks. States: choose, waiting, signed, refused, none, expired (and
     failed, with the server's own sentence, when the sign-in itself is refused). -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { api, ApiError, send } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { findWallets, KNOWN, base64, refused, type Wallet } from '$lib/wallet';
  import { short, plural, hhmm } from '$lib/format';
  import { SIG } from '$lib/words';
  import Dialog from '$lib/ui/Dialog.svelte';
  import Signature from '$lib/ui/Signature.svelte';

  type Nonce = { message: string; nonce: string; issued_at: string; expires_at: string };
  let wallets = $state<Wallet[] | null>(null);
  let chosen = $state<Wallet | null>(null);
  let address = $state('');
  let nonce = $state<Nonce | null>(null);
  let failure = $state('');
  let minutes = $state(5);
  let timer: ReturnType<typeof setInterval> | undefined;
  let attempt = 0;
  // a flow's own signed-in line and next step (S16), worked out once signed in
  let flowSigned = $state<{ say: string; next?: { label: string; href: string } } | null>(null);
  const flow = $derived(app.signin.flow);

  const st = $derived(app.signin.state);
  const set = (s: typeof app.signin.state) => (app.signin = { ...app.signin, open: true, state: s });

  const titles: Record<string, string> = { choose: 'Sign in with a Solana wallet', connecting: 'Sign in with a Solana wallet', waiting: 'Sign the message', signed: 'You are signed in', refused: 'Not signed in', none: 'Sign in with a Solana wallet', expired: 'The message expired', failed: 'Not signed in' };
  const teams = $derived((app.me?.teams ?? []).filter((t) => !t.is_demo));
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
      }
      set('signed');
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
  // from the sample check-up the example team is the same team two hours on (product review 2, N5, rows 17 and 18)
  const demoHref = $derived(app.demoId ? `/t/${app.demoId}${app.signin.sample ? `?from=checkup&at=${encodeURIComponent(app.signin.sample)}` : ''}` : '/');
  const demoWords = $derived(app.signin.sample ? 'See the example team after the fix' : 'Open the example team');
</script>

<Dialog kicker={flow?.kicker} title={titles[st]} onclose={close}>
  {#if st === 'choose' || st === 'connecting'}
    <p class="say">{flow ? flow.chooseSay : "Choose the wallet you use in your team's Squads."} You sign a message, not a transaction. No key, no fee.</p>
    <div class="wl">
      {#each list as row (row.name)}
        <button class="btn alt" disabled={!row.w || st === 'connecting'} onclick={() => row.w && start(row.w)}>
          <span class="wn">{#if row.w?.icon}<img src={row.w.icon} alt="" width="20" height="20" />{/if}{row.name}</span>
          <span class="faint">{st === 'connecting' && chosen?.name === row.name ? 'Waiting for your wallet. Approve the request there.' : row.w ? 'Installed' : wallets ? 'Not installed' : ''}</span>
        </button>
      {/each}
    </div>
    {#if app.demoId && !flow}<p class="faint small">No wallet? <a href={demoHref} onclick={(e) => (e.preventDefault(), go(demoHref))}>{demoWords}</a>. It needs none.</p>{/if}
  {:else if st === 'waiting' && nonce}
    <p class="say">Your wallet is showing this message. Read it there, then sign.</p>
    <pre class="hash sigmsg">{nonce.message}</pre>
    <Signature label="Your wallet" state="wait" />
    <p class="faint small">Waiting for you to sign. The message expires in {plural(minutes, 'minute', 'minutes')}.</p>
  {:else if st === 'signed' && flow && flowSigned}
    <p class="say">{flowSigned.say}</p>
    <Signature label={SIG.signedInLabel} state="signed" text={SIG.signedIn} time={hhmm(new Date().toISOString())} address={short(address || app.wallet)} animate />
  {:else if st === 'signed'}
    <p class="say">{teams.length ? `You are signed in. This wallet belongs to ${plural(teams.length, 'team', 'teams')}.` : 'You are signed in. This wallet is not in a team on Mandate yet. Check your Squads to start one.'}</p>
    <Signature label={SIG.signedInLabel} state="signed" text={SIG.signedIn} time={hhmm(new Date().toISOString())} address={short(address || app.wallet)} animate />
  {:else if st === 'refused'}
    <p class="say">Your wallet did not sign the message. You are not signed in, and nothing was saved.</p>
    <p class="muted">You can try again, or look around the example team without a wallet.</p>
  {:else if st === 'none'}
    <p class="say">No Solana wallet was found in this browser.</p>
    <p class="muted">Mandate works with Phantom, Solflare and Backpack. The example team needs no wallet. You sign a message, not a transaction. No key, no fee.</p>
  {:else if st === 'expired'}
    <p class="say">The message expired before it was signed.</p>
    <p class="muted">For safety a message only lasts {plural(minutes, 'minute', 'minutes')}. Make a new one and sign it.</p>
  {:else if st === 'failed'}
    <p class="say">{failure}</p>
    <p class="muted">Nothing was signed in. You can try again.</p>
  {/if}

  {#snippet actions()}
    {#if st === 'choose' || st === 'connecting'}
      <button class="btn alt" onclick={close}>Not now</button>
    {:else if st === 'waiting'}
      <button class="btn alt" onclick={close}>Cancel</button>
    {:else if st === 'signed' && flow && flowSigned}
      {#if flowSigned.next}{@const n = flowSigned.next}<button class="btn" onclick={() => go(n.href)}>{n.label}</button>{:else}<button class="btn" onclick={close}>Close</button>{/if}
    {:else if st === 'signed'}
      {#if teams.length}
        <button class="btn" onclick={() => go(`/t/${teams[0].id}`)}>Open {teams[0].name}</button>
        <button class="btn alt" onclick={() => go('/')}>Check another Squads</button>
      {:else}
        <button class="btn" onclick={() => go('/')}>Check your Squads</button>
        {#if app.demoId}<button class="btn alt" onclick={() => go(demoHref)}>{demoWords}</button>{/if}
      {/if}
    {:else if st === 'refused' || st === 'failed'}
      <button class="btn" onclick={() => set('choose')}>Try again</button>
      {#if app.demoId}<button class="btn alt" onclick={() => go(demoHref)}>{demoWords}</button>{:else}<button class="btn alt" onclick={close}>Close</button>{/if}
    {:else if st === 'none'}
      {#if app.demoId}<button class="btn" onclick={() => go(demoHref)}>{demoWords}</button>{/if}
      <button class="btn alt" onclick={close}>Close</button>
    {:else if st === 'expired'}
      <button class="btn" onclick={again}>Make a new message</button>
      <button class="btn alt" onclick={close}>Close</button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .wl { display: grid; gap: 2px; }
  .wl .btn { justify-content: space-between; height: 44px; }
  .wl .btn[disabled] { background: var(--field); color: var(--ink-faint); box-shadow: inset 0 0 0 1px var(--rule); }
  .wn { display: inline-flex; align-items: center; gap: 10px; }
  .wn img { border-radius: 5px; }
  .small { font-size: 12px; }
  .sigmsg { background: var(--stock); padding: 12px; margin: 0; white-space: pre-wrap; font-size: 12px; line-height: 1.6; border-radius: 10px; overflow-wrap: anywhere; }
</style>
