<!-- The first place. Signed in, it shows your wallet's coins. Otherwise it shows the front door until a wallet is known.
     Mandate has two equal halves: research on the coins you hold, and a check-up for your team's Squads.
     Both doors have the same width and weight. Below them, the page shows how they join.
     Mandate never lists or suggests coins. -->
<script lang="ts">
  import { goto } from '$app/navigation';
  import WalletPage from '$lib/kit/WalletPage.svelte';
  import { looksLikeAddress } from '$lib/checkup';
  import { every } from '$lib/format';
  import { FIXED } from '$lib/squads/team';
  import { app } from '$lib/state/app.svelte';
  import { getProof, type Proof } from '$lib/record';
  import { dd, ddy } from '$lib/desk';
  import { getGuide, hourUTC } from '$lib/activity';
  import Icon from '$lib/kit/Icon.svelte';
  import Lookup from '$lib/kit/Lookup.svelte';
  import Foot from '$lib/kit/Foot.svelte';

  let bad = $state('');
  // The Squads door says at once when the text cannot be an address. A full address opens its check-up page at once.
  let sq = $state('');
  let sqBad = $state('');
  let sqGoing = $state(false);
  let sqField = $state<HTMLInputElement | null>(null);
  const hourly = $derived(every(app.mode?.check_minutes));
  async function checkSquads(e: SubmitEvent) {
    e.preventDefault();
    const v = sq.trim();
    if (!looksLikeAddress(v)) {
      sqBad = v ? 'That is not a whole address. A Solana address is 32 to 44 letters and numbers. Check that all of it was copied.' : "Enter your team's Squads address.";
      sqField?.focus();
      return;
    }
    sqGoing = true;
    await goto(`/check/${encodeURIComponent(v)}`);
    sqGoing = false;
  }
  let rec = $state<Proof | null>(null);
  let hour = $state('');
  getGuide().then((g) => (hour = hourUTC(g.daily_check_hour)), () => {});
  getProof().then((r) => (rec = typeof r?.graded === 'number' ? r : null), () => (rec = null));
  const shareOn = $derived(rec?.rate && rec.rate.value != null && rec.graded >= (rec.min || 10) ? rec.rate : null);
  const pc = (x: number | null | undefined) => (x == null ? '' : Math.round(x * 100) + '%');
</script>

