<!-- The call, /coin/{id}: Mandate's latest call on the coin for 7 days against SOL, how sure it is, its fingerprint;
     the case for and the case against; the conditions in short, each opening its own page. With no call yet: where
     the first call is up to, and the coin's numbers now. -->
<script lang="ts">
  import Icon from '$lib/ui/Icon.svelte';
  import Help from '$lib/ui/Help.svelte';
  import { short, day, hhmm } from '$lib/format';
  import { STATE, explorerTx, conditionHref } from '$lib/coin';
  import { getCoinView } from '$lib/coinpage/view.svelte';
  import Measures from '$lib/coinpage/Measures.svelte';

  const v = getCoinView();
  const p = $derived(v.p!);
  const q = $derived(v.q);
  const sym = $derived(p.symbol || short(p.mint));
  const note = $derived(p.note);
  const call = $derived(note?.call ?? null);
  const bench = $derived(call?.benchmark === 'BTC' ? 'Bitcoin' : (call?.benchmark ?? 'SOL'));
  const checkDay = $derived(call?.graded_on ? day(call.graded_on + 'T00:00:00Z').replace(/ \d{4}$/, '') : '');
  const rightIf = $derived.by(() => {
    if (!call) return '';
    if (call.said === 'within') return `Right if the two end the week within ${call.band_points || 5} points of each other.`;
    return `Right if it ends the week more than ${call.band_points || 5} points ${call.said === 'ahead' ? 'ahead of' : 'behind'} ${bench}.`;
  });
  const conds = $derived(note?.conditions ?? []);
  const written = (iso: string | null) => (iso ? `${day(iso)}, ${hhmm(iso)} UTC` : '');
  // the first call is usually ready within a couple of minutes of starting
  const fresh = $derived(!!p.writing_since && Date.now() - Date.parse(p.writing_since) < 2 * 60e3);
</script>

{#if note}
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
    <section class="sheet" aria-label="The case for"><div class="bar"><span>The case for</span></div><div class="pad">{note.case}</div></section>
    <section class="sheet" aria-label="The case against"><div class="bar"><span>The case against <Help label="The case against" /></span></div><div class="pad">{note.case_against}<p class="faint" style="font-size:13px;margin-top:8px">Argued by the doubter, the part of Mandate that argues for the other side.</p></div></section>
  </div></div>

  <div class="below"><section class="sheet" aria-label="What would prove it wrong">
    <div class="bar"><span>What would prove it wrong <Help label="What would prove it wrong" /></span><span class="faint" style="font-weight:500">{conds.length} {conds.length === 1 ? 'condition' : 'conditions'}, checked once a day</span></div>
    <ul class="short">
      {#each conds as c (c.n)}
        {@const w = STATE[c.state] ?? STATE.unknown}
        <li><a class="link" href={conditionHref(q, c.n)}>{c.sentence}</a><span class="stw {c.state}"><Icon name={w[1]} />{w[0]}</span></li>
      {/each}
    </ul>
    <p class="foot"><a class="link" href={`/coin/${encodeURIComponent(q)}/conditions`}>See every condition, its last check and when it last changed</a></p>
  </section></div>
{:else}
  {#if p.writing}
    <section class="sheet" aria-label="Where the call is up to"><div class="bar"><span>No call yet</span></div>
      <div class="pad"><p class="say">Mandate is writing its first call on {sym}. {fresh ? 'It is ready in about 2 minutes.' : `It started at ${hhmm(p.writing_since ?? null)} UTC.`}</p></div></section>
  {/if}
  <div class="below"><Measures {p} {sym} /></div>
{/if}
