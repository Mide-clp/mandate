<!-- S20 A broken condition (PLAN-v3 1g item 4, HANDOFF 4 and 5 Dec): one of a note's conditions. What broke, the number
     it was at against its limit, and its last 8 daily checks as dots on a line with the limit dashed, every number
     printed under its day (the one past the limit in red and larger, so it reads without colour); the note and the
     doubter; the note's number check; one action: See the prepared sale when it broke (M7, S21: the sheet, for the wallet
     signed in, the wallet in ?w=, or the sample wallet with ?w=sample; ?sale=1 opens it), else See the note. States: a
     condition that is not broken says its state
     plainly, no alarm; check=miss (a number in the note did not match CoinGecko): the note and the doubter are held
     back and the break is still stated. kind=team is not built: a coin note's condition is not a team's rule, and the
     team's problem page (S09) has its own route. The sentences at the top are the core's. -->
<script lang="ts">
  import { page } from '$app/state';
  import { Evidence, setEvidence } from '$lib/state/evidence.svelte';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Fig from '$lib/ui/Fig.svelte';
  import Help from '$lib/ui/Help.svelte';
  import SnapshotLine from '$lib/ui/SnapshotLine.svelte';
  import { short, day, hhmm } from '$lib/format';
  import { keep } from '$lib/checkup';
  import { ApiError } from '$lib/api';
  import { getCondition, STATE, explorerTx, type ConditionPage, type DayCheck } from '$lib/coin';
  import { app } from '$lib/state/app.svelte';
  import SaleSheet from '$lib/ui/SaleSheet.svelte';

  const q = $derived((page.params.q ?? '').trim());
  const cid = $derived(page.params.condition ?? '');
  // svelte-ignore state_referenced_locally
  const ev = new Evidence('/api/coins/none/');
  setEvidence(ev);

  let p = $state<ConditionPage | null>(null);
  let err = $state<{ line: string; sub: string } | null>(null);
  let loading = $state(true);

  $effect(() => {
    const want = q + '/' + cid;
    loading = true;
    p = null;
    err = null;
    getCondition(q, cid).then(
      (r) => {
        if (want !== q + '/' + cid) return;
        p = r;
        if (r.facts_base) ev.team = r.facts_base;
        loading = false;
      },
      (e) => {
        if (want !== q + '/' + cid) return;
        const gone = e instanceof ApiError && e.status === 404;
        err = gone
          ? { line: 'Mandate has no such condition on this coin.', sub: 'It may be from a link to another coin. The coin page lists every condition in its note.' }
          : { line: 'Mandate could not open this condition just now.', sub: e instanceof ApiError && e.sentence ? e.sentence : 'Nothing was counted. Try again in a minute.' };
        loading = false;
      }
    );
  });

  const sym = $derived(p?.symbol || (p?.mint ? short(p.mint) : q.toUpperCase()));
  const c = $derived(p?.condition ?? null);
  const broken = $derived(c?.state === 'broken');
  const miss = $derived(p?.number_check.state === 'miss');
  const note = $derived(p?.note ?? null);
  const call = $derived(note?.call ?? null);
  const coinHref = $derived(keep(`/coin/${encodeURIComponent(q)}`));
  const title = $derived(p ? `${sym} · ${broken ? 'a condition broke' : 'a condition'}` : sym);
  const written = (iso: string | null | undefined) => (iso ? `${day(iso)}, ${hhmm(iso)} UTC` : '');
  const checkDay = $derived(call?.graded_on ? day(call.graded_on + 'T00:00:00Z').replace(/ \d{4}$/, '') : '');
  const checked = $derived(!!call?.graded_on && new Date(call.graded_on + 'T00:00:00Z').getTime() <= Date.now());
  const w = $derived(STATE[c?.state ?? 'unknown'] ?? STATE.unknown);
  const checksLabel = $derived(p && p.checks.length > 1 ? `The last ${p.checks.length} daily checks` : 'The check so far');

  // the last checks against the limit: dots on a line, the limit a dashed rule, numbers printed below
  const W = 560, H = 80;
  const chart = $derived.by(() => {
    if (!p || !c) return null;
    const pts = p.checks.map((k, i) => ({ k, i, v: k.value }));
    const vals = pts.filter((x) => x.v != null).map((x) => x.v as number);
    if (!vals.length) return null;
    const lim = c.limit.value;
    const all = lim != null ? [...vals, lim] : vals;
    let lo = Math.min(...all), hi = Math.max(...all);
    const pad = (hi - lo) * 0.15 || Math.abs(hi) * 0.1 || 1;
    lo -= pad;
    hi += pad;
    const n = Math.max(p.checks.length, 2);
    const x = (i: number) => 20 + (i * (W - 40)) / (n - 1);
    const y = (v: number) => H - 6 - ((v - lo) / (hi - lo)) * (H - 14);
    const dots = pts.filter((x) => x.v != null).map((d) => ({ cx: x(d.i), cy: y(d.v as number), over: d.k.state === 'broken' }));
    return { dots, line: dots.map((d) => `${d.cx},${d.cy}`).join(' '), limY: lim != null ? y(lim) : null };
  });
  const aria = $derived(
    p && c ? `${c.sentence}, checked daily: ${p.checks.map((k) => `${k.day} ${k.display}`).join(', ')}. The limit is ${c.limit.display}.` : ''
  );
  const label = (k: DayCheck) => (k.value == null && !k.text ? 'Not checked' : k.display);

  // the prepared sale: for ?w= (an address, or "sample"), else the wallet signed in, else none (the sheet asks to sign in)
  const saleWallet = $derived(page.url.searchParams.get('w') || app.wallet || '');
  const canSell = $derived(broken && !miss && !!p);
  let saleOpen = $state(false);
  let asked = false;
  $effect(() => {
    if (canSell && !asked && page.url.searchParams.get('sale')) {
      asked = true;
      saleOpen = true;
    }
  });
  const keepHref = $derived(saleWallet ? keep(`/wallet/${encodeURIComponent(saleWallet)}`) : coinHref);