<svelte:head>{#if !app.wallet}<title>Research on the Solana coins you hold · Mandate</title>{/if}</svelte:head>
{#if app.wallet}
  <WalletPage address={app.wallet} mine />
{:else}
  <section class="hero">
    <p class="eyebrow">For your wallet and for your team's Squads, on Solana</p>
    <h1 class="h1">Research on the coins you hold. A check-up for the Squads you sign.</h1>
    <p class="lede">Mandate researches the coins in a wallet or a team's treasury, writes down what would prove it wrong and checks it every day. For a Squads it also checks who must sign, the money and the runway, and suggests a change when a rule breaks.</p>
  </section>
  <section class="ways" aria-label="Two doors">
    <div>
      <span class="no">Your coins</span>
      <h2>Bring a wallet or a coin</h2>
      <p>For each coin worth researching: the facts with their sources, the case for and against, and the conditions Mandate checks every day.</p>
      <div class="act"><Lookup big onbad={(b) => (bad = b)} /></div>
      {#if bad}<p class="err" role="alert">{bad}</p>{/if}
      <p class="or"><button class="btn lg" onclick={() => app.openSignIn()}>Sign in with your wallet</button></p>
      <p class="small">You sign a message, not a transaction. Mandate never asks for a key and never trades.</p>
    </div>
    <div>
      <span class="no">Your team's Squads</span>
      <h2>Bring a Squads address</h2>
      <p>A check-up of who must sign, what the treasury holds and how long the stablecoins last. Then research on the treasury's coins, and rules checked {hourly}.</p>
      <form class="act field sq" novalidate onsubmit={checkSquads}>
        <input bind:this={sqField} bind:value={sq} name="a" aria-label="Squads address" placeholder="Squads address" autocomplete="off" spellcheck="false" aria-invalid={sqBad ? 'true' : undefined} oninput={() => (sqBad = '')} />
        <button class="btn go" type="submit" disabled={sqGoing} aria-busy={sqGoing}>{#if sqGoing}<span class="spin" aria-hidden="true"></span>Opening…{:else}Check this Squads{/if}</button>
      </form>
      {#if sqBad}<p class="err" role="alert">{sqBad}</p>{/if}
      <p class="or"><button class="btn lg" onclick={() => app.openSignIn()}>Sign in to see your teams</button></p>
      <p class="small">Anyone can read a check-up. {FIXED}</p>
    </div>
  </section>
  <section class="sec">
    <header><h2 class="h2">Where the two meet</h2><span class="by">The same research, for a wallet and for a treasury</span></header>
    <ol class="join">
      <li><span class="n">1</span><b>Research on every coin held</b><span>A coin in your wallet and in your team's treasury share one note. It has the facts, the call, and what would prove it wrong.</span></li>
      <li><span class="n">2</span><b>A condition or a rule breaks</b><span>A coin's condition is checked every day, a team's rule {hourly}. One bad check is not a break; it takes 2 or 3 in a row.</span></li>
      <li><span class="n">3</span><b>A change you approve</b><span>For a wallet, Mandate prepares the change and you approve it in your own wallet. For a Squads, Mandate suggests the change; a member proposes and approves it in Squads.</span></li>
    </ol>
  </section>
  <section class="sec">
    <header><h2 class="h2">What you get</h2></header>
    <div class="two">
      <div>
        <h3>For each coin</h3>
        <ul class="get1">
          <li><b>The facts</b><span>Price and trading, holders, the money in its pools, safety, social activity and news, each with its source and the time it was read.</span></li>
          <li><b>A note</b><span>A call for the next 7 days against SOL, the case for, the case against, and what would prove it wrong.</span></li>
          <li><b>A check every day</b><span>Each condition is checked {hour ? `from ${hour} UTC` : 'every day'}. After 7 days the call is marked right or wrong, and it stays on the Record.</span></li>
        </ul>
      </div>
      <div>
        <h3>For a Squads</h3>
        <ul class="get1">
          <li><b>A check-up</b><span>Who must sign, the money, the runway, and what two bad market days would have cost.</span></li>
          <li><b>Research on the treasury</b><span>Every coin the treasury holds that is worth researching, with its note and its conditions.</span></li>
          <li><b>Rules and proposals</b><span>Rules checked {hourly}, a suggested change when one breaks, and the team's proposals as read from Solana. A member proposes and approves in Squads.</span></li>
        </ul>
      </div>
    </div>
  </section>
  <section class="sec">
    <header><h2 class="h2">Mandate's record</h2><span class="by">{rec?.since ? `Every call since ${ddy(rec.since)}` : 'Every call, right or wrong'}</span></header>
    <div class="recline">
      {#if rec}
        {#if !rec.graded}
          {#if rec.first_grade_on}<span class="big">{dd(rec.first_grade_on)}<small>First results</small></span>{/if}
          <span class="muted">No call is a week old yet.{rec.first_grade_on ? '' : ' A call is checked when its note is 7 days old.'}</span>
        {:else if shareOn}
          <span class="big">{rec.right} of {rec.graded}<small>calls right after 7 days</small></span>
          <span class="muted">That is {pc(shareOn.value)}, and the true rate is likely between {pc(shareOn.lo)} and {pc(shareOn.hi)}. One week of one market proves little.</span>
        {:else}
          <span class="big">{rec.right} of {rec.graded}<small>calls right after 7 days</small></span>
          <span class="muted">Too few to give a rate. A rate appears once {rec.min || 10} calls are a week old.</span>
        {/if}
      {:else}
        <span class="muted">Every call is checked when its note is 7 days old.</span><span></span>
      {/if}
      <a class="btn" href="/record">Open the Record<Icon name="right" /></a>
    </div>
    <p class="note">Every note on your coins is on your Record, right or wrong. No note is rewritten or removed.</p>
  </section>
  <p class="note how"><a href="/guide">How it works</a>, step by step, from your coins to the result a week later.</p>
  <Foot />
{/if}

<style>
  .hero { padding: 24px 0 0; max-width: 900px; }
  .hero .h1 { font-size: 52px; max-width: 24ch; margin: 14px 0 16px; }
  /* The two front doors, side by side, with one rule between them. */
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
  .ways .or { margin-top: 12px; }
  .ways .field.sq { display: flex; gap: 8px; height: 56px; padding: 0 6px 0 16px; align-items: center; border: 1.5px solid var(--ink); border-radius: var(--r-lg); background: var(--sheet); margin-top: 20px; }
  .ways .field.sq input { flex: 1; min-width: 0; border: 0; background: none; color: var(--ink); font: inherit; font-size: 16px; outline: 0; }
  .ways .field.sq:focus-within { box-shadow: 0 0 0 3px var(--green-wash); }
  .ways .field.sq .btn { height: 44px; white-space: nowrap; }
  .join { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(3, 1fr); gap: 0 40px; }
  /* align-content: start keeps each step's text under its heading when a longer step makes the row taller. */
  .join li { padding: 18px 0; display: grid; grid-template-columns: 28px 1fr; gap: 4px 8px; align-content: start; }
  .join .n { font: 500 22px var(--serif); color: var(--ink-3); grid-row: 1 / span 2; }
  .join b { font: 500 20px/1.25 var(--serif); }
  .join li > span:last-child { color: var(--ink-2); font-size: 15px; grid-column: 2; }
  .two { display: grid; grid-template-columns: 1fr 1fr; gap: 0 56px; }
  .two h3 { font: 600 13px var(--sans); letter-spacing: 0.06em; text-transform: uppercase; color: var(--ink-3); padding: 18px 0 6px; }
  .get1 { list-style: none; margin: 0; padding: 0; }
  .get1 li { display: grid; grid-template-columns: 170px 1fr; gap: 16px; padding: 12px 0; border-top: 1px solid var(--rule); }
  .get1 b { font: 500 18px var(--serif); }
  .get1 span { color: var(--ink-2); font-size: 15px; }
  .how { margin-top: 22px; }
  .recline { display: grid; grid-template-columns: auto 1fr auto; gap: 28px; align-items: center; padding: 22px 0; border-bottom: 1px solid var(--rule); }
  .recline .big { font: 500 40px/1 var(--serif); letter-spacing: -0.02em; white-space: nowrap; }
  .recline .big small { font: 500 15px var(--sans); color: var(--ink-2); letter-spacing: 0; margin-left: 8px; }
  @media (max-width: 860px) {
    .hero .h1 { font-size: 34px; }
    .ways { grid-template-columns: 1fr; margin-top: 28px; }
    .ways > div { padding: 22px 0 24px; }
    .ways > div + div { padding: 22px 0 24px; border-left: 0; border-top: 1px solid var(--rule); }
    .ways :global(.look.big .f) { padding: 0 6px 0 14px; }
    .ways :global(.look.big .btn) { padding: 0 14px; }
    .ways .btn.lg { width: 100%; justify-content: center; }
    .join, .two { grid-template-columns: 1fr; }
    .get1 li { grid-template-columns: 1fr; gap: 2px; }
    .ways .field.sq { flex-direction: row; flex-wrap: nowrap; padding: 0 6px 0 14px; }
    .ways .field.sq input { width: auto; height: auto; text-align: left; padding: 0; }
    .ways .field.sq .btn { padding: 0 12px; width: auto; flex: none; }
    .recline { grid-template-columns: 1fr; gap: 10px; }
  }
</style>
