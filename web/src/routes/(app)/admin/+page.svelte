<!-- Running Mandate. Everyone sees one line: whether Mandate is running and when it last checked. The wallets that
     run it also get four tabs: the switches (GET and PUT /api/admin/controls), what Mandate is doing now
     (GET /api/admin/queue), what today cost (GET /api/admin/costs) and the rules that decide which holdings get
     research (GET and PUT /api/admin/holdings-rules). -->
<script lang="ts">
  import { app } from '$lib/state/app.svelte';
  import { short, day, hhmm, plural } from '$lib/format';
  import { api, send, ApiError } from '$lib/api';
  import { page } from '$app/state';
  import Mark from '$lib/kit/Mark.svelte';
  import Dialog from '$lib/kit/Dialog.svelte';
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

  type Part = { part: string; label: string; help?: string; on: boolean; known?: boolean; by?: string | null; at?: string | null };
  type Cost = { label: string; usd: number; cap_usd: number | null };
  const TABS: [string, string][] = [['controls', 'Controls'], ['queue', 'Queue'], ['costs', 'Costs'], ['rules', 'Holdings rules']];
  const tab = $derived(TABS.some(([k]) => k === page.url.searchParams.get('tab')) ? (page.url.searchParams.get('tab') as string) : 'controls');
  let parts = $state<Part[] | null>(null);
  let partsErr = $state('');
  let costs = $state<Cost[] | null>(null);
  let costsErr = $state('');
  let busy = $state('');
  let putErr = $state('');
  const said = (e: unknown, plain: string) => (e instanceof ApiError && e.sentence ? e.sentence : plain);
  let asked = false;
  $effect(() => {
    if (!admin || asked) return;
    asked = true;
    api<{ parts: Part[] }>('/api/admin/controls').then((x) => (parts = x.parts ?? []), (e) => (partsErr = said(e, 'Mandate could not read the switches just now. Try again in a minute.')));
    api<Job[]>('/api/admin/queue').then((x) => (jobs = x ?? []), (e) => (jobsErr = said(e, 'Mandate could not read the queue just now. Try again in a minute.')));
    api<Saved>('/api/admin/holdings-rules').then((x) => (saved = x), () => {});
    api<Cost[]>('/api/admin/costs').then((x) => (costs = x ?? []), (e) => (costsErr = said(e, 'Mandate could not read the costs just now. Try again in a minute.')));
  });
  // pausing all of Mandate asks first; every other switch changes at once
  let asking = $state<Part | null>(null);
  const press = (pt: Part) => (pt.part === 'everything' && pt.on ? void (asking = pt) : void flip(pt));
  async function flip(pt: Part) {
    asking = null;
    if (busy) return;
    busy = pt.part;
    putErr = '';
    try {
      const x = await api<{ parts: Part[] }>(`/api/admin/controls/${encodeURIComponent(pt.part)}`, send('PUT', { on: !pt.on }));
      parts = x.parts ?? parts;
    } catch (e) {
      putErr = said(e, `${pt.label} was not changed. Try again in a minute.`);
    }
    busy = '';
  }
  type Job = { job: string; coin: string; asked_at: string | null; state_words: string; retry?: boolean };
  let jobs = $state<Job[] | null>(null);
  let jobsErr = $state('');
  const noYear = (iso: string | null | undefined) => (iso ? `${day(iso).replace(/ \d{4}$/, '')}, ${hhmm(iso)} UTC` : '');

  type Rules = { min_value: number; min_trades_24h: number; min_pool_usd: number; max_coins: number };
  type Saved = { rules: Rules; saved?: boolean; by?: string | null; at?: string | null; note?: string | null };
  let saved = $state<Saved | null>(null);
  const rules = $derived<Rules | null>(saved?.rules ?? hr ?? null);
  const RULES: { key: keyof Rules; name: string; help: string; money: boolean }[] = [
    { key: 'min_value', name: 'Least value held', help: 'A coin in a wallet is researched when the wallet holds at least this much of it', money: true },
    { key: 'min_trades_24h', name: 'Trades in the last 24 hours', help: 'From CoinGecko onchain; fewer than this is no live market', money: false },
    { key: 'min_pool_usd', name: 'Money in its pools', help: 'From CoinGecko onchain; less than this is no live market', money: true },
    { key: 'max_coins', name: 'Most coins researched in one wallet', help: 'Largest holdings first; the rest are listed with "Research it anyway"', money: false },
  ];
  let editing = $state<keyof Rules | null>(null);
  let val = $state('');
  let ruleErr = $state('');
  let saving = $state(false);
  function change(k: keyof Rules) { if (!rules) return; editing = k; val = String(rules[k]); ruleErr = ''; }
  async function save(e: Event) {
    e.preventDefault();
    if (!editing || saving) return;
    const n = Number(val.replace(/[$,\s]/g, ''));
    if (!Number.isFinite(n) || n < 0) return void (ruleErr = 'Enter a number.');
    saving = true;
    ruleErr = '';
    try {
      saved = await api<Saved>('/api/admin/holdings-rules', send('PUT', { [editing]: n }));
      editing = null;
    } catch (err) {
      ruleErr = said(err, 'The rule was not changed. Try again in a minute.');
    }
    saving = false;
  }

  const off = $derived((parts ?? []).filter((x) => x.known !== false && !x.on).length);
  const dollars = (v: number) => '$' + v.toFixed(2);
  const today = $derived(day(new Date()).replace(/ \d{4}$/, ''));
  const sum = $derived((costs ?? []).reduce((t, c) => t + c.usd, 0));
  const cap = $derived((costs ?? []).every((c) => c.cap_usd != null) ? (costs ?? []).reduce((t, c) => t + (c.cap_usd ?? 0), 0) : null);
