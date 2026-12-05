<!-- Home. In reading order: the page name and the verdict; the lookup card (one field whose list shows up to 6 matching
     coins from GET /api/search, each with whether Mandate has a note on it; a pasted wallet or Squads address changes
     the button and the hint before anything opens, from GET /api/resolve; three coins to try; one quiet line for a
     wallet or a Squads); Changed since yesterday (GET /api/changed, worst first, 5 at most; not shown before the first
     daily check); Mandate's record (the ledger line and the results line from GET /api/record; before the first note,
     the three dated steps); two second-weight cards, Your wallet and Your team's Squads; the footer. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { api } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import type { Kill } from '$lib/types';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Help from '$lib/ui/Help.svelte';
  import Rate from '@platform/ui/components/Rate.svelte';
  import { day, hhmm, short, longDay } from '$lib/format';
  import { NOT_READING, looksLikeAddress, readsAddresses, ticker, type Resolved } from '$lib/checkup';
  import { getRecord, type RecordOut } from '$lib/record';
  import { getChanged, dd, STATE, FOOT, type ChangedOut } from '$lib/desk';
  import { coinHref, findCoins, lookupHref, whatIs, type Match } from '$lib/lookup';

  const TRY = ['JUP', 'BONK', 'SOL'];
  let kill = $state<Kill | null>(null);
  let rec = $state<RecordOut | null>(null);
  let recErr = $state(false);
  let ch = $state<ChangedOut | null>(null);
  let checkHour = $state<number | null>(null);

  onMount(() => {
    const u = page.url.searchParams;
    if (u.get('go') === '1' && u.get('q')) {
      lookupHref(u.get('q')!).then((to) => { if (to) goto(to, { replaceState: true }); else { q = u.get('q')!; bad = true; } });
    }
    api<Kill>('/api/kill').then((k) => (kill = k)).catch(() => {});
    getRecord().then((x) => (rec = x), () => (recErr = true));
    getChanged().then((x) => (ch = x), () => {});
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
  let found = $state<{ v: string; m: Match[] }>({ v: '', m: [] });
  $effect(() => {
    const v = typed;
    if (!v || v.length > 44) return;
    const t = setTimeout(() => findCoins(v).then((m) => { if (typed === v) found = { v, m }; }), 120);
    return () => clearTimeout(t);
  });
  const matches = $derived(found.v === typed && !isAddr ? found.m : []);
  const known = $derived(isAddr && found.v === typed ? (found.m.find((m) => m.mint === typed) ?? null) : null);
  const showList = $derived(listOpen && !!typed && !isAddr && typed.length <= 24 && found.v === typed);
  // what a pasted address is, asked once typing stops
  let kindOf = $state<{ v: string; r: Resolved | null } | null>(null);
  $effect(() => {
    const v = typed;
    if (!looksLikeAddress(v)) return;
    const t = setTimeout(() => whatIs(v).then((r) => { if (typed === v) kindOf = { v, r }; }), 350);
    return () => clearTimeout(t);
  });
  const pasted = $derived(isAddr && kindOf?.v === typed ? kindOf.r?.kind ?? null : null);
  const button = $derived(pasted === 'wallet' ? "Show this wallet's coins" : pasted === 'squads' ? 'Check this Squads' : 'Look up this coin');
  const HINT = 'You get the facts with their sources, the case for and against, and what would prove it wrong.';
  const hint = $derived.by(() => {
    if (!live) return NOT_READING.field;
    if (known) return `That is the address of ${known.symbol || short(known.mint)}.`;
    if (pasted === 'wallet') return 'That is a wallet address. You get the coins it holds, each with its coin page.';
    if (pasted === 'squads') return 'That is a Squads address. You get its check-up: who must sign and what it holds.';
    if (!isAddr && typed.length > 24) return 'Keep going. A Solana address is 32 to 44 letters and numbers.';
    return HINT;
  });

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
    if (/^\$?[A-Za-z0-9][A-Za-z0-9 .-]{1,23}$/.test(v)) {
      going = true;
      const to = await lookupHref(v);
      going = false;
      if (to) return goto(to);
      return goto(coinHref(ticker(v.replace(/[^A-Za-z0-9$]/g, ''))));
    }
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

  // ---- Mandate's record: every number from GET /api/record ----
  const c = $derived(rec?.counts);
  const brokenTotal = $derived((rec?.notes ?? []).reduce((a, x) => a + (x.conditions.broken || 0), 0));
  const short7 = (iso: string) => day(iso).replace(/ \d{4}$/, '');
  const since = $derived(rec?.recording_since ? longDay(rec.recording_since).replace(/ \d{4}$/, '') : '');
  const firstAt = $derived(rec?.first_notes_at ?? null);
  const firstAhead = $derived(!!firstAt && Date.parse(firstAt) > Date.now());
  const resultsDue = $derived(rec?.next_check_on ? short7(rec.next_check_on + (rec.next_check_on.length === 10 ? 'T00:00:00Z' : '')) : firstAt ? short7(new Date(Date.parse(firstAt) + 7 * 864e5).toISOString()) : '');
  const firstSteps = $derived.by(() => {
    if (!firstAt) return [];
    const t = new Date(firstAt);
    const out: [string, string][] = [[`${short7(firstAt)}, ${hhmm(firstAt)} UTC`, 'First notes, on the Record as soon as they are written']];
    if (checkHour !== null) {
      const ck = new Date(Date.UTC(t.getUTCFullYear(), t.getUTCMonth(), t.getUTCDate() + 1, checkHour));
      out.push([`${short7(ck.toISOString())}, ${hhmm(ck.toISOString())} UTC`, 'First daily check of their conditions']);
    }
    out.push([short7(new Date(t.getTime() + 7 * 864e5).toISOString()), 'First results: the first calls are a week old']);
    return out;
  });
  const hourWord = $derived(checkHour !== null ? `${String(checkHour).padStart(2, '0')}:00 UTC` : '');
</script>

<PublicFrame title="Mandate, for anyone buying or keeping a Solana coin">
  <Screen title="Mandate, for anyone buying or keeping a Solana coin" verdict="Mandate writes down what would prove it wrong. Then it keeps checking." {kill}>
    <div class="home">
      <form class="paste" novalidate role="search" aria-label="Look up a coin" onsubmit={submit}>
        <label for="addr">Look up a coin</label>
        <div class="row">
          <div class="combo">
            <span class="glyph"><Icon name="look" /></span>
            <input id="addr" name="q" bind:this={field} bind:value={q} autocomplete="off" spellcheck="false" placeholder="Coin name or address, like JUP"
              role="combobox" aria-autocomplete="list" aria-expanded={showList} aria-controls="addr-list" aria-activedescendant={showList && matches.length ? `addr-o${active}` : undefined}
              aria-invalid={bad ? 'true' : undefined} aria-describedby={bad ? 'addr-hint addr-err' : 'addr-hint'}
              oninput={() => { listOpen = true; active = 0; bad = false; }} onkeydown={key} onfocus={() => (listOpen = true)} onblur={() => setTimeout(() => (listOpen = false), 150)} />
            {#if showList}
              <div class="list" id="addr-list" role="listbox" aria-label="Matching coins">
                {#each matches as m, i (m.id)}
                  <a id="addr-o{i}" role="option" aria-selected={i === active} href={coinHref(m.id)} tabindex="-1" onmousedown={(e) => e.preventDefault()} onclick={(e) => { e.preventDefault(); open(m); }}>
                    <b>{m.symbol || short(m.mint)}</b><span class="nm">{m.name}<span class="addr">{short(m.mint)}</span></span>
                    <small class:has={m.has_note}>{m.has_note ? 'Mandate has a note on it' : 'No note yet'}</small>
                  </a>
                {:else}
                  <p>No coin Mandate knows starts with "{typed}". Press Enter to search every Solana coin, or paste its address.</p>
                {/each}
              </div>
            {/if}
          </div>
          {#if bad}<p class="err" id="addr-err" role="alert"><Icon name="alert" />Mandate cannot find that. A coin name is short, like JUP. A Solana address is 32 to 44 letters and numbers.</p>{/if}
          <button class="btn lg" type="submit" disabled={going}>{button}</button>
        </div>
        <p class="hint" class:off={!live} id="addr-hint" aria-live="polite">{hint}</p>
        <p class="or">Try: {#each TRY as t (t)}<a href={coinHref(t)}>{t}</a>{/each}</p>
        <p class="also">Also takes a wallet or a Squads address. You do not sign in, and Mandate never asks for a key.</p>
      </form>

      {#if ch && !ch.first_day}
        <section class="sheet below" aria-label="Changed since yesterday">
          <div class="bar"><span>Changed since yesterday</span>{#if ch.last_check_at}<span class="faint" style="font-weight:400;font-size:13px;padding-right:10px">{dd(ch.last_check_at)}{hourWord ? `, after the ${hourWord} check` : ''}</span>{/if}</div>
          {#if ch.rows.length}
            <ul class="chg">
              {#each ch.rows as r, i (i)}
                <li><a href={r.href}>
                  {#if r.state === 'fact'}<span class="dotm"><Icon name="dot" /></span>{:else}<span class="stw {r.state}"><Icon name={STATE[r.state][1]} /></span>{/if}
                  <span class="sym">{r.coin}</span><span class="tx"><b>{r.head}</b> {r.text}</span><span class="when">See {r.coin}</span>
                </a></li>
              {/each}
            </ul>
            {#if ch.more}<p class="grades">{ch.more} more {ch.more === 1 ? 'change' : 'changes'} on {dd(ch.last_check_at)}. Each is on its coin's page and on the Record.</p>{/if}
          {:else}
            <p class="muted" style="padding:16px 18px;margin:0">Nothing has changed since yesterday's check.</p>
          {/if}
        </section>
      {/if}

      <section class="sheet ledger below" aria-label="Mandate's record" aria-busy={!rec && !recErr}>
        <div class="bar"><span>Mandate's record</span></div>
        {#if !rec && !recErr}
          <div class="sk"><span class="skel" style="width:60%;height:20px"></span><span class="skel" style="width:40%;height:14px"></span></div>
        {:else if !rec}
          <p class="lline"><b>Mandate could not open its notes just now.</b><small>Nothing is lost. Try again in a minute, or open the Record.</small></p>
        {:else if c && !c.notes}
          <p class="lline" style="border:0"><b>{#if firstAhead}Mandate writes its first notes at {hhmm(firstAt)} UTC on {short7(firstAt!)}.{:else if rec.first_failed && !rec.first_writing && rec.first_line}{rec.first_line}{:else}No notes yet.{/if}</b><small>One note a coin, each with the conditions that would prove it wrong. You can look up any coin now: its facts are ready in seconds.</small></p>
          {#if firstAhead && firstSteps.length}<ol class="dates">{#each firstSteps as [w, what] (w)}<li><b>{w}</b><span>{what}</span></li>{/each}</ol>{/if}
        {:else if c}
          <p class="lline"><b>Written down{since ? ` since ${since}` : ''}: {c.notes} {c.notes === 1 ? 'note' : 'notes'}, {c.conditions} {c.conditions === 1 ? 'condition' : 'conditions'}. {brokenTotal ? `${brokenTotal} ${brokenTotal === 1 ? 'has' : 'have'} broken` : 'None has broken yet'}.</b><small>Each note's fingerprint went to Solana the moment it was written, so nobody can change it later · Data by CoinGecko API</small></p>
          <p class="grades" style="border-top:0">
            {#if rec.rate_state === 'rate'}<b>Results so far:</b> <Help label="Results so far:" /> <Rate share={rec.rate} inline noun="calls" one="call" what="right after 7 days" />. 7 days only.
            {:else if c.graded}<b>First results:</b> <Help label="First results:" /> {c.graded} {c.graded === 1 ? 'call is' : 'calls are'} a week old, and {c.right} {c.right === 1 ? 'was' : 'were'} right. A rate appears at {rec.rate.min ?? 30} calls. 7 days only.
            {:else if resultsDue}<b>First results on {resultsDue}.</b> That is when the first calls are a week old.
            {:else}Every note will be on the Record, right or wrong.{/if}
          </p>
          <div class="foot3"><span>Every note is on the Record, right or wrong.</span><a class="btn alt sm" href="/record">See all {c.notes} notes on the Record<Icon name="right" /></a></div>
        {/if}
      </section>

      <div class="doors">
        <a href="/wallet"><i><Icon name="wallet" /></i><span><b>Your wallet</b><span>See the coins in a wallet. Each one opens its coin page.</span></span><Icon name="right" /></a>
        <a href="/check"><i><Icon name="vault" /></i><span><b>Your team's Squads</b><span>A check-up of who must sign and what is in the treasury. Mandate only ever proposes; a person approves in Squads.</span></span><Icon name="right" /></a>
      </div>
      <p class="faint" style="font-size:13px;margin-top:var(--s5)">{FOOT}</p>
    </div>
  </Screen>
</PublicFrame>

<style>
  .home { max-width: 920px; }
  .below { margin-top: var(--s5); }
  .paste { background: var(--field); border-radius: var(--r-xl); box-shadow: var(--sh-card); padding: 20px 22px; display: grid; gap: 10px; }
  .paste label { font-weight: 600; font-size: 15px; }
  .paste .row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 10px; }
  .combo { position: relative; min-width: 0; }
  .combo .glyph { position: absolute; left: 18px; top: 50%; transform: translateY(-50%); color: var(--ink-faint); display: grid; pointer-events: none; }
  .combo .glyph :global(svg) { width: 18px; height: 18px; }
  .paste input { width: 100%; height: 60px; border-radius: 14px; border: 1px solid var(--edge); background: var(--field); color: var(--ink); padding: 0 16px 0 48px; font-family: var(--f-form); font-size: 17px; min-width: 0; }
  .paste input::placeholder { color: var(--ink-faint); }
  .paste input:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  .paste input[aria-invalid='true'] { border-color: var(--stamp); box-shadow: 0 0 0 1px var(--stamp); }
  .paste :global(.btn.lg) { height: 60px; padding: 0 24px; font-size: 16px; }
  .paste .row .btn { grid-column: 2; grid-row: 1; }
  .paste .row .err { grid-column: 1; grid-row: 2; }
  .paste .hint { font-size: 14px; color: var(--ink-soft); margin: 0; }
  .paste .hint.off { color: var(--ink); font-weight: 600; }
  .paste .or { margin: 0; font-size: 14px; color: var(--ink-soft); display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
  .paste .or a { display: inline-flex; align-items: center; height: 30px; padding: 0 12px; border-radius: 999px; background: var(--stock); color: var(--ink); font-weight: 600; text-decoration: none; font-size: 13px; }
  .paste .or a:hover { background: var(--stock-deep); }
  .paste .also { margin: 0; font-size: 13px; color: var(--ink-faint); }
  .paste .err { color: var(--stamp); font-size: 14px; display: flex; gap: 6px; align-items: flex-start; margin: 0; }
  .paste .err :global(svg) { width: 15px; height: 15px; flex: none; margin-top: 3px; }
  .list { position: absolute; top: 64px; left: 0; right: 0; z-index: 20; margin: 0; padding: 4px; background: var(--field); border-radius: 12px; box-shadow: var(--sh-float); }
  .list a { display: grid; grid-template-columns: 64px minmax(0, 1fr) auto; gap: 10px; align-items: baseline; padding: 10px 12px; border-radius: 8px; text-decoration: none; color: var(--ink); }
  .list a[aria-selected='true'], .list a:hover { background: var(--stock); }
  .list b { font-weight: 650; }
  .list .nm { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .list .addr { font-family: var(--f-machine); font-size: 12px; color: var(--ink-faint); margin-left: 8px; }
  .list small { font-size: 13px; color: var(--ink-faint); white-space: nowrap; }
  .list small.has { color: var(--accent-ink); font-weight: 600; }
  .list p { margin: 0; padding: 12px; font-size: 14px; color: var(--ink-soft); }
  .chg { list-style: none; margin: 0; padding: 4px 0; }
  .chg li + li { border-top: 1px solid var(--rule); }
  .chg a { display: grid; grid-template-columns: 22px 56px minmax(0, 1fr) auto; gap: 10px; padding: 11px 18px; align-items: start; text-decoration: none; color: var(--ink); line-height: 1.5; }
  .chg a:hover { background: var(--stock); }
  .chg .sym { font-weight: 650; }
  .chg .tx b { font-weight: 600; }
  .chg .when { color: var(--accent-ink); font-size: 13px; white-space: nowrap; }
  .chg .dotm { color: var(--ink-faint); }
  .chg :global(svg) { width: 15px; height: 15px; margin-top: 3px; }
  .stw.holds { color: var(--accent-ink); } .stw.out, .stw.unknown { color: var(--warn); } .stw.broken { color: var(--stamp); }
  .grades { margin: 0; padding: 12px 18px; font-size: 14px; color: var(--ink-soft); border-top: 1px solid var(--rule); }
  .grades b { color: var(--ink); }
  .sk { display: grid; gap: 10px; padding: 16px 18px; }
  .lline { margin: 0; padding: 14px 18px 12px; font-size: 17px; line-height: 1.4; border-bottom: 1px solid var(--rule); }
  .lline b { font-weight: 650; }
  .lline small { display: block; font-size: 13px; color: var(--ink-faint); margin-top: 4px; }
  .dates { list-style: none; margin: 0; padding: 4px 18px 14px; }
  .dates li { display: grid; grid-template-columns: 180px minmax(0, 1fr); gap: 12px; padding: 10px 0; border-top: 1px solid var(--rule); font-size: 14px; }
  .dates span { color: var(--ink-soft); }
  .ledger .foot3 { display: flex; justify-content: space-between; gap: 12px; align-items: center; padding: 12px 18px; border-top: 1px solid var(--rule); font-size: 14px; color: var(--ink-soft); }
  .doors { display: grid; grid-template-columns: 1fr 1fr; gap: var(--s4); margin-top: var(--s5); }
  .doors a { display: grid; grid-template-columns: 40px minmax(0, 1fr) 16px; gap: 14px; align-items: center; padding: 16px 18px; background: var(--field); border-radius: var(--r-xl); box-shadow: var(--sh-card); text-decoration: none; color: var(--ink); }
  .doors a:hover { background: var(--stock); }
  .doors i { width: 40px; height: 40px; border-radius: 10px; background: var(--stock-deep); color: var(--ink-soft); display: grid; place-items: center; }
  .doors i :global(svg) { width: 18px; height: 18px; }
  .doors b { display: block; font-weight: 600; }
  .doors span span { display: block; font-size: 13px; color: var(--ink-soft); margin-top: 2px; line-height: 1.4; }
  .doors > a > :global(svg) { color: var(--ink-faint); width: 16px; height: 16px; }
  @media (pointer: coarse) { .list a { min-height: 44px; } }
  @media (max-width: 1023px) {
    .paste { padding: 16px; }
    .paste .row { grid-template-columns: minmax(0, 1fr); }
    .paste .row .btn, .paste .row .err { grid-column: 1; grid-row: auto; }
    .paste input { font-size: 16px; height: 56px; }
    .list { top: 60px; }
    .list a { grid-template-columns: 56px minmax(0, 1fr); }
    .list .addr { display: none; }
    .list small { grid-column: 2; }
    .chg a { grid-template-columns: 22px minmax(0, 1fr); padding: 10px 14px; }
    .chg .sym { grid-column: 2; }
    .chg .tx, .chg .when { grid-column: 2; }
    .lline { padding: 12px 14px; font-size: 16px; }
    .dates { padding: 4px 14px 12px; }
    .dates li { grid-template-columns: 1fr; gap: 2px; }
    .ledger .foot3 { flex-direction: column; align-items: flex-start; padding: 12px 14px; }
    .doors { grid-template-columns: minmax(0, 1fr); }
  }
</style>
