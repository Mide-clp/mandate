<!-- The front door, shown until a wallet is known. Two ways in and nothing else to choose from: sign in with a
     wallet, or enter an address or a name. Mandate never lists or suggests coins of its own. -->
<script lang="ts">
  import { goto } from '$app/navigation';
  import { app } from '$lib/state/app.svelte';
  import { getRecord, type RecordOut } from '$lib/record';
  import { dd, ddy } from '$lib/desk';
  import { getGuide, hourUTC } from '$lib/activity';
  import Icon from '$lib/kit/Icon.svelte';
  import Lookup from '$lib/kit/Lookup.svelte';
  import Foot from '$lib/kit/Foot.svelte';

  let bad = $state(false);
  let rec = $state<RecordOut | null>(null);
  let hour = $state('');
  getGuide().then((g) => (hour = hourUTC(g.daily_check_hour)), () => {});
  getRecord().then((r) => (rec = r), () => (rec = null));
  // a signed-in visitor lands on their coins
  $effect(() => {
    if (app.wallet) goto(`/wallet/${encodeURIComponent(app.wallet)}`, { replaceState: true });
  });
  const C = $derived(rec?.counts);
  const pc = (x: number | null | undefined) => (x == null ? '' : Math.round(x * 100) + '%');
</script>

<svelte:head><title>Research on the Solana coins you hold · Mandate</title></svelte:head>
{#if !app.wallet}
  <section class="hero">
    <p class="eyebrow">Research on the Solana coins you hold</p>
    <h1 class="h1">Bring your coins. Mandate writes down what would prove it wrong, then keeps checking.</h1>
    <p class="lede">Mandate researches the coins you bring. For each one you get the facts with their sources, the case for and the case against, and the conditions it checks every day.</p>
  </section>
  <section class="ways" aria-label="Two ways in">
    <div>
      <span class="no">One</span>
      <h2>Sign in with your wallet</h2>
      <p>Mandate reads the coins in your wallet from Solana and researches each one worth researching. Every day it tells you which need you.</p>
      <p class="act"><button class="btn go lg" onclick={() => app.openSignIn()}>Sign in with your wallet</button></p>
      <p class="small">You sign a message, not a transaction. Mandate never asks for a key and never trades.</p>
    </div>
    <div>
      <span class="no">Two</span>
      <h2>Enter an address or a name</h2>
      <p>No sign-in. Paste any wallet, or one coin.</p>
      <div class="act"><Lookup big onbad={(b) => (bad = b)} /></div>
      {#if bad}<p class="err" role="alert"><b>Mandate cannot read that.</b> A Solana address is 32 to 44 letters and numbers. A coin name is short, like JUP.</p>{/if}
      <ul class="kinds">
        <li><b>A wallet address</b><span>The coins it holds, each with its research</span></li>
        <li><b>A coin's address or name</b><span>The research on that coin</span></li>
      </ul>
    </div>
  </section>
  <section class="sec">
    <header><h2 class="h2">What you get for each coin</h2><span class="by">Dead coins, dust and worthless tokens are left out, and the page says how many</span></header>
    <ul class="get">
      <li><b>The facts</b><span>Price and trading, holders, the money in its pools, safety, social activity and news. Each has its source and the time it answered.</span></li>
      <li><b>A note</b><span>A call for the next 7 days against SOL, the case for, the case against, and what would prove it wrong.</span></li>
      <li><b>A check every day</b><span>Each condition is checked {hour ? `from ${hour} UTC` : 'every day'}. After 7 days the call is marked right or wrong, and it stays on the Record.</span></li>
    </ul>
  </section>
  <section class="sec">
    <header><h2 class="h2">Mandate's record</h2><span class="by">{rec?.recording_since ? `Every note since ${ddy(rec.recording_since)}` : 'Every note, right or wrong'}</span></header>
    <div class="recline">
      {#if rec && C}
        {#if !C.graded}
          <span class="big">{C.notes}<small>{C.notes === 1 ? 'note written' : 'notes written'}</small></span>
          <span class="muted">No call is a week old yet.{rec.next_check_on ? ` First results on ${dd(rec.next_check_on)}.` : ' A call is checked when its note is 7 days old.'}</span>
        {:else if rec.rate_state === 'rate' && rec.rate.value != null}
          <span class="big">{C.right} of {C.graded}<small>calls right after 7 days</small></span>
          <span class="muted">That is {pc(rec.rate.value)}, and the true rate is likely between {pc(rec.rate.lo)} and {pc(rec.rate.hi)}. One week of one market proves little.</span>
        {:else}
          <span class="big">{C.right} of {C.graded}<small>calls right after 7 days</small></span>
          <span class="muted">Too few to give a rate. A rate appears once {rec.rate.min} calls are a week old.</span>
        {/if}
      {:else}
        <span class="muted">Every call is checked when its note is 7 days old.</span><span></span>
      {/if}
      <a class="btn" href="/record">Open the Record<Icon name="right" /></a>
    </div>
    <p class="note">Every note is on the Record, right or wrong. Its fingerprint went to Solana the moment it was written, so nobody can change it later.</p>
  </section>
  <section class="sec">
    <header><h2 class="h2">Also</h2></header>
    <div class="doors">
      <a href="/check"><b>A team's Squads</b><span>A check-up of who must sign and what is in the treasury. Mandate only ever proposes; a person approves in Squads.</span><Icon name="right" /></a>
      <a href="/guide"><b>How it works</b><span>From your coins to the result a week later, step by step.</span><Icon name="right" /></a>
    </div>
  </section>
  <Foot />
{/if}

<style>
  .hero { padding: 24px 0 0; max-width: 900px; }
  .hero .h1 { font-size: 52px; max-width: 22ch; margin: 14px 0 16px; }
  /* the two front doors, side by side, one rule between them */
  .ways { display: grid; grid-template-columns: 1fr 1fr; margin-top: 40px; border-top: 2px solid var(--ink); border-bottom: 1px solid var(--rule); }
  .ways > div { padding: 26px 40px 30px 0; min-width: 0; }
  .ways > div + div { padding: 26px 0 30px 40px; border-left: 1px solid var(--rule); }
  .ways .no { font: 600 12px var(--sans); letter-spacing: 0.08em; text-transform: uppercase; color: var(--ink-3); }
  .ways h2 { font: 500 28px/1.15 var(--serif); letter-spacing: -0.01em; margin: 8px 0 8px; }
  .ways p { color: var(--ink-2); max-width: 46ch; }
  .ways .act { margin-top: 20px; }
  .ways .small { font-size: 13.5px; color: var(--ink-3); margin-top: 12px; }
  .ways .err { color: var(--ink); }
  .ways :global(.look.big .f) { height: 56px; }
  .ways :global(.look.big input) { font-size: 16px; }
  .ways :global(.look.big .btn) { height: 44px; }
  .kinds { list-style: none; margin: 14px 0 0; padding: 0; font-size: 14px; color: var(--ink-2); }
  .kinds li { display: grid; grid-template-columns: 150px 1fr; gap: 12px; padding: 7px 0; border-top: 1px solid var(--rule); }
  .kinds b { font-weight: 600; color: var(--ink); }
  .get { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(3, 1fr); gap: 0 40px; }
  .get li { padding: 18px 0; }
  .get b { display: block; font: 500 21px var(--serif); margin-bottom: 6px; }
  .get span { color: var(--ink-2); font-size: 15px; }
  .recline { display: grid; grid-template-columns: auto 1fr auto; gap: 28px; align-items: center; padding: 22px 0; border-bottom: 1px solid var(--rule); }
  .recline .big { font: 500 40px/1 var(--serif); letter-spacing: -0.02em; white-space: nowrap; }
  .recline .big small { font: 500 15px var(--sans); color: var(--ink-2); letter-spacing: 0; margin-left: 8px; }
  .doors { display: grid; grid-template-columns: 1fr 1fr; gap: 0 48px; }
  .doors a { display: grid; grid-template-columns: 1fr auto; gap: 4px 16px; padding: 18px 0; border-bottom: 1px solid var(--rule); color: var(--ink); text-decoration: none; }
  .doors a:hover { background: var(--sunk); }
  .doors b { font-weight: 600; }
  .doors span { color: var(--ink-2); font-size: 14px; grid-column: 1; }
  .doors a :global(.ic) { grid-row: 1 / span 2; grid-column: 2; align-self: center; }
  @media (max-width: 860px) {
    .hero .h1 { font-size: 34px; }
    .ways { grid-template-columns: 1fr; margin-top: 28px; }
    .ways > div { padding: 22px 0 24px; }
    .ways > div + div { padding: 22px 0 24px; border-left: 0; border-top: 1px solid var(--rule); }
    .ways :global(.look.big .f) { padding: 0 6px 0 14px; }
    .ways :global(.look.big .btn) { padding: 0 14px; }
    .ways .btn.lg { width: 100%; justify-content: center; }
    .kinds li { grid-template-columns: 1fr; gap: 0; }
    .get { grid-template-columns: 1fr; }
    .get li { border-bottom: 1px solid var(--rule); }
    .recline { grid-template-columns: 1fr; gap: 10px; }
    .doors { grid-template-columns: 1fr; }
  }
</style>