</script>

<svelte:head><title>{admin ? 'Running Mandate' : 'No page here'} · Mandate</title></svelte:head>
{#if !app.loaded}
  <p class="wait" aria-busy="true"></p>
{:else if !admin}
  <!-- anyone who is not an admin wallet gets the ordinary not-found page -->
  <header class="ph">
    <p class="eyebrow">No page here</p>
    <h1 class="h1">There is no page at this address.</h1>
    <p class="lede">Enter a wallet or a coin in the field above, or go back to the start.</p>
    <p class="act"><a class="btn" href="/">Go to the start</a></p>
  </header>
{:else}
<header class="ph">
  <p class="eyebrow">Running Mandate{#if admin}{' · '}admin wallet <span class="mono">{short(app.wallet)}</span>{/if}</p>
  <h1 class="h1">{paused ? 'Mandate is paused.' : `Mandate is running.${admin && off ? (off === 1 ? ' One part is paused.' : ` ${off} parts are paused.`) : ''}`}</h1>
  <p class="lede">{paused ? 'Nothing new is written or proposed while it is paused. Calls already written are still checked after 7 days.' : checks || (g ? `Every condition is checked each day from ${hourUTC(g.daily_check_hour)} UTC, and every call ${g.horizon_days} days after its note.` : '')}</p>
</header>
{#if admin}
  <nav class="tabs2" aria-label="Running Mandate">{#each TABS as [k, l] (k)}<a href="/admin?tab={k}" aria-current={k === tab ? 'page' : undefined}>{l}</a>{/each}</nav>
{/if}
{#if admin && tab === 'controls'}
  <section class="sec tabbed">
    <header><h2 class="h2">What is switched on</h2><span class="by">A switch takes effect before the next piece of work starts</span></header>
    {#if partsErr}<p class="lede">{partsErr}</p>
    {:else if !parts}<p class="wait">Reading the switches…</p>
    {:else}
      {#if putErr}<p class="err" role="alert">{putErr}</p>{/if}
      <ul class="rows sw3">
        {#each parts as pt (pt.part)}
          <li>
            <span><b>{pt.label}</b>{#if pt.help}<small>{pt.help}</small>{/if}</span>
            {#if pt.known === false}<Mark st="unknown" word="Not known" />{:else if pt.on}<Mark st="holds" word="On" />{:else}<Mark st="out" word="Paused" />{/if}
            {#if pt.known === false}<span></span>{:else}<button class="btn sm" disabled={!!busy} onclick={() => press(pt)}>{busy === pt.part ? 'Changing…' : pt.on ? 'Pause' : 'Switch on'}</button>{/if}
            {#if pt.known === false}<small class="faint why">Mandate could not read this switch just now.</small>
            {:else if !pt.on && pt.by}<small class="faint why">Paused by <span class="mono">{pt.by}</span>{pt.at ? ` on ${day(pt.at).replace(/ \d{4}$/, '')}` : ''}</small>{/if}
          </li>
        {/each}
      </ul>
      <p class="note">Paused means no new work starts; work already running finishes. Pausing never stops a call that is already written from being checked after 7 days.</p>
    {/if}
  </section>
{:else if admin && tab === 'queue'}
  <section class="sec tabbed">
    <header><h2 class="h2">What Mandate is doing now</h2><span class="by">{jobs?.length ? `${plural(jobs.length, 'job', 'jobs')}, newest first` : 'Newest first'}</span></header>
    {#if jobsErr}<p class="lede">{jobsErr}</p>
    {:else if !jobs}<p class="wait">Reading the queue…</p>
    {:else if !jobs.length}<p class="lede">Nothing is running or waiting.</p>
    {:else}
      <div class="jobs" role="table" aria-label="Work in the queue">
        <div class="jh" role="row"><span role="columnheader">Work</span><span role="columnheader">Coin</span><span role="columnheader">Asked</span><span role="columnheader">Where it is</span></div>
        {#each jobs as j, i (i)}
          <div role="row"><span class="jn"><b role="cell">{j.job}</b><span class="jc" role="cell"><span class="dot" aria-hidden="true">{' · '}</span>{j.coin}</span></span><span class="ja" role="cell">{noYear(j.asked_at)}</span><span class="jw" role="cell">{j.state_words}{#if j.retry}<small>Mandate tries again by itself.</small>{/if}</span></div>
        {/each}
      </div>
    {/if}
  </section>
{:else if admin && tab === 'costs'}
  <section class="sec tabbed">
    <header><h2 class="h2">What Mandate cost on {today}</h2><span class="by">Each line stops at its daily limit · resets 00:00 UTC</span></header>
    {#if costsErr}<p class="lede">{costsErr}</p>
    {:else if !costs}<p class="wait">Reading the costs…</p>
    {:else if !costs.length}<p class="lede">Nothing has been spent today.</p>
    {:else}
      <ul class="rows cost">
        {#each costs as c (c.label)}
          <li><b>{c.label}</b><span class="bar"><i style="width:{c.cap_usd ? Math.min(100, (c.usd / c.cap_usd) * 100) : 0}%"></i></span><span class="n">{c.cap_usd != null ? `${dollars(c.usd)} of ${dollars(c.cap_usd)}` : dollars(c.usd)}</span></li>
        {/each}
      </ul>
      <p class="note">AI today: {cap != null ? `${dollars(sum)} of ${dollars(cap)}` : dollars(sum)}. When a line reaches its limit, visitors see "No new notes until 00:00 UTC." and nothing about the limit.</p>
    {/if}
  </section>
{:else if admin && rules}
  <section class="sec tabbed">
    <header><h2 class="h2">Which holdings get research</h2><span class="by">Applied in code to every wallet, before any research</span></header>
    <ul class="rows sw3 rl">
      {#each RULES as r (r.key)}
        <li>
          <span><b>{r.name}</b><small>{r.help}</small></span>
          {#if editing === r.key}
            <form class="ed" onsubmit={save}>
              <label class="in">{#if r.money}<span>$</span>{/if}<input inputmode="decimal" aria-label={r.name} bind:value={val} /></label>
              <button class="btn go sm" disabled={saving}>{saving ? 'Saving…' : 'Save'}</button><button type="button" class="btn sm" onclick={() => (editing = null)}>Cancel</button>
            </form>
            {#if ruleErr}<small class="err why" role="alert">{ruleErr}</small>{/if}
          {:else}
            <b class="v">{r.money ? whole(rules[r.key]) : rules[r.key]}</b>
            <button class="btn sm" disabled={!saved} onclick={() => change(r.key)}>Change</button>
          {/if}
        </li>
      {/each}
    </ul>
    {#if saved?.by && saved.at}<p class="note">Last changed by <span class="mono">{saved.by}</span> on {noYear(saved.at)}.</p>{/if}
    <p class="note">Never researched, whatever the numbers: stablecoins and coins no longer listed. {saved?.note ?? 'A change applies from the next wallet read; notes already written stay and keep being checked.'}</p>
  </section>
{/if}
{#if asking}
  <Dialog title="Pause all of Mandate?" onclose={() => (asking = null)}>
    <p>No new notes, checks or deep dives start until an admin wallet switches it on. Work already running finishes.</p>
    <div class="acts"><button class="btn go" onclick={() => (asking = null)}>Keep it running</button><button class="btn" onclick={() => asking && flip(asking)}>Pause everything</button></div>
  </Dialog>
{/if}
{/if}
<Foot />

<style>
  .act { margin-top: 20px; }
  .sec.tabbed { margin-top: 28px; }
  .wait { padding: 18px 0; color: var(--ink-2); }
  .err { padding: 12px 0 0; color: var(--red); }
  .sw3 > li { grid-template-columns: 1fr 150px 104px; align-items: center; }
  .sw3 b { font-weight: 600; }
  .sw3 small { display: block; color: var(--ink-3); font-size: 13px; }
  .sw3 .why { grid-column: 1 / -1; }
  .rl .v { text-align: right; }
  .rl .ed { grid-column: 2 / -1; display: flex; gap: 8px; align-items: center; justify-content: flex-end; }
  .rl .ed .btn { width: auto; }
  .rl .in { display: inline-flex; align-items: center; gap: 4px; height: 36px; padding: 0 10px; border: 1.5px solid var(--ink); border-radius: var(--r); background: var(--sheet); }
  .rl .in input { width: 88px; border: 0; outline: 0; background: none; color: var(--ink); font: inherit; text-align: right; }
  .rl .err { padding: 0; }
  .jobs > div { display: grid; grid-template-columns: 160px 200px 200px minmax(0, 1fr); gap: 4px 16px; align-items: baseline; padding: 12px 0; border-bottom: 1px solid var(--rule); }
  .jobs .jh { font: 500 12.5px var(--sans); color: var(--ink-3); padding: 10px 0 8px; border-bottom-color: var(--rule-2); }
  .jobs b { font-weight: 600; }
  .jobs .jn { display: contents; }
  .jobs .dot { display: none; }
  .jobs small { display: block; color: var(--ink-3); font-size: 13px; }
  .sw3 .btn { width: 104px; justify-content: center; }
  .cost > li { grid-template-columns: 220px 1fr 150px; align-items: center; }
  .cost b { font-weight: 600; }
  .cost .bar { height: 8px; background: var(--sunk); border-radius: 4px; }
  .cost .bar i { display: block; height: 100%; background: var(--ink); border-radius: 4px; }
  .cost .n { text-align: right; }
  @media (max-width: 860px) {
    .jobs .jh { display: none; }
    .jobs > div { grid-template-columns: 1fr; }
    .jobs .jn { display: block; }
    .jobs .dot { display: inline; }
    .jobs .jw { order: 2; }
    .jobs .ja { order: 3; color: var(--ink-3); font-size: 14px; }
  }
  @media (max-width: 860px) { .sw3 > li, .cost > li { grid-template-columns: 1fr; gap: 6px; } .cost .n { text-align: left; } .sw3 .btn { width: max-content; } .rl .v { text-align: left; } .rl .ed { grid-column: 1; justify-content: flex-start; flex-wrap: wrap; } }
</style>
