<!-- How it works: a coin, from the wallet to the result a week later. Then who does what, and the words Mandate uses.
     The hours, days and thresholds are read from the service as it runs. -->
<script lang="ts">
  import { view } from '$lib/state/view.svelte';
  import { getGuide, hourUTC, type GuideFacts } from '$lib/activity';
  import { getRecord } from '$lib/record';
  import Foot from '$lib/kit/Foot.svelte';

  let g = $state<GuideFacts | null>(null);
  let notes = $state(0);
  getGuide().then((x) => (g = x), () => {});
  getRecord().then((r) => (notes = r.counts.notes), () => {});
  const whole = (v: number) => '$' + v.toLocaleString('en-US');
  const days = $derived(g?.horizon_days ?? 7);
  const hr = $derived(g?.holdings_rules);
  const S = $derived<[string, string, string, string?, string?][]>([
    ['You bring the coins', "Sign in with your wallet, or enter a wallet address, a coin's address or a coin's name. Mandate never suggests a coin to you.", 'You', '/', 'See the two ways in'],
    ['It leaves out what is not worth researching', `In a wallet, a coin is researched when you hold at least ${hr ? whole(hr.min_value) : '$10'} of it, it has a live market and it is still listed. Stablecoins are shown and not researched. The page lists every coin left out, with its value and the reason, and you can ask for one worth ${hr ? whole(hr.min_value) : '$10'} or more to be researched anyway.`, 'Code', view.address ? view.home : undefined, view.mine ? 'See your wallet' : 'See the wallet'],
    ['It gathers the facts', 'Price and trading, holders, the money in its pools, safety, social activity and the news. Each fact gets a number and keeps its source and the time it answered. What Mandate cannot check, it lists.', 'Code'],
    ['Four researchers read up', 'The project, social activity, the story, and what is on Solana. Each may only record a claim together with its source.', 'AI, checked by code'],
    ['A second pass argues against it', 'It is told to disagree. It can weaken or remove a claim and lower how sure the note is. It cannot add facts.', 'AI'],
    ['It writes the note', `A call for the next ${days} days against SOL, the case for, the case against, and the conditions that would prove it wrong. Code takes out any claim with no fact behind it, and the note's fingerprint goes to Solana.`, 'AI, checked by code'],
    ['It checks every day', `${g ? `From ${hourUTC(g.daily_check_hour)} UTC each` : 'Each day every'} condition is checked against new facts. A condition breaks only after 2 or 3 checks in a row outside its limit. One bad check is not a break.`, 'Code', view.address ? '/activity' : undefined, 'See the daily checks'],
    ['It shows the result', `${days === 7 ? 'Seven' : days} days after the note, the call is checked against SOL, right or wrong, even when a condition has broken. Every note stays on the Record.`, 'Code', '/record', 'Open the Record']
  ]);
  const WORDS: [string, string][] = [
    ['Note', 'What Mandate writes about one coin: a call, the case for, the case against and its conditions. Never rewritten.'],
    ['Call', 'Where the coin will end the next 7 days against SOL: more than 5 points ahead, more than 5 behind, or within 5.'],
    ['Fact', 'One number or headline with its source and the time it answered. Every claim cites at least one.'],
    ['Condition', 'Something code can check each day that, if it breaks, counts against the note.'],
    ['Within limit', 'The condition was inside its limit at the last check.'],
    ['Outside its limit', 'Past its limit on one or two checks in a row. Not yet a break.'],
    ['Broken', 'Outside its limit on 2 or 3 checks in a row. It stays broken.'],
    ['Could not check', 'The number was not available. Mandate never guesses it.'],
    ['Deep dive', 'The research behind a note: four researchers and a second pass.'],
    ['Fingerprint', 'A short code of the note, written to Solana when the note is, so nobody can change the note later.'],
    ['Daily review', 'One line a day on each coin in your wallet: steady, worth a look, or needs you.'],
    ['Fix', "A change Mandate proposes in a team's Squads when a rule breaks. A person approves it."]
  ];
</script>

<svelte:head><title>How it works · Mandate</title></svelte:head>
<header class="ph"><p class="eyebrow">How it works</p><h1 class="h1">Your coins, from the wallet to the result a week later.</h1><p class="lede">Eight steps, always in this order.{notes ? ` ${notes.toLocaleString('en-US')} ${notes === 1 ? 'note has' : 'notes have'} been through them so far.` : ''}</p></header>
<section class="sec">
  {#each S as [t, p, who, href, label], i (t)}
    <div class="step"><span class="no">{i + 1}</span><div><h2>{t}</h2><p>{p}</p></div><div class="who"><b>Done by</b>{who}{#if href}<br /><a {href}>{label}</a>{/if}</div></div>
  {/each}
</section>
<section class="sec">
  <header><h2 class="h2">Who does what</h2></header>
  <ul class="rows who3">
    <li><b>Code</b><span class="muted">Gathers every fact, checks every number in a note against it, runs the daily checks, decides when a condition is broken, checks each call after 7 days and writes every sentence under Activity.</span></li>
    <li><b>AI</b><span class="muted">Reads and writes: the researchers' claims, the second pass, the note, a daily line on each coin you hold, and answers to questions. It never decides a number or a result.</span></li>
    <li><b>A person</b><span class="muted">You choose the coins, and you decide what to do with a note. For a team's Squads, your signers approve or leave every fix. Mandate only ever proposes; a person approves in Squads.</span></li>
  </ul>
</section>
<section class="sec">
  <header><h2 class="h2">The words Mandate uses</h2></header>
  <dl class="gl">{#each WORDS as [a, b] (a)}<div><dt>{a}</dt><dd>{b}</dd></div>{/each}</dl>
</section>
<Foot />

<style>
  .step { display: grid; grid-template-columns: 72px minmax(0, 1fr) 320px; gap: 32px; padding: 26px 0; border-bottom: 1px solid var(--rule); align-items: start; }
  .step .no { font: 400 52px/0.9 var(--serif); color: var(--ink-3); }
  .step h2 { font: 500 26px/1.2 var(--serif); }
  .step p { margin-top: 8px; color: var(--ink-2); max-width: 60ch; font-size: 16px; }
  .step .who { font-size: 13.5px; }
  .step .who b { display: block; font: 600 12px var(--sans); letter-spacing: 0.08em; text-transform: uppercase; color: var(--ink-3); margin-bottom: 4px; }
  .step .who a { display: inline-block; margin-top: 10px; }
  .who3 > li { grid-template-columns: 200px 1fr; }
  .who3 b { font: 500 20px var(--serif); }
  .gl { columns: 2; column-gap: 48px; margin: 8px 0 0; }
  .gl div { break-inside: avoid; padding: 12px 0; border-bottom: 1px solid var(--rule); }
  .gl dt { font-weight: 600; }
  .gl dd { margin: 2px 0 0; color: var(--ink-2); font-size: 14.5px; }
  @media (max-width: 860px) {
    .step { grid-template-columns: 44px 1fr; gap: 12px; }
    .step .no { font-size: 34px; }
    .step .who { grid-column: 2; }
    .step .who a { margin-top: 0; padding: 12px 0; }
    .who3 > li { grid-template-columns: 1fr; gap: 4px; }
    .gl { columns: 1; }
  }
</style>