</script>

<svelte:head><meta name="robots" content="noindex" /><meta name="referrer" content="no-referrer" /></svelte:head>

{#snippet actions()}
  {#if canSell}
    <button class="btn lg" onclick={() => (saleOpen = true)}><Icon name="wallet" />See the prepared sale</button>
  {:else if p}
    <a class="btn lg" href={coinHref}><Icon name="look" />See the note</a>
  {:else if err}
    <a class="btn lg alt" href={coinHref}><Icon name="look" />Open {q.toUpperCase()}</a>
  {/if}
{/snippet}

{#snippet snapline()}<SnapshotLine as="banner" />{/snippet}

<PublicFrame title="{p ? (broken ? `${sym}: a condition broke` : `${sym}: a condition`) : sym} · Mandate">
  <Screen {title} sample={false} pin={!!p}
    verdict={err ? err.line : p ? p.sentence : 'Opening this condition.'}
    sub={err ? err.sub : p ? p.sub : ''}
    acts={p || err ? actions : undefined}
    notices={p && note ? snapline : undefined}>
    {#if loading}
      <section class="sheet" aria-busy="true"><div class="sk"><span class="skel" style="width:40%;height:20px"></span><span class="skel" style="width:70%;height:14px"></span><span class="skel" style="height:80px"></span></div></section>
    {:else if p && c && note}
      <div class="meta">
        {#if p.changed_at}<span>{broken ? 'Broke at the daily check' : 'Last changed'}, {written(p.changed_at)}</span>{/if}
        {#if note.written_at}<span>Note written {written(note.written_at)}</span>{/if}
        {#if call}<span>The call: {call.said_words}, written {day(note.written_at)}</span>{/if}
        <span><a class="link" href={coinHref}>All of {sym}'s conditions</a></span>
      </div>
      {#if !note.latest}
        <p class="muted older">This condition is from an earlier note on {sym}. Mandate has written a newer note since, and still checks this one every day.</p>
      {/if}

      <!-- what broke: the number against the limit, and the last checks -->
      <section class="sheet" aria-label={broken ? 'What broke' : 'The condition'}>
        <div class="bar"><span>{broken ? 'What broke' : 'The condition'} <Help label="What broke" /></span><span class="stw {c.state}"><Icon name={w[1]} />{w[0]}</span></div>
        <div class="what">
          <div>
            <span class="lab">The condition</span>
            <p class="cond">{c.sentence}</p>
            <span class="lab gap">It was at <Help label="It was at" /></span>
            <span class="big">{#if c.last_read.fact_id}<Fig id={c.last_read.fact_id} text={c.last_read.display} />{:else}{c.last_read.display === 'not known' ? 'Not known' : c.last_read.display}{/if}<small>the limit is {c.limit.display}</small></span>
            {#if c.last_read.at}<span class="by">At the daily check, {written(c.last_read.at)}</span>{/if}
            {#if c.state_why}<span class="by">{c.state_why}</span>{/if}
          </div>
          <div class="days">
            <span class="lab">{checksLabel} <Help label={checksLabel} key="The last 8 daily checks" /></span>
            {#if chart}
              <svg viewBox="0 0 {W} {H}" preserveAspectRatio="none" role="img" aria-label={aria}>
                {#if chart.limY != null}<line x1="0" x2={W} y1={chart.limY} y2={chart.limY} stroke="var(--stamp)" stroke-dasharray="4 4" stroke-width="1" vector-effect="non-scaling-stroke" />{/if}
                <polyline points={chart.line} fill="none" stroke="var(--ink-soft)" stroke-width="1.5" vector-effect="non-scaling-stroke" />
                {#each chart.dots as d, i (i)}
                  <circle cx={d.cx} cy={d.cy} r={d.over ? 5 : 3.5} fill={d.over ? 'var(--stamp)' : 'var(--field)'} stroke={d.over ? 'var(--stamp)' : 'var(--ink-soft)'} stroke-width="1.5" vector-effect="non-scaling-stroke" />
                {/each}
              </svg>
            {/if}
            <div class="lbl" style="grid-template-columns: repeat({Math.max(p.checks.length, 1)}, 1fr)">
              {#each p.checks as k (k.at)}
                <span class:over={k.state === 'broken'}><b>{#if k.fact_id}<Fig id={k.fact_id} text={label(k)} />{:else}{label(k)}{/if}</b>{k.day}</span>
              {/each}
            </div>
            {#if chart && chart.limY != null}<span class="by">The dashed line is the limit, {c.limit.display}.</span>{/if}
          </div>
        </div>
      </section>

      <!-- the note and the doubter -->
      <div class="below"><div class="two4">
        <section class="sheet" aria-label="The note"><div class="bar"><span>The note <Help label="The note" /></span></div><div class="pad">
          {#if miss}
            <p class="muted">Held back. One number in the note did not match CoinGecko (see the number check).</p>
          {:else}
            <p>{note.case}</p>
            <p class="by">{note.written_words || `Written by Mandate on ${written(note.written_at)}`}{broken ? ', before this condition broke' : ''}.</p>
            {#if note.fingerprint_state === 'on_solana' && note.fingerprint_signature}
              <p class="by">{note.fingerprint_words} <a class="mono" href={explorerTx(note.fingerprint_signature)} target="_blank" rel="noopener noreferrer">{short(note.fingerprint_signature)}</a></p>
            {:else if note.fingerprint_state === 'waiting'}
              <p class="by">Fingerprint: {note.fingerprint_words}</p>
            {/if}
            {#if note.fingerprint_state !== 'none'}<p class="by">A fingerprint is a short code made from the note. Once it is on Solana, nobody can change the note without it showing.</p>{/if}
          {/if}
        </div></section>
        <section class="sheet" aria-label="The doubter"><div class="bar"><span>The doubter <Help label="The doubter" /></span></div><div class="pad">
          {#if miss}<p class="muted">Held back with the note, and shown with it once every number matches.</p>{:else}<p>{note.doubter}</p>{/if}
          <p class="by">The doubter is the part of Mandate that argues the other side. It wrote this at the same time as the note.</p>
        </div></section>
      </div></div>

      <!-- the number check -->
      <div class="below"><section class="sheet" aria-label="The number check">
        <div class="bar"><span>The number check <Help label="The number check" /></span><span class="faint" style="font-weight:500">{p.number_check.words}</span></div>
        {#if p.number_check.rows.length}
          <table class="tbl chk"><thead><tr><th>In the note</th><th>CoinGecko's number</th><th>Where it came from</th><th>Matches</th></tr></thead><tbody>
            {#each p.number_check.rows as r, i (i)}
              <tr class:miss={!r.matches}>
                <td class="n">{r.text}<span class="src">{r.part}</span></td>
                <td class="r">{#if r.fact_id}<Fig id={r.fact_id} text={r.number} />{:else}{r.number}{/if}</td>
                <td class="s">{r.where}{#if r.from}<span class="src">{r.from}</span>{/if}</td>
                <td class="ok">{#if r.matches}<span class="stw holds"><Icon name="check" />Matches</span>{:else}<span class="stw broken"><Icon name="cross" />Does not match</span>{/if}</td>
              </tr>
            {/each}
          </tbody></table>
        {:else if p.number_check.state === 'none'}
          <div class="pad"><p class="muted">This note was written before Mandate kept its number check number by number.</p></div>
        {/if}
        <p class="foot">Code checks these, not the AI. Mandate never shows a note with a number that does not match.</p>
      </section></div>

      <!-- what you can do: one action, the prepared sale when it broke (M7), else See the note -->
      {#if !miss}
        <div class="below"><section class="sheet" aria-label="What you can do"><div class="now">
          {#if broken}
            <p><b>Mandate can prepare a sale of {sym}. You decide.</b> <span class="muted">Mandate only ever prepares; you sign in your own wallet.{note.others > 0 ? ` If you keep ${sym}, Mandate keeps checking the note's other ${note.others === 1 ? 'condition' : `${note.others} conditions`} every day.` : ''}</span></p>
            <div class="acts2"><button class="btn" onclick={() => (saleOpen = true)}><Icon name="wallet" />See the prepared sale</button><a class="link" href={keepHref}>Keep it and keep checking</a></div>
          {:else}
            <p><b>Nothing needs you here.</b> <span class="muted">Mandate checks this condition once a day. If it breaks, this page says what changed.</span></p>
            <div class="acts2"><a class="btn" href={coinHref}><Icon name="look" />See the note</a></div>
          {/if}
        </div></section></div>
      {/if}
      <p class="faint" style="font-size:13px;margin-top:var(--s4)">The call stays on the Record as it was written.{#if checkDay} Mandate {checked ? 'checked' : 'checks'} on {checkDay} whether it was right, like every call.{/if} · Times are UTC · Data by CoinGecko API</p>
    {/if}
  </Screen>
</PublicFrame>

{#if saleOpen && p && canSell}
  <SaleSheet mint={p.mint} condition={p.id} symbol={sym} wallet={saleWallet} others={note?.others ?? 0} onclose={() => (saleOpen = false)} />
{/if}

<style>
  /* S20, from the prototype's broken.html */
  .meta { display: flex; flex-wrap: wrap; gap: 6px 18px; font-size: 13px; color: var(--ink-soft); margin: -8px 0 var(--s4); }
  .older { font-size: 14px; margin: 0 0 var(--s4); }
  .sk { display: grid; gap: 10px; padding: 18px; }
  .stw { display: inline-flex; gap: 6px; align-items: center; font-weight: 600; white-space: nowrap; }
  .stw :global(svg) { width: 15px; height: 15px; flex: none; }
  .stw.holds { color: var(--accent-ink); }
  .stw.close, .stw.unknown { color: var(--warn); }
  .stw.broken { color: var(--stamp); }
  .what { display: grid; grid-template-columns: minmax(0, 1.3fr) minmax(0, 1fr); }
  .what > div { padding: 14px 18px 16px; display: grid; gap: 6px; align-content: start; }
  .what > div + div { border-left: 1px solid var(--rule); }
  .lab { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: var(--ink-faint); font-weight: 500; }
  .lab.gap { margin-top: 8px; }
  .cond { margin: 0; font-weight: 600; font-size: 16px; }
  .big { font: 600 28px/1.1 var(--f-hand); }
  .big small { font: 500 14px var(--f-form); color: var(--ink-soft); margin-left: 6px; }
  .by { font-size: 13px; color: var(--ink-faint); margin: 0; }
  .by a { color: var(--accent-ink); }
  .days svg { width: 100%; height: 96px; display: block; overflow: visible; }
  .days .lbl { display: grid; font-size: 11px; color: var(--ink-faint); text-align: center; }
  .days .lbl b { display: block; color: var(--ink); font-weight: 600; font-size: 12px; }
  .days .lbl .over b { color: var(--stamp); font-size: 14px; }
  .two4 { display: grid; grid-template-columns: 1fr 1fr; gap: var(--s4); }
  .two4 .pad { padding: 14px 18px 16px; font-size: 15px; line-height: 1.55; display: grid; gap: 10px; }
  .two4 .pad p { margin: 0; }
  .chk td, .chk th { padding: 10px; vertical-align: top; }
  .chk td:first-child, .chk th:first-child { padding-left: 18px; }
  .chk td { height: auto; }
  .chk .src { font-size: 12px; color: var(--ink-faint); display: block; }
  .chk tr.miss td { background: var(--stamp-tint); }
  .pad { padding: 14px 18px; }
  .foot { font-size: 13px; color: var(--ink-faint); padding: 10px 18px 14px; border-top: 1px solid var(--rule); margin: 0; }
  .now { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 16px; align-items: center; padding: 16px 18px; }
  .now p { margin: 0; }
  .now .acts2 { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; justify-content: flex-end; }
  @media (max-width: 1023px) {
    .what, .two4 { grid-template-columns: minmax(0, 1fr); }
    .what > div + div { border-left: 0; border-top: 1px solid var(--rule); }
    .chk thead { display: none; }
    .chk tr { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 4px 12px; padding: 10px 14px; border-top: 1px solid var(--rule); }
    .chk td { padding: 0 !important; border: 0 !important; display: block; background: none !important; }
    .chk tr.miss { background: var(--stamp-tint); }
    .chk td.n { grid-column: 1 / -1; font-weight: 600; }
    .chk td.ok { text-align: right; }
    .now { grid-template-columns: minmax(0, 1fr); }
    .now .acts2 { justify-content: flex-start; }
  }
</style>
