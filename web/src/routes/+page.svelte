<!-- Home, the coin desk. In reading order: the page name and the verdict; one field for a coin name or address, whose
     list shows matching coins (from the coins Mandate follows and its notes, each with whether Mandate has a call on
     it) and opens the first on Enter; a pasted wallet or Squads address turns the button into Show this wallet's coins or
     Check this Squads (GET /api/resolve). One line on what a coin page holds. Then Coins Mandate is following, from
     GET /api/record: one row per coin, newest change first, each opening its coin page, ending in the results line
     (First results on <date>; First results with counts; Results so far with a rate) linking to the Record. Before the
     first note it says when the first notes are written and lists the three dated steps. Then two small cards: Your
     wallet (signed in: the coins it holds, from GET /api/wallets/{address}) and Your team's Squads. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { api } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import type { Kill } from '$lib/types';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Help from '$lib/ui/Help.svelte';
  import Rate from '@platform/ui/components/Rate.svelte';
  import RecordingSince from '@platform/ui/components/RecordingSince.svelte';
  import { day, hhmm, short } from '$lib/format';
  import { NOT_READING, looksLikeAddress, readsAddresses, ticker, type Resolved } from '$lib/checkup';
  import { getRecord, type RecordOut, type RecordRow } from '$lib/record';
  import { getHoldings, type HoldingsPage } from '$lib/holdings';
  import { coinHref, coinIndex, matchCoins, whatIs, type Match } from '$lib/lookup';

  let kill = $state<Kill | null>(null);
  let rec = $state<RecordOut | null>(null);
  let recErr = $state(false);
  let checkHour = $state<number | null>(null);
  let coins = $state<Match[]>([]);
  let mineP = $state<HoldingsPage | null>(null);
  let mineErr = $state(false);

  onMount(() => {
    api<Kill>('/api/kill').then((k) => (kill = k)).catch(() => {});
    getRecord().then((x) => (rec = x), () => (recErr = true));
    coinIndex().then((x) => (coins = x.coins));
    api<{ daily_check_hour: number }>('/api/guide').then((g) => (checkHour = g.daily_check_hour)).catch(() => {});
    if (matchMedia('(min-width: 1024px)').matches) field?.focus({ preventScroll: true });
  });

  // ---- the one field: a coin by name, ticker or address; a pasted wallet or Squads is taken too ----
  let q = $state('');
  let bad = $state(false);
  let going = $state(false);
  let listOpen = $state(false);
  let active = $state(0);
  let field: HTMLInputElement;
  const live = $derived(readsAddresses(app.mode));
  const typed = $derived(q.trim());
  const isAddr = $derived(looksLikeAddress(typed));
  const matches = $derived(isAddr ? coins.filter((c) => c.mint === typed) : matchCoins(coins, typed));
  const showList = $derived(listOpen && matches.length > 0);
  // what a pasted address is, asked once typing stops
  let kindOf = $state<{ v: string; r: Resolved | null } | null>(null);
  $effect(() => {
    const v = typed;
    if (!looksLikeAddress(v) || coins.some((c) => c.mint === v)) return;
    const t = setTimeout(() => whatIs(v).then((r) => { if (typed === v) kindOf = { v, r }; }), 350);
    return () => clearTimeout(t);
  });
  const pasted = $derived(isAddr && kindOf?.v === typed ? kindOf.r?.kind ?? null : null);
  const button = $derived(pasted === 'wallet' ? "Show this wallet's coins" : pasted === 'squads' ? 'Check this Squads' : 'Look up this coin');

  function open(m: Match) {
    listOpen = false;
    goto(coinHref(m.id));
  }
  async function submit(e: SubmitEvent) {
    e.preventDefault();
    const v = typed;
    if (showList && matches[active]) return open(matches[active]);
    if (!v) {
      bad = true;
      field.focus();
      return;
    }
    if (isAddr) {
      going = true;
      const r = await whatIs(v);
      going = false;
      if (r?.kind === 'wallet') return goto(`/wallet/${encodeURIComponent(v)}`);
      if (r?.kind === 'mint' || r?.kind === 'coin') return goto(coinHref(r.id || v));
      // a Squads, or an address the core cannot place yet: the check-up finds out what it is
      return goto(`/checkup?a=${encodeURIComponent(v)}`);
    }
    if (matches[0]) return open(matches[0]);
    if (/^\$?[A-Za-z][A-Za-z0-9]{1,9}$/.test(v)) return goto(coinHref(ticker(v)));
    bad = true;
    field.focus();
  }
  function key(e: KeyboardEvent) {
    if (e.key === 'ArrowDown' && matches.length) {
      e.preventDefault();
      listOpen = true;
      active = (active + 1) % matches.length;
    } else if (e.key === 'ArrowUp' && matches.length) {
      e.preventDefault();
      listOpen = true;
      active = (active - 1 + matches.length) % matches.length;
    } else if (e.key === 'Escape') {
      listOpen = false;
    }
  }

  // ---- Coins Mandate is following: every number from GET /api/record ----
  const c = $derived(rec?.counts);
  const notes = $derived(rec?.notes ?? []);
  const short7 = (iso: string) => day(iso).replace(/ \d{4}$/, '');
  const changed = (x: RecordRow) => Math.max(Date.parse(x.written_at), x.conditions.last_broke_at ? Date.parse(x.conditions.last_broke_at) : 0);
  // one row per coin (its latest note), newest change first, never best first
  const rows = $derived.by(() => {
    const latest = new Map<string, RecordRow>();
    for (const n of notes) {
      const k = n.coin.mint || n.coin.symbol;
      const had = latest.get(k);
      if (!had || Date.parse(n.written_at) > Date.parse(had.written_at)) latest.set(k, n);
    }
    return [...latest.values()].sort((a, b) => changed(b) - changed(a)).slice(0, 10);
  });
  const lastChange = (x: RecordRow) => {
    const b = x.conditions.last_broke_at;
    return b && Date.parse(b) > Date.parse(x.written_at) ? `A condition broke, ${short7(b)}` : `Call written, ${short7(x.written_at)}`;
  };
  // before the first note: when the first notes are written (today, or the day named)
  const firstAt = $derived(rec?.first_notes_at ?? null);
  const firstAhead = $derived(!!firstAt && Date.parse(firstAt) > Date.now());
  const firstDay = $derived(firstAt ? (day(firstAt) === day(new Date()) ? `today, ${day(firstAt)}` : `on ${day(firstAt)}`) : '');
  const resultsDue = $derived(rec?.next_check_on ? short7(rec.next_check_on + (rec.next_check_on.length === 10 ? 'T00:00:00Z' : '')) : firstAt ? short7(new Date(Date.parse(firstAt) + 7 * 864e5).toISOString()) : '');
  const firstSteps = $derived.by(() => {
    if (!firstAt) return [];
    const t = new Date(firstAt);
    const dayWord = (x: Date) => {
      const d0 = Date.UTC(new Date().getUTCFullYear(), new Date().getUTCMonth(), new Date().getUTCDate());
      const n = Math.round((Date.UTC(x.getUTCFullYear(), x.getUTCMonth(), x.getUTCDate()) - d0) / 864e5);
      return n === 0 ? 'Today' : n === 1 ? 'Tomorrow' : short7(x.toISOString());
    };
    const out: [string, string][] = [[`${dayWord(t)}, ${hhmm(firstAt)} UTC`, 'First notes, on the Record as soon as they are written']];
    if (checkHour !== null) {
      const ck = new Date(Date.UTC(t.getUTCFullYear(), t.getUTCMonth(), t.getUTCDate() + 1, checkHour));
      out.push([`${dayWord(ck)}, ${hhmm(ck.toISOString())} UTC`, 'First daily check of their conditions']);
    }
    out.push([short7(new Date(t.getTime() + 7 * 864e5).toISOString()), 'First results: the first calls are a week old']);
    return out;
  });
  const condWords = (x: RecordRow) => {
    const s = x.conditions;
    if (!s.total) return 'None written';
    const out = [`${s.within} within limit`];
    if (s.close) out.push(`${s.close} close`);
    if (s.unknown) out.push(`${s.unknown} not checked today`);
    return out.join(', ');
  };

  // ---- Your wallet: the coins the signed-in wallet holds ----
  const mine = $derived(app.signedIn ? app.wallet : null);
  let mineFor = '';
  $effect(() => {
    const w = mine;
    if (!w || w === mineFor) return;
    mineFor = w;
    mineErr = false;
    getHoldings(w, null).then((x) => (mineP = x), () => (mineErr = true));
  });
  const mineCoins = $derived(mineP ? [...mineP.judged, ...mineP.listed].slice(0, 5) : []);
  const myTeam = $derived(app.signedIn ? (app.me?.teams?.[0] ?? null) : null);
