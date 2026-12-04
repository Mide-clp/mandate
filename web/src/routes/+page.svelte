<!-- S01 Front door: the check-up. One promise, one box that takes a wallet, a coin or a Squads ("Check", with a live
     hint under it; an address is resolved by GET /api/resolve first), links to a sample wallet, the sample Squads and
     JUP (once the coin page is built), a finished sample answer in four lines, then what "Check this every hour" adds and what the agent can
     and cannot do. No sign-in needed anywhere on it. A wrong paste is answered beside the field. The sample's
     addresses come from /api/mode's sample block; its answer is the sample's own check-up. -->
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
  import FourLines from '$lib/checkup/FourLines.svelte';
  import { day, hhmm } from '$lib/format';
  import { COIN_PAGE, SAMPLE_ONLY, follow, keep, pastedHref, pastedKind, readsAddresses, sampleAddresses, ticker, startCheckup, type CheckupView, type Part } from '$lib/checkup';

  let kill = $state<Kill | null>(null);
  let addr = $state('');
  let bad = $state(false);
  let field: HTMLInputElement;
  let sample = $state<CheckupView | null>(null);
  let sampleLoading = $state(true);
  const fixture = import.meta.env.DEV && typeof location !== 'undefined' && !!new URLSearchParams(location.search).get('fixture');
  const addrs = $derived(sampleAddresses(app.mode));
  // in the drawn states (dev) the sample links work without the core's sample block
  const sq = $derived(addrs.squads ?? (fixture ? 'fixture-squads' : null));
  const wa = $derived(addrs.wallet ?? (fixture ? 'fixture-wallet' : null));

  onMount(() => {
    api<Kill>('/api/kill').then((k) => (kill = k)).catch(() => {});
    if (matchMedia('(min-width: 1024px)').matches) field?.focus({ preventScroll: true });
  });
  let stop: (() => void) | undefined;
  let asked = false;
  $effect(() => {
    if (asked || !app.loaded) return;
    asked = true;
    if (!sq) return void (sampleLoading = false);
    startCheckup(sq)
      .then((r) => (stop = follow(r.id, (v) => { sample = v; if (v.status !== 'working') sampleLoading = false; }, () => (sampleLoading = false))))
      .catch(() => (sampleLoading = false));
    return () => stop?.();
  });

  const rep = $derived(sample?.status === 'ready' ? sample.report : null);
  const ps = $derived(rep?.parts ?? []);
  const head = $derived.by(() => {
    if (!rep) return '';
    const n = rep.verdict.need_work, all = ps.length;
    if (!n) return 'Sample check-up: nothing needs work.';
    return `Sample check-up: ${n} of ${all} parts ${n === 1 ? 'needs' : 'need'} work.${rep.verdict.fix_ready ? ' Mandate has a fix ready for the money.' : ''}`;
  });
  const stamp = $derived(rep ? `Sample data · ${rep.sample && rep.kind !== 'wallet' ? 'Example Co-op, ' : ''}${day(rep.as_of)}, ${hhmm(rep.as_of)} UTC` : '');
  const hrefOf = (p: Pick<Part, 'id'>) => keep(`/checkup/${sample?.id}#${p.id}`);
  const checkHref = (a: string) => keep(`/checkup?a=${encodeURIComponent(a)}`);

  // one box, three kinds: the hint under the field says which it looks like before anything is sent
  const kind = $derived(pastedKind(addr.trim()));
  const hint = $derived.by(() => {
    const v = addr.trim();
    if (kind === 'coin') return `A coin: ${ticker(v)}. You will see Mandate's view on it and the warning signs to look out for.`;
    if (kind === 'address') return 'That looks like an address. Mandate works out whether it is a Squads, a wallet or a coin, then opens the right page.';
    if (kind === 'bad') return 'Keep going. A Solana address is 32 to 44 letters and numbers.';
    // product review 2, N2: promise only what is built (no holdings page; the coin line waits for the coin page)
    return COIN_PAGE ? "A coin name shows Mandate's view on that coin." : '';
  });
  // N1: a copy with no Solana connection says so before anything is pasted
  const live = $derived(readsAddresses(app.mode));
  let going = $state(false);
  async function submit(e: SubmitEvent) {
    e.preventDefault();
    const v = addr.trim();
    const fx = import.meta.env.DEV && fixture && v.startsWith('fixture');
    if (!fx && kind !== 'coin' && kind !== 'address') {
      bad = true;
      field.focus();
      return;
    }
    bad = false;
    going = true;
    const to = fx ? `/checkup?a=${encodeURIComponent(v)}` : await pastedHref(v);
    going = false;
    if (to) goto(keep(to));
  }
  const NEVER: [string, boolean, string][] = [
    ['Propose a fix in Squads', true, 'Mandate only ever proposes; a person approves in Squads.'],
    ['Sign a fix', false, "Only your signers' approvals count in Squads. The agent is not a signer."],
    ['Carry out a fix', false, 'Only a member your Squads allows to, after enough signers approve.'],
    ['Hold a key that moves money', false, "Your keys stay in your wallets. Mandate keeps only the agent's key, encrypted."]
  ];
