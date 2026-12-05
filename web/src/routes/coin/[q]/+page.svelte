<!-- S18 Coin (PLAN-v3 M4, HANDOFF 5 Dec): type a coin name or paste its address on the front door. Mandate's latest note on
     one coin: the call for 7 days against SOL, the case and the case against, "What would prove it wrong" (3 to 5
     conditions, each with the number at its last check, its state and when it last changed), and Mandate's notes on this
     coin. No wallet needed. States: note, measures (Mandate has written no note on the coin yet: its numbers now),
     writing (a note is being written), not_found (wording row 7), not_solana. Every number opens where it came from, in
     the coin's own scope (facts_base). The sentences at the top are the core's. -->
<script lang="ts">
  import { page } from '$app/state';
  import { Evidence, setEvidence } from '$lib/state/evidence.svelte';
  import type { FactFull } from '$lib/types';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Fig from '$lib/ui/Fig.svelte';
  import Help from '$lib/ui/Help.svelte';
  import SnapshotLine from '$lib/ui/SnapshotLine.svelte';
  import { short, day, hhmm } from '$lib/format';
  import { keep } from '$lib/checkup';
  import { ApiError } from '$lib/api';
  import { getCoin, STATE, explorerTx, conditionHref, type CoinPage, type CoinMeasure, type CoinPast } from '$lib/coin';

  const q = $derived((page.params.q ?? '').trim());
  // svelte-ignore state_referenced_locally
  const ev = new Evidence('/api/coins/none/');
  setEvidence(ev);

  let p = $state<CoinPage | null>(null);
  let err = $state<{ line: string; sub: string } | null>(null);
  let loading = $state(true);

  $effect(() => {
    const want = q;
    loading = true;
    p = null;
    err = null;
    getCoin(want).then(
      (r) => {
        if (want !== q) return;
        p = r;
        if (r.facts_base) ev.team = r.facts_base;
        registerMeasures(r);
        loading = false;
      },
      (e) => {
        if (want !== q) return;
        err = { line: 'Mandate could not open this coin just now.', sub: e instanceof ApiError && e.sentence ? e.sentence : 'Nothing was counted. Try again in a minute.' };
        loading = false;
      }
    );
  });

  // A number the daily collection or this page took from CoinGecko has no stored fact: it is registered here with a
  // negative id, so it opens the same way, with its CoinGecko answer.
  const mid = (i: number) => -1000 - i;
  function registerMeasures(r: CoinPage) {
    r.measures.forEach((m, i) => {
      if (m.why || !m.response_hash) return;
      ev.register({ id: mid(i), name: m.id, label: m.label, subject_label: r.symbol || short(r.mint), value: m.value, text_value: m.text ?? null, unit: m.unit, display: m.display,
        as_of: m.as_of ?? '', source: 'coingecko', endpoint: m.endpoint ?? null, fetched_at: m.as_of, response_hash: m.response_hash, json_path: m.json_path ?? null,
        formula: m.how ?? null, worked: null, parents: [], recorded: false, slot: null } as FactFull);
    });
  }

  const sym = $derived(p?.symbol || (p?.mint ? short(p.mint) : q.toUpperCase()));
  const note = $derived(p?.note ?? null);
  const call = $derived(note?.call ?? null);
  const bench = $derived(call?.benchmark === 'BTC' ? 'Bitcoin' : (call?.benchmark ?? 'SOL'));
  const checkDay = $derived(call?.graded_on ? day(call.graded_on + 'T00:00:00Z').replace(/ \d{4}$/, '') : '');
  const rightIf = $derived.by(() => {
    if (!call) return '';
    if (call.said === 'within') return `Right if the two end the week within ${call.band_points || 5} points of each other.`;
    return `Right if it ends the week more than ${call.band_points || 5} points ${call.said === 'ahead' ? 'ahead of' : 'behind'} ${bench}.`;
  });
  const title = $derived(p && p.state !== 'not_found' && p.state !== 'not_solana' ? `${sym}${p.name ? ' · ' + p.name : ''}` : sym);
  const conds = $derived(note?.conditions ?? []);
  // A broken condition takes the top action (prototype coin.js): See what changed.
  const brokenId = $derived.by(() => { const b = conds.find((c) => c.state === 'broken'); return b ? p?.condition_ids?.[b.n] : undefined; });
  const written = (iso: string | null) => (iso ? `${day(iso)}, ${hhmm(iso)} UTC` : '');
  const changed = (iso: string | null) => (iso ? day(iso).replace(/ \d{4}$/, '') : '');
  type Row = { id: number; written_at: string | null; said: string; sha: string; sig: string; mine: boolean };
  const notesRows = $derived.by((): Row[] => {
    if (!p || !note) return [];
    const self: Row = { id: note.id, written_at: note.written_at, said: call?.said_words ?? '', sha: note.sha256, sig: p.fingerprint_signature ?? '', mine: true };
    return [self, ...p.past.map((x: CoinPast) => ({ id: x.id, written_at: x.written_at, said: x.said_words, sha: x.sha256, sig: x.fingerprint_signature ?? '', mine: false }))];
  });
  const measureFig = (m: CoinMeasure, i: number) => (m.why || !m.response_hash ? null : mid(i));