</script>

<PublicFrame title="Mandate, a research desk for Solana coins">
  <Screen title="Mandate, a research desk for Solana coins" verdict="Look up a Solana coin before you buy it or keep holding it." {kill}>
    <form class="paste" novalidate role="search" aria-label="Look up a coin" onsubmit={submit}>
      <label for="addr">Coin name or address</label>
      <div class="row">
        <div class="combo">
          <input id="addr" name="q" bind:this={field} bind:value={q} autocomplete="off" spellcheck="false" placeholder="A name like Jupiter, a ticker like JUP, or an address"
            role="combobox" aria-autocomplete="list" aria-expanded={showList} aria-controls="addr-list" aria-activedescendant={showList ? `addr-o${active}` : undefined}
            aria-invalid={bad ? 'true' : undefined} aria-describedby={bad ? 'addr-hint addr-err' : 'addr-hint'}
            oninput={() => { listOpen = true; active = 0; bad = false; }} onkeydown={key} onfocus={() => (listOpen = true)} onblur={() => setTimeout(() => (listOpen = false), 150)} />
          {#if showList}
            <ul class="list" id="addr-list" role="listbox" aria-label="Matching coins">
              {#each matches as m, i (m.id)}
                <li id="addr-o{i}" role="option" aria-selected={i === active}>
                  <a href={coinHref(m.id)} tabindex="-1" onmousedown={(e) => e.preventDefault()} onclick={(e) => { e.preventDefault(); open(m); }}>
                    <b>{m.name || m.symbol}</b>{#if m.symbol}<span class="tk">{m.symbol}</span>{/if}<span class="addr">{short(m.mint)}</span>
                    <span class="has" class:on={m.call}>{m.call ? 'Mandate has a call on it' : 'No call yet'}</span>
                  </a>
                </li>
              {/each}
            </ul>
          {/if}
        </div>
        {#if bad}<p class="err" id="addr-err" role="alert"><Icon name="alert" />Mandate cannot find that. A coin name is short, like JUP. A Solana address is 32 to 44 letters and numbers. Check it was copied whole.</p>{/if}
        <button class="btn lg" type="submit" disabled={going}><Icon name={pasted === 'wallet' ? 'wallet' : pasted === 'squads' ? 'vault' : 'look'} />{button}</button>
      </div>
      <p class="hint" class:off={!live} id="addr-hint" aria-live="polite">{!live ? NOT_READING.field : 'A coin page holds the facts with their sources, the case for and against, what would prove it wrong, and past calls.'}</p>
    </form>

    <section class="sheet ledger" aria-label="Coins Mandate is following" aria-busy={!rec && !recErr}>
      <div class="bar"><span>Coins Mandate is following</span>{#if rec?.recording_since}<RecordingSince since={rec.recording_since} />{/if}</div>
      {#if !rec && !recErr}
        <div class="sk"><span class="skel" style="width:60%;height:20px"></span><span class="skel" style="width:40%;height:14px"></span></div>
      {:else if !rec}
        <p class="lline"><b>Mandate could not open its notes just now.</b><small>Nothing is lost. Try again in a minute, or open the Record.</small></p>
      {:else if c && !c.notes}
        <p class="lline"><b>{#if firstAhead && firstDay.startsWith('today')}Mandate writes its first 20 notes today at {hhmm(firstAt)} UTC.{:else}No calls yet.{/if}</b><small>{#if firstAhead && !firstDay.startsWith('today')}Mandate writes its first notes at {hhmm(firstAt)} UTC {firstDay}.{:else if firstAhead}{:else if rec?.first_failed && !rec?.first_writing && rec?.first_line}{rec.first_line}{:else}The first calls appear here as each one is finished.{/if} Each call says how a coin should do against SOL over the next 7 days, and what would prove it wrong.</small></p>
        {#if firstAhead && firstSteps.length}<ol class="steps">{#each firstSteps as [w, what] (w)}<li><b>{w}</b><span>{what}</span></li>{/each}</ol>{/if}
      {:else if c}
        <table class="tbl notes"><thead><tr><th>Coin</th><th>The call</th><th>Conditions <Help label="Conditions" /></th><th>Last change</th></tr></thead><tbody>
          {#each rows as x (x.id)}
            {@const sym = x.coin.symbol || short(x.coin.mint)}
            <tr class:broken={x.conditions.broken > 0} onclick={() => goto(coinHref(x.coin.mint || sym))}>
              <td class="cn"><a href={coinHref(x.coin.mint || sym)} onclick={(e) => e.stopPropagation()}><b>{sym}</b></a>{#if x.coin.name}<span>{x.coin.name}</span>{/if}</td>
              <td class="cl">{x.call?.said_words ?? 'No call'}</td>
              <td class="co">{condWords(x)}{#if x.conditions.broken}, <span class="bk"><Icon name="cross" />{x.conditions.broken} broken</span>{/if}</td>
              <td class="wr">{lastChange(x)}</td>
            </tr>
          {/each}
        </tbody></table>
      {/if}
      {#if rec && c}
        <div class="foot3">
          <span>
            {#if rec.rate_state === 'rate'}<b>Results so far:</b> <Help label="Results so far:" /> <Rate share={rec.rate} inline noun="calls" one="call" what="right after 7 days" />. 7 days only.
            {:else if c.graded}<b>First results:</b> <Help label="First results:" /> {c.graded} {c.graded === 1 ? 'call is' : 'calls are'} a week old, and {c.right} {c.right === 1 ? 'was' : 'were'} right. A rate appears at {rec.rate.min ?? 30} calls.
            {:else if resultsDue && !(firstAhead && firstSteps.length)}<b>First results on {resultsDue}.</b> That is when the first calls are a week old.
            {:else}Every call will be on the Record, right or wrong.{/if}
          </span>
          <a class="btn alt sm" href="/record">Open the Record<Icon name="right" /></a>
        </div>
      {/if}
    </section>

    <div class="two">
      <section class="sheet small" aria-label="Your wallet">
        <div class="bar"><span>Your wallet</span></div>
        <div class="pad">
          {#if mine}
            {#if mineCoins.length}
              <ul class="held">{#each mineCoins as h (h.mint)}<li><a href={coinHref(h.mint)}><b>{h.symbol || short(h.mint)}</b>{#if h.name}<span>{h.name}</span>{/if}</a></li>{/each}</ul>
            {:else if mineP}
              <p class="muted">{mineP.sentence}</p>
            {:else if mineErr}
              <p class="muted">Mandate could not read this wallet just now. Try again in a minute.</p>
            {:else}
              <span class="skel" style="width:60%;height:14px;display:block"></span>
            {/if}
            <a class="link" href={`/wallet/${encodeURIComponent(mine)}`}>Show this wallet's coins</a>
          {:else}
            <p class="muted">Paste a wallet address to see the coins it holds, each opening its coin page.</p>
            <a class="link" href="/wallet">Show a wallet's coins</a>
          {/if}
        </div>
      </section>
      <section class="sheet small" aria-label="Your team's Squads">
        <div class="bar"><span>Your team's Squads</span></div>
        <div class="pad">
          <p class="muted">The check-up reads who must sign, the money, the runway and a bad market day. Mandate only ever proposes; a person approves in Squads.</p>
          {#if myTeam}<a class="link" href={`/t/${myTeam.id}`}>Open {myTeam.name}</a>{:else}<a class="link" href="/check">Check this Squads</a>{/if}
        </div>
      </section>
    </div>
    <p class="faint" style="font-size:13px;margin-top:var(--s4)">Times are UTC · Data by CoinGecko API · Mandate writes its notes with AI, and code checks every number in them</p>
  </Screen>
</PublicFrame>

<style>
  .paste { background: var(--field); border-radius: var(--r-xl); box-shadow: var(--sh-card); padding: 20px 22px; display: grid; gap: 10px; max-width: 880px; }
  .paste label { font-weight: 600; font-size: 14px; }
  .paste .row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 10px; }
  .combo { position: relative; min-width: 0; }
  .paste input { width: 100%; height: 52px; border-radius: 12px; border: 1px solid var(--edge); background: var(--field); color: var(--ink); padding: 0 16px; font-family: var(--f-machine); font-size: 15px; min-width: 0; }
  .paste input::placeholder { font-family: var(--f-form); color: var(--ink-faint); }
  .paste input:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  .paste input[aria-invalid='true'] { border-color: var(--stamp); box-shadow: 0 0 0 1px var(--stamp); }
  .paste :global(.btn.lg) { height: 52px; padding: 0 22px; font-size: 16px; }
  .paste .row .btn { grid-column: 2; grid-row: 1; }
  .paste .row .err { grid-column: 1; grid-row: 2; }
  .paste .hint { font-size: 13px; color: var(--ink-soft); margin: 0; }
  .paste .hint.off { color: var(--ink); font-weight: 600; }
  .paste .err { color: var(--stamp); font-size: 14px; display: flex; gap: 6px; align-items: flex-start; margin: 0; }
  .paste .err :global(svg) { width: 15px; height: 15px; flex: none; margin-top: 3px; }
  .list { position: absolute; top: 56px; left: 0; right: 0; z-index: 20; list-style: none; margin: 0; padding: 4px; background: var(--field); border-radius: 12px; box-shadow: var(--sh-float); }
  .list a { display: grid; grid-template-columns: minmax(0, auto) auto minmax(0, 1fr) auto; gap: 10px; align-items: baseline; padding: 10px 12px; border-radius: 8px; text-decoration: none; color: var(--ink); }
  .list li[aria-selected='true'] a, .list a:hover { background: var(--stock); }
  .list b { font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .list .tk { font-size: 13px; color: var(--ink-soft); font-weight: 600; }
  .list .addr { font-size: 12px; color: var(--ink-faint); }
  .list .has { font-size: 13px; color: var(--ink-faint); white-space: nowrap; }
  .list .has.on { color: var(--accent-ink); font-weight: 600; }
  .ledger { margin-top: var(--s5); max-width: 880px; }
  .ledger .bar { display: flex; gap: 12px; align-items: center; }
  .ledger .bar > span:first-child { flex: 1; }
  .ledger .bar :global([data-component='RecordingSince']) { font: 400 13px var(--f-form); }
  .steps { list-style: none; margin: 0; padding: 4px 18px 14px; }
  .steps li { display: grid; grid-template-columns: 180px minmax(0, 1fr); gap: 12px; padding: 10px 0; border-top: 1px solid var(--rule); font-size: 14px; }
  .steps li:first-child { border-top: 0; }
  .steps span { color: var(--ink-soft); }
  .sk { display: grid; gap: 10px; padding: 16px 18px; }
  .lline { margin: 0; padding: 14px 18px 12px; font-size: 17px; line-height: 1.4; border-bottom: 1px solid var(--rule); }
  .lline b { font-weight: 650; }
  .lline small { display: block; font-size: 13px; color: var(--ink-faint); margin-top: 4px; }
  .notes td, .notes th { padding: 10px; vertical-align: top; font-size: 14px; }
  .notes td:first-child, .notes th:first-child { padding-left: 18px; }
  .notes tbody tr { cursor: pointer; }
  .notes tbody tr:hover td { background: var(--stock); }
  .notes .cn a { color: var(--ink); text-decoration: none; }
  .notes .cn b { display: block; font-weight: 650; }
  .notes .cn span { font-size: 12px; color: var(--ink-faint); }
  .notes td.co, .notes td.wr { color: var(--ink-soft); font-size: 13px; }
  .notes tr.broken td { background: var(--stamp-tint); }
  .bk { display: inline-flex; gap: 4px; align-items: center; color: var(--stamp); font-weight: 600; white-space: nowrap; }
  .bk :global(svg) { width: 13px; height: 13px; }
  .ledger .foot3 { display: flex; justify-content: space-between; gap: 12px; align-items: center; padding: 12px 18px; border-top: 1px solid var(--rule); font-size: 14px; color: var(--ink-soft); }
  .ledger .foot3 b { color: var(--ink); }
  .two { display: grid; grid-template-columns: 1fr 1fr; gap: var(--s4); margin-top: var(--s5); max-width: 880px; }
  .small .pad { padding: 12px 18px 16px; display: grid; gap: 10px; justify-items: start; }
  .small p { margin: 0; font-size: 14px; }
  .held { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: 6px 16px; }
  .held a { text-decoration: none; color: var(--ink); display: inline-flex; gap: 6px; align-items: baseline; }
  .held span { font-size: 12px; color: var(--ink-faint); }
  @media (pointer: coarse) { .list a { min-height: 44px; } }
  @media (max-width: 1023px) {
    .paste { padding: 16px; }
    .paste .row { grid-template-columns: minmax(0, 1fr); }
    .paste .row .btn, .paste .row .err { grid-column: 1; grid-row: auto; }
    .paste input { font-size: 14px; }
    .list a { grid-template-columns: minmax(0, 1fr) auto; }
    .list .addr { display: none; }
    .list .has { grid-column: 1 / -1; }
    .ledger .bar { flex-wrap: wrap; }
    .lline { padding: 12px 14px; font-size: 16px; }
    .steps { padding: 4px 14px 12px; }
    .steps li { grid-template-columns: 1fr; gap: 2px; }
    .notes thead { display: none; }
    .notes tr { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 2px 12px; padding: 10px 14px; border-top: 1px solid var(--rule); }
    .notes tr.broken { background: var(--stamp-tint); }
    .notes td { padding: 0 !important; border: 0 !important; display: block; height: auto !important; background: none !important; min-width: 0; }
    .notes td.cl { grid-column: 2; grid-row: 1; text-align: right; }
    .notes td.co, .notes td.wr { grid-column: 1 / -1; }
    .ledger .foot3 { flex-direction: column; align-items: flex-start; padding: 12px 14px; }
    .two { grid-template-columns: minmax(0, 1fr); }
  }
</style>
