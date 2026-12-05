<!-- S01 Home (PLAN-v3.1 1a and 1g item 1; HANDOFF S01 and 5 Dec "Home (item 1, PLAN-v3.1)"). In reading order: the
     promise, one paste box for a Squads, a wallet or a coin name (an address is resolved by GET /api/resolve first),
     three coins to look up (JUP, BONK, SOL); then Mandate's notes so far, from GET /api/record: the Recording since
     line, the ledger line (computed, never typed), the latest notes most recently changed first with Since then
     against SOL, and the results line in its three states (First results on <date>; First results with counts; Results
     so far with a rate from 30, through platform Rate). Before the first note it says when the first notes are written
     and lists the three dated steps (F92), never an empty table. Every date is computed from the batch time and the
     7-day horizon. Then what Mandate can and cannot do. When check-ups are not available it says so before anything
     is pasted. No sign-in needed anywhere on it. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { api } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import type { Kill } from '$lib/types';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import Help from '$lib/ui/Help.svelte';
  import Rate from '@platform/ui/components/Rate.svelte';
  import RecordingSince from '@platform/ui/components/RecordingSince.svelte';
  import { day, hhmm, longDay, short } from '$lib/format';
  import { NOT_READING, pastedHref, pastedKind, readsAddresses, ticker } from '$lib/checkup';
  import { getRecord, type RecordOut, type RecordRow } from '$lib/record';

  let kill = $state<Kill | null>(null);
  let addr = $state('');
  let bad = $state(false);
  let field: HTMLInputElement;
  let rec = $state<RecordOut | null>(null);
  let recErr = $state(false);
  let checkHour = $state<number | null>(null);

  onMount(() => {
    api<Kill>('/api/kill').then((k) => (kill = k)).catch(() => {});
    getRecord().then((x) => (rec = x), () => (recErr = true));
    api<{ daily_check_hour: number }>('/api/guide').then((g) => (checkHour = g.daily_check_hour)).catch(() => {});
    if (matchMedia('(min-width: 1024px)').matches) field?.focus({ preventScroll: true });
  });

  // ---- the paste box: one box, three kinds; the hint says which it looks like before anything is sent ----
  const kind = $derived(pastedKind(addr.trim()));
  const hint = $derived.by(() => {
    const v = addr.trim();
    if (kind === 'coin') return `A coin: ${ticker(v)}. You will see Mandate's view on it and the warning signs to watch.`;
    if (kind === 'address') return 'That looks like an address. Mandate works out whether it is a Squads, a wallet or a coin, then opens the right page.';
    if (kind === 'bad') return 'Keep going. A Solana address is 32 to 44 letters and numbers.';
    return "A Squads gets the full check-up. A wallet shows each token it holds and the warning signs to watch. A coin name shows Mandate's view on that coin.";
  });
  // a copy with no Solana connection says so before anything is pasted (product review 2, N1)
  const live = $derived(readsAddresses(app.mode));
  let going = $state(false);
  async function submit(e: SubmitEvent) {
    e.preventDefault();
    const v = addr.trim();
    if (kind !== 'coin' && kind !== 'address') {
      bad = true;
      field.focus();
      return;
    }
    bad = false;
    going = true;
    const to = await pastedHref(v);
    going = false;
    if (to) goto(to);
  }

  // ---- Mandate's notes so far: every number from GET /api/record ----
  const c = $derived(rec?.counts);
  const notes = $derived(rec?.notes ?? []);
  const short7 = (iso: string) => day(iso).replace(/ \d{4}$/, '');
  const changed = (x: RecordRow) => Math.max(Date.parse(x.written_at), x.conditions.last_broke_at ? Date.parse(x.conditions.last_broke_at) : 0);
  // most recently changed first, never best first: a wrong call is as easy to open as a right one
  const rows = $derived(notes.slice().sort((a, b) => changed(b) - changed(a)).slice(0, 8));
  const sinceDay = $derived(rec?.recording_since ? longDay(rec.recording_since).replace(/ \d{4}$/, '') : '');
  const everBroken = $derived(notes.reduce((n, x) => n + x.conditions.broken, 0));
  const onSolana = $derived(notes.filter((x) => x.fingerprint.state === 'on_solana').length);
  const brokeLine = $derived.by(() => {
    if (!c) return '';
    if (!everBroken) return 'None has broken yet.';
    const w = c.broken_this_week;
    return w ? `${w} ${w === 1 ? 'condition' : 'conditions'} broke this week.` : `None broke this week; ${everBroken} ${everBroken === 1 ? 'has' : 'have'} broken since ${sinceDay}.`;
  });
  // before the first note: when the first notes are written (today, or the day named)
  const firstAt = $derived(rec?.first_notes_at ?? null);
  const firstAhead = $derived(!!firstAt && Date.parse(firstAt) > Date.now());
  const firstDay = $derived(firstAt ? (day(firstAt) === day(new Date()) ? `today, ${day(firstAt)}` : `on ${day(firstAt)}`) : '');
  // the first 7-day results: the core's next check day, else a week after the first notes
  const resultsDue = $derived(rec?.next_check_on ? short7(rec.next_check_on + (rec.next_check_on.length === 10 ? 'T00:00:00Z' : '')) : firstAt ? short7(new Date(Date.parse(firstAt) + 7 * 864e5).toISOString()) : '');
  // F92: the three dated steps before the first note, from the first batch's time and the daily check's hour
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
  const brokeWords = (x: RecordRow) => {
    const s = x.conditions;
    return `${s.broken} broken${s.last_broke_at ? (s.broken > 1 ? ', last on ' : ' on ') + short7(s.last_broke_at) : ''}`;
  };

  // what Mandate can and cannot do (the deck's words)
  const NEVER: [string, boolean, string][] = [
    ['Write a note and check it daily', true, 'Each note says what would prove it wrong. Its fingerprint goes to Solana before anyone knows the outcome.'],
    ['Prepare a sale, or propose a fix in Squads', true, "Mandate works out the size in code from the pool. For a team, the agent's key can propose and nothing else."],
    ['Sign or carry out a sale or a fix', false, 'Only your wallet can sign a sale. Only your signers can approve a fix.'],
    ['Hold a key that moves your money', false, 'Your keys stay in your wallets.']
  ];