</script>

<svelte:head><meta name="robots" content="noindex" /></svelte:head>

{#snippet actions()}
  {#if brokenId}
    <a class="btn lg" href={keep(conditionHref(q, brokenId))}><Icon name="look" />See what changed</a>
  {:else if p?.state === 'note' || p?.state === 'measures'}
    <a class="btn lg alt" href={keep('/')}><Icon name="wallet" />Check a wallet that holds {sym}</a>
  {:else if p || err}
    <a class="btn lg alt" href={keep('/')}><Icon name="look" />Check something else</a>
  {/if}
{/snippet}

{#snippet snapline()}<SnapshotLine as="banner" />{/snippet}

<PublicFrame title="{title} · Mandate">
  <Screen title={title} sample={false} pin={!!p}
    verdict={err ? err.line : p ? p.sentence : `Opening ${q.toUpperCase()}.`}
    sub={err ? err.sub : p ? p.sub : ''}
    acts={p || err ? actions : undefined}
    notices={note ? snapline : undefined}>
    {#if loading}
      <section class="sheet" aria-busy="true"><div class="sk"><span class="skel" style="width:40%;height:20px"></span><span class="skel" style="width:70%;height:14px"></span><span class="skel" style="height:40px"></span></div></section>
    {:else if p && (p.state === 'not_found' || p.state === 'not_solana')}
      <p class="muted" style="max-width:62ch">Mandate only writes about coins on Solana it can check on CoinGecko. It looks at holders, the share of the 10 largest wallets, money in pools, trading and price. Nothing was counted against your check-ups for today.</p>
    {:else if p}
      <div class="meta">
        <span>Address <span class="addr">{short(p.mint)}</span></span>
        {#if note?.written_at}<span>Written {written(note.written_at)}</span>{:else if p.measures_at}<span>Checked {written(p.measures_at)}</span>{/if}
        <span>Data by CoinGecko API</span>
      </div>

      {#if note}
        <!-- the call -->
        <section class="sheet call" aria-label="The call">
          <div>
            <span class="lab">The call <Help label="The call" /></span>
            {#if call}<p class="said">{call.said_words} over {call.horizon_days || 7} days</p>
              <p class="by">{rightIf} Mandate checks on {checkDay}.</p>{/if}
            {#if p.since}<p class="by">Since it was written: <b>{p.since.words}</b>, from CoinGecko prices.</p>{/if}
            <p class="by">{note.written_words || `Written by Mandate on ${written(note.written_at)}`}.</p>
            {#if p.fingerprint_state === 'on_solana' && p.fingerprint_signature}
              <p class="by">{p.fingerprint_words} <a href={explorerTx(p.fingerprint_signature)} target="_blank" rel="noopener noreferrer">{short(p.fingerprint_signature)}</a></p>
            {:else if p.fingerprint_state === 'waiting'}
              <p class="by"><Icon name="clock" /> Fingerprint: {p.fingerprint_words}</p>
            {/if}
            {#if p.fingerprint_state !== 'none'}<p class="by faint">A fingerprint is a short code made from the note. Once it is on Solana, nobody can change the note without it showing.</p>{/if}
          </div>
          {#if call}<div class="sure"><span class="big">{call.confidence} of 100</span><small>How sure it is <Help label="How sure it is" /></small></div>{/if}
        </section>

        <div class="below"><div class="two4">
          <section class="sheet" aria-label="The case"><div class="bar"><span>The case <Help label="The case" /></span></div><div class="pad">{note.case}</div></section>
          <section class="sheet" aria-label="The case against"><div class="bar"><span>The case against <Help label="The case against" /></span></div><div class="pad">{note.case_against}<p class="faint" style="font-size:13px;margin-top:8px">Argued by the doubter, the part of Mandate that argues for the other side.</p></div></section>
        </div></div>

        <!-- what would prove it wrong -->
        <div class="below"><section class="sheet" aria-label="What would prove it wrong">
          <div class="bar"><span>What would prove it wrong <Help label="What would prove it wrong" /></span><span class="faint" style="font-weight:500">{conds.length} {conds.length === 1 ? 'condition' : 'conditions'}, checked once a day</span></div>
          <table class="tbl cond"><thead><tr><th>Condition</th><th>Limit</th><th>Last check <Help label="Last check" /></th><th>State <Help label="State" /></th><th>Last changed</th></tr></thead><tbody>
            {#each conds as c (c.n)}
              {@const w = STATE[c.state] ?? STATE.unknown}
              <tr class={c.state}>
                <td class="tx">{c.sentence}</td>
                <td class="lim">{c.limit.display}</td>
                <td class="rd">{#if c.last_read.fact_id}<Fig id={c.last_read.fact_id} text={c.last_read.display} />{:else}{c.last_read.display === 'not known' ? 'Not known' : c.last_read.display}{/if}{#if c.last_read.at}<small>{written(c.last_read.at)}</small>{/if}</td>
                <td class="st"><span class="stw {c.state}"><Icon name={w[1]} />{w[0]}</span>{#if c.state_why}<small>{c.state_why}</small>{/if}{#if c.state === 'broken' && p.condition_ids?.[c.n]}<a class="link brk" href={keep(conditionHref(q, p.condition_ids[c.n]))}>See what changed</a>{/if}</td>
                <td class="ch">{changed(c.changed_at)}</td>
              </tr>
            {/each}
          </tbody></table>
          <p class="foot">Close means within a tenth of its limit. If a condition breaks, Mandate looks into what changed and writes it down. Mandate only ever prepares; you sign in your own wallet.</p>
        </section></div>

        <!-- Mandate's notes on this coin -->
        <div class="below"><section class="sheet" aria-label="Mandate's notes on {sym}">
          <div class="bar"><span>Mandate's notes on {sym} <Help label="Mandate's notes on {sym}" /></span></div>
          <table class="tbl past"><thead><tr><th>Written</th><th>Call</th><th>Right after 7 days? <Help label="Right after 7 days?" /></th><th>Fingerprint <Help label="Fingerprint" /></th></tr></thead><tbody>
            {#each notesRows as r (r.id)}
              <tr>
                <td>{written(r.written_at)}{#if r.mine && notesRows.length > 1}<small class="faint" style="display:block">This note</small>{/if}</td>
                <td>{r.said}</td>
                <td class="r7">{#if r.mine && checkDay}Checked on {checkDay}{:else}Checked 7 days after it was written{/if}</td>
                <td class="fp">{#if r.sig}<a class="mono" href={explorerTx(r.sig)} target="_blank" rel="noopener noreferrer">{short(r.sig)}</a>{:else if r.sha}Waiting to be put on Solana{:else}None{/if}</td>
              </tr>
            {/each}
          </tbody></table>
          {#if notesRows.length === 1}<p class="foot">This is Mandate's first note on {sym}. Mandate started writing notes on 5 December 2026.</p>{/if}
        </section></div>
      {:else}
        <!-- no note yet: the coin's numbers now -->
        {#if p.writing}
          <section class="sheet" aria-label="Where the note is up to"><div class="bar"><span>Where the note is up to <Help label="Where the note is up to" /></span></div>
            <div class="pad"><p class="say">Mandate started writing a note on {sym} at {hhmm(p.writing_since)} UTC. It gets the numbers from CoinGecko and writes the case and the case against. The doubter argues the other side, and Mandate checks every number against CoinGecko.</p></div></section>
        {/if}
        <div class="below"><section class="sheet" aria-label="{sym}'s numbers now">
          <div class="bar"><span>{sym}'s numbers now</span>{#if p.measures_at}<span class="faint" style="font-weight:500">Checked {written(p.measures_at)}</span>{/if}</div>
          {#if p.measures.length}
            <table class="tbl cond"><thead><tr><th>What Mandate looked at</th><th>Number</th></tr></thead><tbody>
              {#each p.measures as m, i (m.id)}
                <tr><td class="tx">{m.label}</td><td class="rd">{#if measureFig(m, i) != null}<Fig id={measureFig(m, i)} text={m.display} />{:else}{m.display}{/if}{#if m.why}<small>{m.why}</small>{/if}</td></tr>
              {/each}
            </tbody></table>
            <p class="foot">These are the only numbers a condition in a note may use. {p.measures_from === 'collected' ? "They are from Mandate's daily check of the coin." : 'Mandate took them from CoinGecko for this page and keeps them for 6 hours.'}</p>
          {:else}
            <div class="pad"><p class="say">Mandate could not get {sym}'s numbers from CoinGecko just now. Try again later.</p></div>
          {/if}
        </section></div>
      {/if}
      <p class="faint" style="font-size:13px;margin-top:var(--s4)">Times are UTC · Data by CoinGecko API{#if note} · Mandate writes its notes with Gemini, and code checks every number in them against CoinGecko{/if}</p>
    {/if}
  </Screen>
</PublicFrame>

<style>
  /* S18, from the prototype's coin.html */
  .meta { display: flex; flex-wrap: wrap; gap: 6px 16px; align-items: center; font-size: 13px; color: var(--ink-soft); margin: -8px 0 var(--s4); }
  .meta .addr { font-size: 12px; }
  .sk { display: grid; gap: 10px; padding: 18px; }
  .call { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 8px 24px; padding: 16px 20px; align-items: center; }
  .call .lab { display: inline-flex; align-items: center; gap: 6px; font-size: 13px; color: var(--ink-faint); }
  .call .said { font: 600 22px/1.25 var(--f-form); letter-spacing: -0.01em; margin: 2px 0 4px; }
  .call .by { font-size: 13px; color: var(--ink-faint); line-height: 1.5; margin: 2px 0; }
  .call .by a { font-family: var(--f-machine); color: var(--accent-ink); }
  .call .by :global(svg) { width: 13px; height: 13px; vertical-align: -2px; }
  .call .sure { text-align: right; }
  .call .sure .big { font: 600 26px/1 var(--f-form); }
  .call .sure small { display: block; font-size: 13px; color: var(--ink-faint); margin-top: 4px; }
  .two4 { display: grid; grid-template-columns: 1fr 1fr; gap: var(--s4); }
  .two4 .pad { padding: 14px 18px 18px; line-height: 1.55; }
  .cond td, .cond th { vertical-align: top; padding: 12px 10px; }
  .cond td:first-child, .cond th:first-child { padding-left: 18px; }
  .cond td.tx { font-weight: 600; max-width: 380px; }
  .cond tr.broken td { background: var(--stamp-tint); }
  .cond .rd { font-weight: 600; }
  .cond .rd small { display: block; font-weight: 400; font-size: 12px; color: var(--ink-faint); }
  .stw { display: inline-flex; gap: 6px; align-items: center; font-weight: 600; white-space: nowrap; }
  .stw :global(svg) { width: 15px; height: 15px; }
  .stw.holds { color: var(--accent-ink); }
  .stw.close, .stw.unknown { color: var(--warn); }
  .stw.broken { color: var(--stamp); }
  .stw + small { display: block; font-size: 12px; color: var(--ink-faint); margin-top: 2px; font-weight: 400; white-space: normal; }
  .cond .brk { display: block; font-size: 13px; margin-top: 4px; }
  .past td, .past th { padding: 10px; vertical-align: top; }
  .past td:first-child, .past th:first-child { padding-left: 18px; }
  .past a { color: var(--accent-ink); }
  .foot { font-size: 13px; color: var(--ink-faint); padding: 10px 18px 14px; border-top: 1px solid var(--rule); margin: 0; white-space: normal; text-align: left; }
  @media (max-width: 1023px) {
    .two4 { grid-template-columns: minmax(0, 1fr); }
    .call { grid-template-columns: minmax(0, 1fr); padding: 14px; }
    .call .sure { text-align: left; }
    .cond thead, .past thead { display: none; }
    .cond tr, .past tr { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 6px 12px; padding: 12px 14px; border-top: 1px solid var(--rule); }
    .cond tr.broken { background: var(--stamp-tint); }
    .cond tr.broken td { background: none; }
    .cond td, .past td { padding: 0 !important; border: 0 !important; display: block; min-width: 0; height: auto !important; background: none !important; }
    .cond td.tx { order: 1; grid-column: 1 / -1; }
    .cond td.st { order: 2; grid-column: 1 / -1; }
    .cond td.lim { order: 3; }
    .cond td.rd { order: 4; }
    .cond td.ch { order: 5; grid-column: 1 / -1; font-size: 12px; color: var(--ink-faint); }
    .cond td.lim::before, .cond td.rd::before { display: block; font-size: 12px; font-weight: 400; color: var(--ink-faint); }
    .cond td.lim::before { content: 'Limit'; }
    .cond td.rd::before { content: 'Last check'; }
    .cond td.ch::before { content: 'Last changed '; }
    .past td.r7::before { content: 'Right after 7 days? '; color: var(--ink-faint); }
    .past td.fp { grid-column: 1 / -1; }
  }
</style>
