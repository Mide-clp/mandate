<!-- S17 Record. Public. Every note
     Mandate itself has written since its first, and nothing else. Counts first, as one sentence in each of three states
     (none a week old; counts only; a rate with its likely range from 30), with the "Every note since" line under it. Then
     three boxes (Notes written, Right after 7 days, How a call is checked, which says once that there are no 30-day
     results), the tabs Notes and Squads fixes (the team's track record), the filters All, Right, Wrong and With a broken
     condition with their counts, and every note, newest first. Selecting a note opens it in the panel, with a link to
     its coin page. Then which coins get a note, with the frozen rule's steps word for word from GET /api/watchset in a
     closed disclosure (hidden before the first note). States in the
     address: f=all|right|wrong|broken, sel=<note id>. The sentences at the top are the core's. -->
<script lang="ts">
  import { page } from '$app/state';
  import { replaceState } from '$app/navigation';
  import { app } from '$lib/state/app.svelte';
  import { Evidence, setEvidence } from '$lib/state/evidence.svelte';
  import type { FactFull } from '$lib/types';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Fig from '$lib/ui/Fig.svelte';
  import Help from '$lib/ui/Help.svelte';
  import Rate from '@platform/ui/components/Rate.svelte';
  import RecordingSince from '@platform/ui/components/RecordingSince.svelte';
  import { short, day, hhmm, longDay } from '$lib/format';
  import { ApiError } from '$lib/api';
  import { explorerTx } from '$lib/coin';
  import { getRecord, getWatchset, FILTERS, matches, type RecordOut, type RecordRow, type RecordFilter, type Watchset } from '$lib/record';

  const ev = new Evidence('/api/record/');
  setEvidence(ev);

  let r = $state<RecordOut | null>(null);
  let ws = $state<Watchset | null>(null);
  let err = $state<{ line: string; sub: string } | null>(null);
  const q0 = page.url.searchParams;
  let f = $state<RecordFilter>((['all', 'right', 'wrong', 'broken'] as const).find((x) => x === q0.get('f')) ?? 'all');
  let sel = $state<number | null>(q0.get('sel') ? Number(q0.get('sel')) : null);
  let shown = $state(20);

  getRecord().then(
    (x) => {
      r = x;
      register(x);
    },
    (e) => (err = { line: 'Mandate could not open its Record just now.', sub: e instanceof ApiError && e.sentence ? e.sentence : 'Try again in a minute.' })
  );
  getWatchset().then(
    (x) => {
      ws = x;
    },
    () => (ws = null)
  );

  // the four prices behind each 7-day result (the token's and SOL's, at the writing and 7 days later, all from one
  // history) open their stored CoinGecko answers (ids below -1000, by note)
  const priceId = (id: number, which: 0 | 1, end: 0 | 1) => -1000 - id * 4 - which * 2 - end;
  function register(x: RecordOut) {
    for (const n of x.notes) {
      const g = n.after_7_days;
      if (!g) continue;
      const sym = n.coin.symbol || short(n.coin.mint);
      const bench = n.call?.benchmark || 'SOL';
      for (const [which, p, who] of [[0, g.token, sym], [1, g.benchmark, bench]] as const) {
        const ends: [0 | 1, number | null, string | null, string | null, string][] = [
          [0, p.then_usd, p.then_at, p.then_json_path, 'when the note was written'],
          [1, p.usd, p.at, p.json_path, '7 days later']
        ];
        for (const [end, v, at, path, words] of ends) {
          if (v == null || !at) continue;
          ev.register({ id: priceId(n.id, which, end), name: 'price_usd', label: `${who} price ${words}`, subject_label: who, value: v, text_value: null,
            unit: 'usd', display: usd(v), as_of: at, source: 'coingecko', endpoint: g.source === 'onchain_ohlcv' ? '/onchain/networks/solana/tokens/{token_address}/ohlcv/hour' : '/coins/{id}/market_chart/range',
            fetched_at: g.graded_at, response_hash: p.response_hash, json_path: path, formula: g.source_words || null, worked: null, parents: [], slot: null } as FactFull);
        }
      }
    }
  }

  const usd = (v: number) => '$' + (v >= 1000 ? v.toLocaleString('en-US', { maximumFractionDigits: 0 }) : v >= 1 ? v.toFixed(2) : v.toPrecision(3));
  const short7 = (iso: string) => day(iso + (iso.length === 10 ? 'T00:00:00Z' : '')).replace(/ \d{4}$/, '');
  const written = (iso: string) => `${short7(iso)}, ${hhmm(iso)}`;

  const notes = $derived(r?.notes ?? []);
  // each note's version on its coin, oldest first; shown beside the date once a coin has a second
  const versions = $derived.by(() => {
    const by = new Map<string, { id: number; at: number }[]>();
    for (const n of notes) {
      const k = n.coin.mint || n.coin.symbol;
      by.set(k, [...(by.get(k) ?? []), { id: n.id, at: Date.parse(n.written_at) }]);
    }
    const out = new Map<number, number>();
    for (const xs of by.values()) if (xs.length > 1) xs.sort((a, b) => a.at - b.at).forEach((x, i) => out.set(x.id, i + 1));
    return out;
  });
  const list = $derived(notes.filter((x) => matches(x, f)));
  const selected = $derived(sel == null ? null : (notes.find((x) => x.id === sel) ?? null));
  const c = $derived(r?.counts);
  const onSolana = $derived(notes.filter((x) => x.fingerprint.state === 'on_solana').length);
  const byDay = $derived((r?.written_by_day ?? []).map((d) => `${d.notes} on ${short7(d.day)}`).join(', '));
  const teamId = $derived(app.me?.team?.id);
  const fixesHref = $derived(teamId ? `/t/${teamId}/record` : '/?signin=1');
  // "20 a day on 5, 6 and 7 December", from the coins' batch days
  const perDay = $derived.by(() => {
    const m = new Map<string, number>();
    for (const x of ws?.coins ?? []) m.set(x.batch_date, (m.get(x.batch_date) ?? 0) + 1);
    const keys = [...m.keys()], n = [...m.values()];
    if (!keys.length || n.some((k) => k !== n[0])) return '';
    const days = keys.map((d) => d.split(' ')[0]);
    // the batches are in the month the list was frozen (5 to 7 December)
    const month = keys.every((k) => k.split(' ')[1] === keys[0].split(' ')[1]) ? (longDay(ws?.frozen_at).split(' ')[1] ?? '') : '';
    const list = days.length > 1 ? days.slice(0, -1).join(', ') + ' and ' + days[days.length - 1] : days[0];
    return `${n[0]} a day on ${list} ${month}`.trim();
  });

  function setUrl() {
    const u = new URL(page.url);
    if (f === 'all') u.searchParams.delete('f');
    else u.searchParams.set('f', f);
    if (sel == null) u.searchParams.delete('sel');
    else u.searchParams.set('sel', String(sel));
    replaceState(u, {});
  }
  function pick(id: number) {
    sel = id;
    ev.close();
    setUrl();
  }
  function choose(x: RecordFilter) {
    f = x;
    shown = 20;
    setUrl();
  }

  const condWords = (x: RecordRow) => {
    const s = x.conditions;
    if (!s.total) return 'None written';
    const out = [`${s.within} within limit`];
    if (s.close) out.push(`${s.close} outside its limit`);
    if (s.unknown) out.push(`${s.unknown} could not be checked`);
    return out.join(', ');
  };
  const brokeWords = (x: RecordRow) => {
    const s = x.conditions;
    return `${s.broken} broken${s.last_broke_at ? (s.broken > 1 ? ', last on ' : ' on ') + short7(s.last_broke_at) : ''}`;
  };
</script>

<svelte:head><meta name="robots" content="noindex" /></svelte:head>

{#snippet notePanel()}
  {#if selected}
    {@const x = selected}
    {@const sym = x.coin.symbol || short(x.coin.mint)}
    {@const g = x.after_7_days}
    <div class="pp">
      <p class="faint" style="font-size:13px">Written by Mandate on {day(x.written_at)}, {hhmm(x.written_at)} UTC.
        {#if x.fingerprint.state === 'on_solana' && x.fingerprint.signature}Its fingerprint went to Solana on {day(x.fingerprint.at)}, {hhmm(x.fingerprint.at)} UTC, so nobody can change the note without it showing: <a class="mono" href={explorerTx(x.fingerprint.signature)} target="_blank" rel="noopener noreferrer">{short(x.fingerprint.signature)}</a>.
        {:else if x.fingerprint.state === 'waiting'}Its fingerprint is waiting to be put on Solana.{/if}</p>
      {#if x.call}<div><span class="lab">The call</span><p class="said">{x.call.said_words} over 7 days</p><p class="muted" style="font-size:13px">How sure Mandate was: {x.call.confidence} of 100.</p></div>{/if}
      <div><span class="lab">Conditions</span><p class="say">{x.conditions.total} written with the note. {condWords(x)}{#if x.conditions.broken}, {brokeWords(x)}{/if}.</p></div>
      <div><span class="lab">After 7 days</span>
        {#if g}
          <p class="say"><b>{g.right ? 'Right' : 'Wrong'}.</b> On {short7(g.target_at)}, {sym} was {g.words} since the note was written.</p>
          <table class="px"><thead><tr><th></th><th>When written</th><th>7 days later</th></tr></thead><tbody>
            {#each [[0, sym, g.token], [1, x.call?.benchmark || 'SOL', g.benchmark]] as const as [w, who, p] (w)}
              <tr><td>{who}</td><td>{#if p.then_usd != null}<Fig id={priceId(x.id, w, 0)} text={usd(p.then_usd)} />{:else}Not kept{/if}</td><td><Fig id={priceId(x.id, w, 1)} text={usd(p.usd)} /></td></tr>
            {/each}
          </tbody></table>
          {#if g.source_words}<p class="faint" style="font-size:13px">{g.source_words}</p>{/if}
          {#if g.token.start_usd > 0}<p class="faint" style="font-size:13px">The note itself stated {sym} at {usd(g.token.start_usd)} when it was written.</p>{/if}
        {:else}
          <p class="say">Mandate checks this call on {short7(x.checked_on)}.{#if x.since} So far {sym} is {x.since.words}.{/if}</p>
          {#if x.waiting}<p class="faint" style="font-size:13px">{x.waiting}</p>{/if}
        {/if}
      </div>
      <a class="btn alt" href={x.coin_path}>Open {sym}'s coin page</a>
      <p class="faint" style="font-size:12px">Prices: Data by CoinGecko API · Times are UTC</p>
    </div>
  {/if}
{/snippet}

<PublicFrame title="Record · Mandate">
  <Screen title="Record"
    verdict={err ? err.line : r ? r.sentence : 'Opening the Record.'}
    sub={err ? err.sub : r ? r.sub : ''}
    panel={selected ? notePanel : undefined}
    panelTitle={selected ? `${selected.coin.symbol || short(selected.coin.mint)}, ${day(selected.written_at)}` : 'Detail'}
    panelKey={selected ? String(selected.id) : null}
    onclose={() => ((sel = null), setUrl())}>
    {#if !r && !err}
      <section class="sheet" aria-busy="true"><div class="sk"><span class="skel" style="width:40%;height:20px"></span><span class="skel" style="width:70%;height:14px"></span><span class="skel" style="height:40px"></span></div></section>
    {:else if r && c}
      {#if c.notes}      <div class="since"><RecordingSince verb="Every note" since={r.recording_since} after={c.notes ? `${c.notes} ${c.notes === 1 ? 'note' : 'notes'}, ${c.graded} a week old` : undefined} notYet="No notes yet." /> <Help label="Every note since {r.recording_since ? day(r.recording_since) : ''}" /></div>{/if}

      {#if !c.notes}
        <section class="sheet" aria-label="How a call is checked"><div class="howone">
          <span class="lab">How a call is checked <Help label="How a call is checked" /></span>
          <p class="how">Each note says where a coin will end the next 7 days against SOL. It is one of three: more than 5 points ahead, more than 5 points behind, or within 5 points. A gap of exactly 5 points counts as within. Seven days later Mandate compares the two prices on CoinGecko. SOL's own call is against Bitcoin.</p>
        </div></section>
      {:else}
      <section class="sheet" aria-label="The record in numbers"><div class="rates">
        <div>
          <span class="lab">Notes written <Help label="Notes written" /></span>
          <span class="big">{c.notes}<small>{c.notes === 1 ? 'note' : 'notes'}</small></span>
          {#if c.notes}
            <span class="note2">{byDay}. {c.conditions} conditions under daily check; {c.broken_this_week === 0 ? 'none has broken this week' : `${c.broken_this_week} broke this week`}.</span>
            <span class="note2">{onSolana} of {c.notes} fingerprints are on Solana.</span>
          {:else}<span class="note2">None yet.</span>{/if}
        </div>
        <div>
          <span class="lab">Right after 7 days <Help label="Right after 7 days" /></span>
          {#if c.graded}<span class="big">{c.right} of {c.graded}<small>calls</small></span>{/if}
          <Rate share={r.rate} noun="calls" one="call" what="right" none={r.next_check_on ? `From ${short7(r.next_check_on)}. No call is a week old yet.` : 'No call is a week old yet.'} />
        </div>
        <div>
          <span class="lab">How a call is checked <Help label="How a call is checked" /></span>
          <p class="how">Each note says where a coin will end the next 7 days against SOL. It is one of three: more than 5 points ahead, more than 5 points behind, or within 5 points. A gap of exactly 5 points counts as within. Seven days later Mandate compares the two prices on CoinGecko. SOL's own call is against Bitcoin.</p>
          <p class="how"><b>{r.thirty_days.split('. ')[0]}.</b> {r.thirty_days.split('. ').slice(1).join('. ')}</p>
        </div>
      </div></section>
      {/if}

      <div class="tabs" role="tablist" aria-label="Record" style="margin-top:var(--s5)">
        <a class="tab" role="tab" aria-selected="true" href="/record">Notes</a>
        <a class="tab" role="tab" aria-selected="false" href={fixesHref}>Squads fixes</a>
      </div>

      {#if notes.length}
        <div class="filt">
          <span class="seg" role="group" aria-label="Which notes">
            {#each FILTERS as [k, label] (k)}<button aria-pressed={f === k} onclick={() => choose(k)}>{label} ({r.filters[k] ?? 0})</button>{/each}
          </span>
          {#if list.length}<span class="cnt">Newest first. Showing {Math.min(shown, list.length)} of {list.length}.</span>{/if}
        </div>
      {/if}

      <section class="sheet" aria-label="Every note">
        {#if !notes.length}
          <div class="empty2"><h3>No notes yet.</h3>
            <p class="muted">{#if r.first_notes_at && new Date(r.first_notes_at) > new Date()}The first notes are written at {hhmm(r.first_notes_at)} UTC on {day(r.first_notes_at)}, and they appear here as each one is finished.{:else}The first notes appear here as each one is finished.{/if} Each call is checked when it is 7 days old.</p>
          </div>
        {:else if !list.length}
          <div class="empty2"><h3>No notes match "{FILTERS.find(([k]) => k === f)?.[1]}".</h3>
            <p class="muted">{#if f === 'right' || f === 'wrong'}{c.graded ? `No call came out ${f} yet.` : `No call is a week old yet.${r.next_check_on ? ` The first are checked on ${short7(r.next_check_on)}.` : ''}`}{:else}No condition has broken yet.{/if}</p>
            <button class="btn alt" onclick={() => choose('all')}>Show all {notes.length} notes</button>
          </div>
        {:else}
          <table class="tbl calls"><thead><tr>
            <th>Coin</th><th>Written</th><th>Call</th><th>Since then, against SOL <Help label="Since then, against SOL" /></th><th>Conditions <Help label="Conditions" /></th><th>After 7 days <Help label="After 7 days" /></th><th>Fingerprint <Help label="Fingerprint" /></th>
          </tr></thead><tbody>
            {#each list.slice(0, shown) as x (x.id)}
              {@const g = x.after_7_days}
              <tr class="pick" class:brk={x.conditions.broken > 0} tabindex="0" aria-selected={sel === x.id} onclick={() => pick(x.id)} onkeydown={(e) => e.key === 'Enter' && pick(x.id)}>
                <td class="cn"><b>{x.coin.symbol || short(x.coin.mint)}</b><span>{x.coin.name}</span></td>
                <td class="d">{written(x.written_at)}{#if versions.get(x.id)}<small>Version {versions.get(x.id)}</small>{/if}</td>
                <td class="sd">{x.call?.said_words ?? 'No call'}{#if x.call}<small>How sure: {x.call.confidence} of 100</small>{/if}</td>
                <td class="ss">{x.since?.words ?? 'Not known yet'}</td>
                <td class="co">{condWords(x)}{#if x.conditions.broken}, <span class="bk"><Icon name="cross" />{brokeWords(x)}</span>{/if}</td>
                <td class="r7">{#if g}<span class="res"><span class="w {g.right ? 'ok' : 'no'}"><Icon name={g.right ? 'check' : 'cross'} />{g.right ? 'Right' : 'Wrong'}</span><small>{g.words}</small></span>
                  {:else}<span class="res"><span class="w na"><Icon name="clock" />Checked on {short7(x.checked_on)}</span>{#if x.waiting}<small>Waiting for CoinGecko's prices</small>{/if}</span>{/if}</td>
                <td class="fp">{#if x.fingerprint.state === 'on_solana' && x.fingerprint.signature}<a href={explorerTx(x.fingerprint.signature)} target="_blank" rel="noopener noreferrer" onclick={(e) => e.stopPropagation()}>{short(x.fingerprint.signature)}</a>{:else if x.fingerprint.state === 'waiting'}<span class="faint">Waiting to be put on Solana</span>{:else}<span class="faint">None</span>{/if}</td>
              </tr>
            {/each}
          </tbody></table>
          {#if list.length > shown}<div class="more2"><button class="btn alt sm" onclick={() => (shown += 20)}>Show 20 more</button><span>{list.length - shown} more notes</span></div>{/if}
        {/if}
      </section>

      {#if ws && notes.length}
        <section class="sheet wset" id="rule" aria-label="Which coins get a note">
          <div class="bar"><span>Which coins get a note</span><span class="faint" style="font-weight:500">{ws.frozen && ws.frozen_at ? `Frozen on ${longDay(ws.frozen_at)}` : ws.sentence}</span></div>
          <div class="pad">
            <p>{['Mandate did not pick these coins.', ws.frozen && ws.frozen_at ? `A rule picked ${ws.coins.length} Solana coins on ${longDay(ws.frozen_at)}.` : '', ws.frozen && perDay ? `Mandate wrote a note on each, ${perDay}.` : ''].filter(Boolean).join(' ')}</p>
            <!-- the frozen steps, word for word from the server; never retyped here -->
            <details class="rule"><summary><Icon name="down" />The rule, step by step <span class="faint">{ws.drop_rule.length} steps, as frozen</span></summary>
              <ol>{#each ws.drop_rule as line, i (i)}<li>{line}</li>{/each}</ol></details>
          </div>
        </section>
      {/if}
      <p class="faint" style="font-size:13px;margin-top:var(--s4)">Mandate checks each call 7 days after it was written · Times are UTC · Data by CoinGecko API</p>
    {/if}
  </Screen>
</PublicFrame>

<style>
  /* S17, from the design's record.html */
  .since { display: flex; align-items: center; gap: 6px; margin: -8px 0 var(--s4); font-size: 13px; }
  .sk { display: grid; gap: 10px; padding: 18px; }
  .rates { display: grid; grid-template-columns: 1fr 1fr 1.1fr; gap: 0; }
  .rates > div { padding: 16px 20px; display: grid; gap: 6px; align-content: start; min-width: 0; }
  .rates > div + div { border-left: 1px solid var(--rule); }
  .rates .lab { display: inline-flex; align-items: center; gap: 6px; }
  .rates .big { font: 600 34px/1 var(--f-form); letter-spacing: -0.03em; }
  .rates .big small { font: 500 15px var(--f-form); letter-spacing: 0; color: var(--ink-soft); margin-left: 6px; }
  .rates .note2 { font-size: 13px; color: var(--ink-faint); line-height: 1.45; }
  .rates .how { font-size: 13px; line-height: 1.5; color: var(--ink-soft); margin: 0; }
  .filt { display: flex; gap: 12px; align-items: center; flex-wrap: wrap; margin: var(--s5) 0 var(--s3); }
  .filt .seg button { min-height: 36px; }
  .filt .cnt { font-size: 13px; color: var(--ink-faint); }
  .calls { width: 100%; }
  .calls td, .calls th { vertical-align: top; padding: 11px 10px; }
  .calls td:first-child, .calls th:first-child { padding-left: 18px; }
  .calls tr.pick { cursor: pointer; }
  .calls tr.pick:hover td { background: var(--stock); }
  .calls tr.brk td { background: var(--stamp-tint); }
  .calls tr[aria-selected='true'] td { background: var(--accent-tint); }
  .calls .cn b { display: block; font-weight: 650; }
  .calls .cn span { font-size: 12px; color: var(--ink-faint); }
  .calls .sd small, .calls .d small { display: block; font-size: 12px; color: var(--ink-faint); margin-top: 2px; }
  .calls td.ss, .calls td.co { font-size: 13px; color: var(--ink-soft); }
  .calls .bk { display: inline-flex; gap: 4px; align-items: center; color: var(--stamp); font-weight: 600; white-space: nowrap; }
  .calls .bk :global(svg) { width: 13px; height: 13px; }
  .res { display: grid; gap: 2px; }
  .res .w { display: inline-flex; gap: 6px; align-items: center; font-weight: 600; white-space: nowrap; }
  .res .w :global(svg) { width: 14px; height: 14px; }
  .res .w.ok { color: var(--accent-ink); }
  .res .w.no { color: var(--stamp); }
  .res .w.na { color: var(--ink-faint); font-weight: 500; }
  .res small { font-size: 12px; color: var(--ink-faint); }
  .fp a { font-family: var(--f-machine); font-size: 12px; color: var(--accent-ink); }
  .calls td.fp { white-space: nowrap; font-size: 13px; }
  .more2 { padding: 12px 18px; border-top: 1px solid var(--rule); display: flex; gap: 12px; align-items: center; font-size: 14px; color: var(--ink-soft); }
  .pp { display: grid; gap: 14px; }
  .pp .said { font: 600 18px/1.35 var(--f-form); margin: 2px 0; }
  .pp a.mono { color: var(--accent-ink); }
  .px { width: 100%; }
  .px td { padding: 7px 0; font-size: 14px; }
  .px td + td { text-align: right; }
  .howone { padding: 18px; display: grid; gap: 8px; max-width: 78ch; }
  .empty2 { padding: 28px 18px; display: grid; gap: 8px; justify-items: start; }
  .empty2 h3 { font: 550 20px/1.3 var(--f-hand); margin: 0; }
  .wset { margin-top: var(--s5); }
  .wset .bar { display: flex; justify-content: space-between; gap: 8px 16px; flex-wrap: wrap; padding: 12px 18px; font-weight: 600; border-bottom: 1px solid var(--rule); }
  .wset .pad > p { margin: 0 0 8px; }
  details.rule > summary { list-style: none; cursor: pointer; display: inline-flex; flex-wrap: wrap; gap: 8px; align-items: center; padding: 8px 0; font-weight: 600; min-height: 44px; }
  details.rule > summary::-webkit-details-marker { display: none; }
  details.rule > summary :global(svg) { width: 16px; height: 16px; transition: transform 160ms; }
  details.rule[open] > summary :global(svg) { transform: rotate(180deg); }
  details.rule > summary .faint { font-weight: 400; font-size: 14px; }
  details.rule ol { margin: 4px 0 0; padding-left: 22px; display: grid; gap: 8px; font-size: 14px; line-height: 1.5; color: var(--ink-soft); max-width: 72ch; }
  @media (prefers-reduced-motion: reduce) { details.rule > summary :global(svg) { transition: none; } }
  .px th { font-size: 12px; font-weight: 500; color: var(--ink-faint); text-align: right; padding: 4px 0; }
  @media (max-width: 1023px) {
    .rates { grid-template-columns: 1fr 1fr; }
    .rates > div:nth-child(3) { grid-column: 1 / -1; border-left: 0; border-top: 1px solid var(--rule); }
    .rates > div { padding: 14px; }
    .rates .big { font-size: 28px; }
    .calls thead { display: none; }
    .calls tr { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 4px 12px; padding: 12px 14px; border-top: 1px solid var(--rule); }
    .calls tr.brk { background: var(--stamp-tint); }
    .calls td { padding: 0 !important; border: 0 !important; display: block; height: auto; background: none !important; }
    .filt .seg { max-width: 100%; overflow-x: auto; }
    .filt .seg button { flex: none; padding: 0 8px; font-size: 13px; white-space: nowrap; }
    .calls td.d { grid-column: 2; grid-row: 1; text-align: right; font-size: 13px; color: var(--ink-faint); }
    .calls td.sd { grid-column: 1 / -1; font-size: 14px; }
    .calls td.ss::before { content: 'Since then, against SOL'; display: block; font-size: 12px; color: var(--ink-faint); }
    .calls td.r7::before { content: 'After 7 days'; display: block; font-size: 12px; color: var(--ink-faint); }
    .calls td.co { grid-column: 1 / -1; }
    .calls td.fp { grid-column: 1 / -1; }
  }
</style>
