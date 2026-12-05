<!-- Running Mandate. Everyone sees one line: whether Mandate is running. The wallets that run it also see the
     rules that decide which holdings get research, as they run. -->
<script lang="ts">
  import { app } from '$lib/state/app.svelte';
  import { short, day, hhmm } from '$lib/format';
  import { api } from '$lib/api';
  import { getGuide, hourUTC, type GuideFacts } from '$lib/activity';
  import Foot from '$lib/kit/Foot.svelte';

  let g = $state<GuideFacts | null>(null);
  getGuide().then((x) => (g = x), () => {});
  // GET /api/status: whether Mandate is running, when the last daily check finished and when the next starts
  let st = $state<{ running: boolean; last_check_at: string | null; next_check_at: string | null } | null>(null);
  api<typeof st>('/api/status').then((x) => (st = x), () => {});
  const checks = $derived(st ? [st.last_check_at ? `The last daily check finished on ${day(st.last_check_at)} at ${hhmm(st.last_check_at)} UTC.` : 'The first daily check has not run yet.', st.next_check_at ? `The next is on ${day(st.next_check_at)} from ${hhmm(st.next_check_at)} UTC.` : ''].filter(Boolean).join(' ') : '');
  const admin = $derived(app.me?.role === 'admin');
  const paused = $derived(!!app.mode?.killed || st?.running === false);
  const whole = (v: number) => '$' + v.toLocaleString('en-US');
  const hr = $derived(g?.holdings_rules);
</script>

<svelte:head><title>Running Mandate · Mandate</title></svelte:head>
<header class="ph">
  <p class="eyebrow">Running Mandate{#if admin} · admin wallet <span class="mono">{short(app.wallet)}</span>{/if}</p>
  <h1 class="h1">{paused ? 'Mandate is paused.' : 'Mandate is running.'}</h1>
  <p class="lede">{paused ? 'Nothing new is written or proposed while it is paused. Calls already written are still checked after 7 days.' : checks || (g ? `Every condition is checked each day from ${hourUTC(g.daily_check_hour)} UTC, and every call ${g.horizon_days} days after its note.` : '')}</p>
  {#if !admin}<p class="note">The controls on this page are for the wallets that run Mandate. If you run it, sign in with that wallet.</p>{/if}
</header>
{#if admin && hr}
  <section class="sec">
    <header><h2 class="h2">Which holdings get research</h2><span class="by">Applied in code to every wallet, before any research</span></header>
    <ul class="rows sw">
      <li><span><b>Least value held</b><small>A coin in a wallet is researched when the wallet holds at least this much of it</small></span><b>{whole(hr.min_value)}</b></li>
      <li><span><b>Trades in the last 24 hours</b><small>From CoinGecko onchain; fewer than this is no live market</small></span><b>{hr.min_trades_24h}</b></li>
      <li><span><b>Money in its pools</b><small>From CoinGecko onchain; less than this is no live market</small></span><b>{whole(hr.min_pool_usd)}</b></li>
      <li><span><b>Most coins researched in one wallet</b><small>Largest holdings first; the rest are listed with "Research it anyway"</small></span><b>{hr.max_coins}</b></li>
    </ul>
    <p class="note">Never researched, whatever the numbers: stablecoins and coins no longer listed. These are set where Mandate is installed; a change applies from the next wallet read, and notes already written stay and keep being checked.</p>
  </section>
{/if}
<Foot />

<style>
  .ph .note { margin-top: 20px; }
  .sw > li { grid-template-columns: 1fr auto; align-items: center; }
  .sw b { font-weight: 600; }
  .sw small { display: block; color: var(--ink-3); font-size: 13px; }
</style>