</script>

<PublicFrame title="Mandate: an analyst that writes down what would prove it wrong">
  <Screen title="Mandate, for your wallet or your team's Squads" verdict="An analyst that writes down what would prove it wrong, then keeps checking." {kill}>
    <form class="paste" novalidate aria-label="Check a Squads, a wallet or a coin" onsubmit={submit}>
      <label for="addr">Squads address, wallet address or coin name <Help label="Squads address, wallet address or coin name" /></label>
      <div class="row">
        <input id="addr" name="a" bind:this={field} bind:value={addr} autocomplete="off" spellcheck="false" placeholder="Paste an address, or type a coin name like JUP" aria-invalid={bad ? 'true' : undefined} aria-describedby={bad ? 'addr-hint addr-err' : 'addr-hint'} oninput={() => bad && (kind === 'coin' || kind === 'address') && (bad = false)} />
        {#if bad}<p class="err" id="addr-err" role="alert"><Icon name="alert" />Mandate cannot find that. A Solana address is 32 to 44 letters and numbers. A coin name is short, like JUP. Check it was copied whole.</p>{/if}
        <button class="btn lg" type="submit" disabled={going}><Icon name="look" />Check this address</button>
      </div>
      <!-- the error above says it once; with no Solana connection the field says so first -->
      <p class="hint" class:off={!live} id="addr-hint" aria-live="polite">{!live ? NOT_READING.field : bad ? '' : hint}</p>
      <p class="or">Or look up a coin: {#each ['JUP', 'BONK', 'SOL'] as t, i (t)}{#if i}<span class="faint" aria-hidden="true"> · </span>{/if}<a href={`/coin/${t}`}>{t}</a>{/each}</p>
      <p class="safe"><Icon name="shield" />Mandate only looks at what is public on Solana and CoinGecko. You do not sign in, and it never asks for a key.</p>
    </form>

    <section class="sheet ledger" aria-label="Mandate's notes so far" aria-busy={!rec && !recErr}>
      <div class="bar"><span>Mandate's notes so far <Help label="Mandate's notes so far" /></span>{#if rec?.recording_since}<RecordingSince since={rec.recording_since} />{/if}</div>
      {#if !rec && !recErr}
        <div class="sk"><span class="skel" style="width:60%;height:20px"></span><span class="skel" style="width:40%;height:14px"></span></div>
      {:else if !rec}
        <p class="lline"><b>Mandate could not open its notes just now.</b><small>Nothing is lost. Try again in a minute, or open the Record.</small></p>
      {:else if c && !c.notes}
        <p class="lline"><b>{#if firstAhead && firstDay.startsWith('today')}Mandate writes its first 20 notes today at {hhmm(firstAt)} UTC.{:else}No notes yet.{/if}</b><small>{#if firstAhead && !firstDay.startsWith('today')}Mandate writes its first notes at {hhmm(firstAt)} UTC {firstDay}.{:else if firstAhead}{:else if rec?.first_failed && !rec?.first_writing && rec?.first_line}{rec.first_line}{:else}The first notes appear here as each one is finished.{/if} Each note says how a coin should do against SOL over the next 7 days, and what would prove it wrong. Its fingerprint goes to Solana when it is written.</small></p>
      {:else if c}
        <p class="lline"><b>Written down since {sinceDay}: {c.notes} {c.notes === 1 ? 'note' : 'notes'}, {c.conditions} {c.conditions === 1 ? 'condition' : 'conditions'} under daily check. {brokeLine}</b><small>Each note's fingerprint goes to Solana when it is written, so nobody can change it later. {onSolana} of {c.notes} are on Solana now · Data by CoinGecko API</small></p>
        <table class="tbl notes"><thead><tr><th>Coin</th><th>Written</th><th>Since then, against SOL <Help label="Since then, against SOL" /></th><th>Conditions <Help label="Conditions" /></th><th><span class="vh">Open</span></th></tr></thead><tbody>
          {#each rows as x (x.id)}
            {@const sym = x.coin.symbol || short(x.coin.mint)}
            <tr class:broken={x.conditions.broken > 0}>
              <td class="cn"><b>{sym}</b><span>{x.call?.said_words ?? 'No call'}</span></td>
              <td class="wr">{short7(x.written_at)}</td>
              <td class="ss">{x.since?.words ?? 'Not known yet'}</td>
              <td class="co">{condWords(x)}{#if x.conditions.broken}, <span class="bk"><Icon name="cross" />{brokeWords(x)}</span>{/if}</td>
              <td class="go"><a class="link" href={x.coin_path}>See {sym}</a></td>
            </tr>
          {/each}
        </tbody></table>
      {/if}
      {#if rec && c}
        {#if !c.notes && firstAhead && firstSteps.length}<ol class="steps">{#each firstSteps as [w, what] (w)}<li><b>{w}</b><span>{what}</span></li>{/each}</ol>{/if}
        {#if rec.rate_state === 'rate'}<p class="grades"><b>Results so far:</b> <Help label="Results so far:" /> <Rate share={rec.rate} inline noun="calls" one="call" what="right after 7 days" />. 7 days only.</p>
        {:else if c.graded}<p class="grades"><b>First results:</b> <Help label="First results:" /> {c.graded} {c.graded === 1 ? 'call is' : 'calls are'} a week old, and {c.right} {c.right === 1 ? 'was' : 'were'} right. A rate appears at {rec.rate.min ?? 30} calls.</p>
        {:else if resultsDue && !(firstAhead && firstSteps.length)}<p class="grades"><b>First results on {resultsDue}.</b> <Help label="First results:" /> That is when the first calls are a week old.</p>{/if}
      {/if}
      <div class="foot3"><span>{#if notes.length}Most recently changed first. Every note is on the Record, right or wrong.{:else}Every note will be on the Record, right or wrong.{/if}</span><a class="btn alt sm" href={'/record'}>{notes.length ? `See all ${notes.length} notes on the Record` : 'Open the Record'}<Icon name="right" /></a></div>
    </section>

    <div class="below">
      <section class="sheet never2" aria-label="What Mandate can and cannot do">
        <div class="bar"><span>What Mandate can and cannot do <Help label="What Mandate can and cannot do" /></span></div>
        <table class="tbl never"><tbody>
          {#each NEVER as [a, on, how] (a)}
            <tr><td>{#if on}<span class="tick" role="img" aria-label="Yes"><Icon name="check" /></span>{:else}<span class="tick no" role="img" aria-label="No"></span>{/if}{a}</td><td>{#if on}<StatusPill text="Can" kind="ok" />{:else}<StatusPill text="Never" kind="ink" />{/if}</td><td class="muted">{how}</td></tr>
          {/each}
        </tbody></table>
      </section>
      <p class="faint" style="font-size:13px;margin-top:var(--s4)">Times are UTC · Data by CoinGecko API · Mandate writes its notes with AI, and code checks every number in them</p>
    </div>
  </Screen>
</PublicFrame>

<style>
  /* S01, from the prototype's index.html */
  .paste { background: var(--field); border-radius: var(--r-xl); box-shadow: var(--sh-card); padding: 20px 22px; display: grid; gap: 10px; max-width: 880px; }
  .paste label { font-weight: 600; font-size: 14px; display: inline-flex; align-items: center; gap: 6px; }
  .paste .row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 10px; }
  .paste input { height: 52px; border-radius: 12px; border: 1px solid var(--edge); background: var(--field); color: var(--ink); padding: 0 16px; font-family: var(--f-machine); font-size: 15px; min-width: 0; }
  .paste input::placeholder { font-family: var(--f-form); color: var(--ink-faint); }
  .paste input:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  .paste input[aria-invalid='true'] { border-color: var(--stamp); box-shadow: 0 0 0 1px var(--stamp); }
  .paste :global(.btn.lg) { height: 52px; padding: 0 22px; font-size: 16px; }
  .paste .row .btn { grid-column: 2; grid-row: 1; }
  .paste .row .err { grid-column: 1; grid-row: 2; }
  .paste .hint { font-size: 13px; color: var(--ink-soft); margin: 0; }
  .paste .hint:empty { display: none; }
  .paste .hint.off { color: var(--ink); font-weight: 600; }
  .paste .err { color: var(--stamp); font-size: 14px; display: flex; gap: 6px; align-items: flex-start; margin: 0; }
  .paste .err :global(svg) { width: 15px; height: 15px; flex: none; margin-top: 3px; }
  .paste .or { font-size: 14px; color: var(--ink-soft); display: flex; flex-wrap: wrap; gap: 4px 14px; margin: 0; }
  .paste .or a { color: var(--accent-ink); font-weight: 600; display: inline-flex; gap: 5px; align-items: center; }
  .paste .or a :global(svg) { width: 14px; height: 14px; }
  .paste .safe { font-size: 13px; color: var(--ink-faint); display: flex; gap: 6px; align-items: center; margin: 0; }
  .paste .safe :global(svg) { width: 14px; height: 14px; flex: none; }
  .ledger { margin-top: var(--s5); max-width: 880px; }
  .ledger .bar { display: flex; gap: 12px; align-items: center; }
  .ledger .bar > span:first-child { flex: 1; }
  .ledger .bar :global([data-component='RecordingSince']) { font: 400 13px var(--f-form); }
  .steps { list-style: none; margin: 0; padding: 4px 18px 14px; }
  .steps li { display: grid; grid-template-columns: 180px minmax(0, 1fr); gap: 12px; padding: 10px 0; border-top: 1px solid var(--rule); font-size: 14px; }
  .steps li:first-child { border-top: 0; }
  .steps span { color: var(--ink-soft); }
  @media (max-width: 1023px) { .steps { padding: 4px 14px 12px; } .steps li { grid-template-columns: 1fr; gap: 2px; } }
  .sk { display: grid; gap: 10px; padding: 16px 18px; }
  .lline { margin: 0; padding: 14px 18px 12px; font-size: 17px; line-height: 1.4; border-bottom: 1px solid var(--rule); }
  .lline b { font-weight: 650; }
  .lline small { display: block; font-size: 13px; color: var(--ink-faint); margin-top: 4px; }
  .notes td, .notes th { padding: 10px; vertical-align: top; font-size: 14px; }
  .notes td:first-child, .notes th:first-child { padding-left: 18px; }
  .notes .cn b { display: block; font-weight: 650; }
  .notes .cn span { font-size: 12px; color: var(--ink-faint); }
  .notes td.ss, .notes td.co, .notes td.wr { color: var(--ink-soft); font-size: 13px; }
  .notes tr.broken td { background: var(--stamp-tint); }
  .notes .go { text-align: right; white-space: nowrap; font-size: 13px; }
  .vh { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
  .bk { display: inline-flex; gap: 4px; align-items: center; color: var(--stamp); font-weight: 600; white-space: nowrap; }
  .bk :global(svg) { width: 13px; height: 13px; }
  .grades { margin: 0; padding: 12px 18px; border-top: 1px solid var(--rule); font-size: 14px; color: var(--ink-soft); }
  .grades b { color: var(--ink); }
  .lline + .grades { border-top: 0; }
  .ledger .foot3 { display: flex; justify-content: space-between; gap: 12px; align-items: center; padding: 12px 18px; border-top: 1px solid var(--rule); font-size: 13px; color: var(--ink-faint); }
  .never2 { max-width: 880px; }
  .never td:first-child { width: 40%; font-weight: 600; }
  .never td:first-child :global(.tick) { margin-right: 8px; }
  .never td:nth-child(2) { white-space: nowrap; width: 72px; }
  @media (pointer: coarse) { .paste .or a { min-height: 44px; } }
  @media (max-width: 1023px) {
    .paste { padding: 16px; }
    .paste .row { grid-template-columns: minmax(0, 1fr); }
    .paste .row .btn, .paste .row .err { grid-column: 1; grid-row: auto; }
    .paste input { font-size: 14px; }
    .ledger .bar { flex-wrap: wrap; }
    .lline { padding: 12px 14px; font-size: 16px; }
    .notes thead { display: none; }
    .notes tr { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 2px 12px; padding: 10px 14px; border-top: 1px solid var(--rule); }
    .notes tr.broken { background: var(--stamp-tint); }
    .notes td { padding: 0 !important; border: 0 !important; display: block; height: auto !important; background: none !important; min-width: 0; }
    .notes td.wr { grid-column: 2; grid-row: 1; text-align: right; }
    .notes td.ss, .notes td.co { grid-column: 1 / -1; }
    .notes td.go { grid-column: 1 / -1; text-align: left; }
    .grades { padding: 12px 14px; }
    .never tr { display: grid; grid-template-columns: minmax(0, 1fr) auto; padding: 4px 0; }
    .never td { border: 0; height: auto; line-height: 1.45; }
    .never td:first-child { width: auto; }
    .never td:nth-child(2) { width: auto; }
    .never td:nth-child(3) { grid-column: 1 / -1; padding-top: 0; }
      .ledger .foot3 { flex-direction: column; align-items: flex-start; }
  }
</style>