</script>

<PublicFrame title="Mandate: check your Squads in a minute">
  <Screen title="Mandate, for teams on Squads" verdict="Find out what could hurt your team's treasury. It takes about a minute." sub="Paste your Squads or wallet address. You get four answers. Do enough people have to sign? Is too much in one token? How long will your stablecoins last? What would a bad market day cost you?" {kill} sample={false}>
    <form class="paste" novalidate aria-label="Check an address" onsubmit={submit}>
      <label for="addr">{COIN_PAGE ? 'Squads address, wallet address or coin name' : 'A Squads or a wallet address'}</label>
      <div class="row">
        <input id="addr" name="a" bind:this={field} bind:value={addr} autocomplete="off" spellcheck="false" placeholder={COIN_PAGE ? 'Paste an address, or type a coin name like JUP' : 'Paste an address'} aria-invalid={bad ? 'true' : undefined} aria-describedby={bad ? 'addr-hint addr-err' : 'addr-hint'} oninput={() => bad && (kind === 'coin' || kind === 'address') && (bad = false)} />
        {#if bad}<p class="err" id="addr-err" role="alert"><Icon name="alert" />{COIN_PAGE ? 'Mandate cannot find that. A Solana address is 32 to 44 letters and numbers. A coin name is short, like JUP. Check it was copied whole.' : 'That is not a whole address. A Solana address is 32 to 44 letters and numbers.'}</p>{/if}
        <button class="btn lg" type="submit" disabled={going}><Icon name="look" />Check this address</button>
      </div>
      <!-- the error above says it once (review 2, row 19); with no Solana connection the field says so first (row 1 to 3) -->
      <p class="hint" class:off={!live} id="addr-hint" aria-live="polite">{!live ? SAMPLE_ONLY.field : bad ? '' : hint}</p>
      {#if sq || wa || COIN_PAGE}<p class="or">No address to hand? {#if wa}<a href={checkHref(wa)}>See a sample wallet</a>{/if}{#if sq}<a href={checkHref(sq)}>See the sample Squads</a>{/if}{#if COIN_PAGE}<a href={keep('/coin/JUP')}>See JUP</a>{/if}</p>{/if}
      <p class="safe"><Icon name="shield" />Mandate only looks at what is public on Solana and CoinGecko. You do not sign in, and it never asks for a key.</p>
    </form>

    {#if sampleLoading && sq}
      <section class="sheet sample" aria-label="A sample check-up" aria-busy="true"><div class="bar"><span>A sample check-up</span></div>
        <FourLines parts={[{ id: 'signing', name: 'Who must sign', grade: 'good', line: '', say: '' }, { id: 'money', name: 'Money', grade: 'good', line: '', say: '' }, { id: 'runway', name: 'Runway', grade: 'good', line: '', say: '' }, { id: 'days', name: 'On a bad market day', grade: 'good', line: '', say: '' }]} href={() => '#'} pending={['signing', 'money', 'runway', 'days']} />
      </section>
    {:else if rep && sample}
      <section class="sheet sample" aria-label="A sample check-up">
        <div class="bar"><span>{head} <Help label={head} /></span><small>{stamp}</small></div>
        <FourLines parts={ps} href={hrefOf} home />
        <div class="foot3"><span>Select any number to see its source · Data by CoinGecko API · Balances and signers from Solana</span><a class="btn alt sm" href={keep(`/checkup/${sample.id}`)}>Open the sample check-up<Icon name="right" /></a></div>
      </section>
    {/if}

    <div class="below">
      <div class="two2">
        <section class="sheet" aria-label="After the check-up">
          <div class="bar"><span>After the check-up: have Mandate check every hour <Help label="After the check-up: have Mandate check every hour" /></span></div>
          <div class="steps4">
            <div><b class="k">1</b><span><b>Sign in</b> with a wallet that can sign for your Squads. You sign a message, not a transaction.</span></div>
            <div><b class="k">2</b><span><b>Choose your rules.</b> Mandate suggests some from your check-up and shows where each one stands today.</span></div>
            <div><b class="k">3</b><span><b>Add the agent's key</b> in Squads. Mandate then checks your rules every hour. It can suggest a fix, never sign one.</span></div>
            <div><b class="k">4</b><span><b>When a rule breaks,</b> the agent looks into it and proposes a fix. Your signers approve or reject it in Squads.</span></div>
          </div>
        </section>
        <section class="sheet" aria-label="What the agent can and cannot do">
          <div class="bar"><span>What the agent can and cannot do <Help label="What the agent can and cannot do" /></span></div>
          <table class="tbl never"><tbody>
            {#each NEVER as [a, on, how] (a)}
              <tr><td>{#if on}<span class="tick" role="img" aria-label="Yes"><Icon name="check" /></span>{:else}<span class="tick no" role="img" aria-label="No"></span>{/if}{a}</td><td>{#if on}<StatusPill text="Can" kind="ok" />{:else}<StatusPill text="Never" kind="ink" />{/if}</td><td class="muted">{how}</td></tr>
            {/each}
          </tbody></table>
        </section>
      </div>
      <p class="faint" style="font-size:13px">Times are UTC · Data by CoinGecko API · Who must sign checked against the Solana Operational Security Standard</p>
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
  .paste .err { color: var(--stamp); font-size: 14px; display: flex; gap: 6px; align-items: flex-start; }
  .paste .err :global(svg) { width: 15px; height: 15px; flex: none; margin-top: 3px; }
  .paste .or { font-size: 14px; color: var(--ink-soft); display: flex; flex-wrap: wrap; gap: 4px 14px; }
  .paste .or a { color: var(--accent-ink); font-weight: 600; }
  .paste .safe { font-size: 13px; color: var(--ink-faint); display: flex; gap: 6px; align-items: center; }
  .paste .safe :global(svg) { width: 14px; height: 14px; flex: none; }
  .sample { margin-top: var(--s5); }
  .sample .bar { display: flex; gap: 12px; align-items: center; }
  .sample .bar > span:first-child { flex: 1; }
  .sample .bar small { font: 400 13px var(--f-form); color: var(--ink-faint); }
  .sample .foot3 { display: flex; justify-content: space-between; gap: 12px; align-items: center; padding: 12px 18px; border-top: 1px solid var(--rule); font-size: 13px; color: var(--ink-faint); }
  .two2 { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr); gap: var(--s5); align-items: start; }
  .never td:first-child { width: 40%; font-weight: 600; }
  .never td:first-child :global(.tick) { margin-right: 8px; }
  .never td:nth-child(2) { white-space: nowrap; width: 72px; }
  .steps4 { display: grid; gap: 0; padding: 4px 0 8px; }
  .steps4 div { display: grid; grid-template-columns: 28px 1fr; gap: 12px; padding: 10px 16px; align-items: start; }
  .steps4 b.k { width: 28px; height: 28px; border-radius: 50%; display: grid; place-items: center; font: 600 13px var(--f-form); background: var(--accent-tint); color: var(--accent-ink); }
  .steps4 span { line-height: 1.45; padding-top: 4px; }
  .steps4 span b { font-weight: 600; }
  @media (pointer: coarse) { .paste .or a { display: inline-flex; align-items: center; min-height: 44px; } }
  @media (max-width: 1023px) {
    .paste { padding: 16px; }
    .paste .row { grid-template-columns: minmax(0, 1fr); }
    .paste .row .btn, .paste .row .err { grid-column: 1; grid-row: auto; }
    .paste input { font-size: 14px; }
    .never tr { display: grid; grid-template-columns: minmax(0, 1fr) auto; padding: 4px 0; }
    .never td { border: 0; }
    .never td:first-child { width: auto; }
    .never td:nth-child(3) { grid-column: 1 / -1; padding-top: 0; }
    .sample .bar small { display: none; }
    .sample .foot3 { flex-direction: column; align-items: flex-start; }
    .two2 { grid-template-columns: minmax(0, 1fr); }
  }
</style>
