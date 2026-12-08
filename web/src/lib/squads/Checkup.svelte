<!-- The check-up of one address, read from Solana. The headline counts the parts. Then four parts show as ruled rows.
     Each row has its grade, one paragraph, any change to make, and its numbers at right.
     During the read, each part says so. Then "Keep it checked" follows.
     The verdict, the grades and every sentence come from the core. -->
<script lang="ts">
  import { limitOf, resetWords, reachedLine } from '$lib/limits';
  import { squadsOf, whatIs } from '$lib/lookup';
  import Credit from '$lib/research/Credit.svelte';
  import { app } from '$lib/state/app.svelte';
  import { ApiError, NOT_READING, getShared, share, stopSharing, latestCheckup, type Latest, READS, fixShown, follow, fv, joinAnd, looksLikeAddress, retryPart, startCheckup, type CheckupView, type Part } from '$lib/checkup';
  import { every, short } from '$lib/format';
  import { FIXED, gradeSt, keepCheckup, keptCheckup } from './team';
  import { mine as mySquads } from './mine.svelte';
  import { tick } from 'svelte';
  import Icon from '$lib/kit/Icon.svelte';
  import Mark from '$lib/kit/Mark.svelte';
  import Foot from '$lib/kit/Foot.svelte';

  // token: the check-up of a shared link, read-only, with short addresses. address: a Squads or a wallet.
  let { address = '', token = '' }: { address?: string; token?: string } = $props();

  // Signed in: keep this Squads in Your Squads, with a name.
  let saving = $state(false);
  let saveName = $state('');
  let saveSaid = $state('');
  let saveField: HTMLInputElement | undefined = $state();
  $effect(() => {
    void app.wallet;
    mySquads.load();
  });
  async function openSave() {
    saving = true;
    saveSaid = '';
    saveName = '';
    await tick();
    saveField?.focus();
  }
  async function saveIt(e: Event) {
    e.preventDefault();
    if (busy) return;
    busy = 'save';
    saveSaid = await mySquads.save(squads, saveName.slice(0, 24));
    busy = '';
    if (!saveSaid) saving = false;
  }

  type Err = { kind: 'failed' | 'notfound' | 'limit' | 'badinput' | 'unavailable' | 'wallet' | 'noteam'; line: string; sub: string; day?: boolean };
  let cu = $state<CheckupView | null>(null);
  let startErr = $state<Err | null>(null);
  let busy = $state('');
  let said = $state('');
  let stop: (() => void) | undefined;

  // An address like a Squads vault, with no team in its recent transactions.
  const NO_TEAM: Err = {
    kind: 'noteam',
    line: 'Mandate could not find the Squads team for this address.',
    sub: "It looks like a Squads vault, but none of its recent transactions came from its team. Paste the team's address instead: in the Squads app it is under Settings."
  };
  function toErr(e: unknown): Err {
    if (e instanceof ApiError && e.status === 429) {
      const [first, ...rest] = e.sentence.split(/(?<=\.)\s+/);
      const day = e.daily || /00:00 UTC/.test(e.sentence);
      // The day's check-ups: which limit, what still opens, and the reset time in the visitor's own time.
      if (day) return { kind: 'limit', line: reachedLine('check-ups'), sub: `More check-ups at ${resetWords(limitOf(e).resets_at)}. Check-ups you already ran, and shared links, still open.`, day };
      return { kind: 'limit', line: first, sub: rest.join(' '), day };
    }
    if (e instanceof ApiError && e.code === 'unavailable') return { kind: 'unavailable', line: NOT_READING.line, sub: NOT_READING.sub };
    // A Solana system address, not a wallet or a Squads. The heading says there is nothing to check. The core says why.
    // An address that Solana knows as a plain wallet. It is not a Squads, and its coins are the next step.
    if (e instanceof ApiError && e.code === 'wallet') return { kind: 'wallet', line: 'This is a wallet, not a Squads team.', sub: 'Mandate checks a Squads team. For a wallet it researches the coins in it.' };
    if (e instanceof ApiError && e.code === 'no_team') return NO_TEAM;
    // The Solana read failed. The core's sentence says what failed.
    if (e instanceof ApiError && e.code === 'solana' && e.sentence) {
      const [first, ...rest] = e.sentence.split(/(?<=\.)\s+/);
      return { kind: 'failed', line: first, sub: rest.join(' ') || 'Nothing was saved. Try again in a minute.' };
    }
    if (e instanceof ApiError && e.code === 'not_checked')
      return { kind: 'notfound', line: 'There is nothing to check at this address.', sub: e.sentence.replace(/\s*There is nothing to check\.$/, '') || 'It is not a wallet or a Squads.' };
    if (e instanceof ApiError && e.code === 'bad_address') return { kind: 'badinput', line: 'This is not a Solana address.', sub: 'A Solana address is 32 to 44 letters and numbers. Check that all of it was copied.' };
    return { kind: 'failed', line: 'Mandate could not check this address just now.', sub: 'Nothing was saved. Try again in a minute.' };
  }
  // A new read: the check-up on screen stays until the new one is ready. The page says that it reads.
  let rereading = $state(false);
  function watch(id: string, missing?: () => void, keepOld = false) {
    stop?.();
    rereading = false;
    stop = follow(id, (v) => {
      if (keepOld && cu?.status === 'ready') {
        if (v.status === 'working') return void (rereading = true);
        rereading = false;
        if (v.status === 'could_not_finish') return void (said = `Mandate could not read it again just now. ${v.sentence || 'Try again in a minute.'} The check-up below is the one from ${cu.report?.as_of_words ?? 'before'}.`);
      }
      cu = v;
    }, (e) => {
      rereading = false;
      if (missing && e instanceof ApiError && (e.status === 404 || e.code === 'no_checkup')) return missing();
      if (keepOld && cu?.status === 'ready') return void (said = toErr(e).line);
      startErr = toErr(e);
    });
  }
  function begin(a: string) {
    startCheckup(a).then((r) => {
      if (a !== address) return;
      keepCheckup(a, r.id);
      watch(r.id);
    }, (e) => {
      if (a !== address) return;
      // The day's check-ups are used, but this Squads has a check-up. It opens, with the refusal above it.
      const l = e instanceof ApiError ? (e.body.latest as Latest | null | undefined) : null;
      if (l?.id) {
        const x = toErr(e);
        said = x.line + (x.sub ? ' ' + x.sub : '');
        watch(l.id);
      } else startErr = toErr(e);
    });
  }
  /** Opens the newest check-up of this Squads, by any person. If there is none, it starts one. */
  function open(a: string) {
    // A Squads opens at once: its members say so, and that spends no lookup.
    // Otherwise Solana says what it is. A plain wallet starts nothing. The page says so, with a link to its coins.
    squadsOf(a).then((id) => (id ? a === address && openSquads(a) : notSquads(a)));
  }
  function notSquads(a: string) {
    whatIs(a).then((r) => {
      if (a !== address) return;
      if (r?.kind === 'wallet') startErr = { kind: 'wallet', line: 'This is a wallet, not a Squads team.', sub: 'Mandate checks a Squads team. For a wallet it researches the coins in it.' };
      else if (r?.kind === 'vault') startErr = NO_TEAM;
      else openSquads(a);
    }, () => a === address && openSquads(a));
  }
  function openSquads(a: string) {
    latestCheckup(a).then(
      (l) => {
        if (a !== address) return;
        if (l?.id && l.status !== 'could_not_finish') watch(l.id, () => begin(a));
        else begin(a);
      },
      () => a === address && begin(a)
    );
  }
  $effect(() => {
    const a = address;
    cu = null;
    startErr = null;
    said = '';
    if (token) {
      const t = token;
      stop?.();
      stop = follow(t, (v) => t === token && (cu = v), () => t === token && (startErr = { kind: 'failed', line: 'This shared check-up is not available.', sub: 'The person who shared it may have stopped sharing it. Anyone can check a Squads on Mandate.' }), getShared);
      return () => stop?.();
    }
    if (!looksLikeAddress(a)) {
      startErr = { kind: 'badinput', line: 'This is not a Solana address.', sub: 'A Solana address is 32 to 44 letters and numbers. Check that all of it was copied.' };
      return;
    }
    const id = keptCheckup(a);
    if (id) watch(id, () => (keepCheckup(a, null), open(a)));
    else open(a);
    return () => stop?.();
  });

  const rep = $derived(cu?.report ?? null);
  const ready = $derived(cu?.status === 'ready' && !!rep);
  const err = $derived<Err | null>(
    startErr ??
      (cu?.status === 'could_not_finish'
        ? cu.error === 'wallet'
          ? { kind: 'wallet', line: 'This is a wallet, not a Squads team.', sub: 'Mandate checks a Squads team. For a wallet it researches the coins in it.' }
          : cu.error === 'notfound'
          ? { kind: 'notfound', line: 'There is nothing to check at this address.', sub: (cu.sentence ?? '').replace(/^There is nothing to check at this address\.\s*/, '') || 'It is not a Squads, and it has no coins Mandate has a price for.' }
          : { kind: 'failed', line: 'Mandate could not check this address just now.', sub: cu.sentence || 'Nothing was saved. Try again in a minute.' }
        : null)
  );
  const wallet = $derived(rep ? rep.kind === 'wallet' : cu?.kind === 'wallet');
  const what = $derived(wallet ? 'wallet' : 'Squads');
  const squads = $derived(rep?.multisig ?? address);
  const reads = $derived(cu?.reads?.length ? cu.reads : READS);
  const now = $derived(reads.find((r) => r.state === 'now') ?? null);
  // No figure on this page opens its source. Thus the core's last line about a figure's source does not show.
  // A plain wallet: "who must sign" shows one time, in its row.
  const tidy = (t: string) => t;
  const sub = $derived(
    tidy((rep?.verdict.sub ?? '').replace(/\s*Select any number to see its source\.?/, '').replace(wallet ? /\s*Mandate only checks who must sign for a Squads\.?/ : /$^/, '')).trim()
  );
  // The headline of a wallet counts only the checked parts.
  const NOT = ['none', 'unknown', 'not_checked'];
  const head = $derived.by(() => {
    if (!rep) return '';
    if (!wallet) return rep.verdict.sentence;
    const checked = rep.parts.filter((p) => !NOT.includes(p.grade)), work = checked.filter((p) => p.grade === 'work').length, n = checked.length;
    if (!n) return 'Mandate could not check any part of this wallet.';
    if (n === 1) return work ? 'The 1 part checked needs work.' : 'The 1 part checked needs no work.';
    return work ? `${work} of the ${n} parts checked ${work === 1 ? 'needs' : 'need'} work.` : `None of the ${n} parts checked needs work.`;
  });
  /** A bad market day by its fall, when the numbers at right are falls. Then the sentence uses the same figures. */
  const daysByFall = $derived(!!rep && rep.market_days.length > 0 && rep.market_days.every((d) => d.fall?.value != null) && rep.market_days.some((d) => !(d.lost?.value != null && /^\$/.test(fv(d.lost)))));
  const daysSay = $derived(
    rep && daysByFall ? `This ${wallet ? 'wallet' : 'treasury'} would have fallen ${joinAnd(rep.market_days.map((d) => `${tidy(fv(d.fall))} on ${d.date}`))}.` : ''
  );
  const text = (p: Part) => (p.id === 'days' && daysSay ? daysSay : tidy(`${p.line}${p.say ? ' ' + p.say : ''}`));
  const PARTS: { id: Part['id']; name: string }[] = [
    { id: 'signing', name: 'Who must sign' },
    { id: 'money', name: 'Money' },
    { id: 'runway', name: 'Runway' },
    { id: 'days', name: 'On a bad market day' }
  ];
  const part = (id: string) => (rep && (ready || rep.done?.includes(id)) ? (rep.parts.find((p) => p.id === id) ?? null) : null);
  const MINUS = String.fromCharCode(0x2212);
  // A check-up from an earlier day says so above its parts.
  const day = (iso: string) => iso.slice(0, 10);
  const oldDay = $derived(ready && rep?.as_of && day(rep.as_of) !== new Date().toISOString().slice(0, 10) ? new Date(rep.as_of).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' }) : '');

  /** The numbers at the right of a part, as the core printed them. */
  function numbers(id: string): [string, string][] {
    if (!rep) return [];
    const out: [string, string][] = [];
    const add = (k: string, v: string | null | undefined) => v && out.push([k, tidy(v)]);
    if (id === 'signing') for (const r of rep.signing?.rows ?? []) add(r.what, r.here);
    if (id === 'money') {
      const m = rep.money;
      add(wallet ? 'Wallet' : 'Treasury', fv(m.total));
      if (m.largest) add('Largest token', `${m.largest.symbol}${m.largest.share ? ', ' + fv(m.largest.share) : ''}`);
      add('In stablecoins', fv(m.stablecoins));
    }
    if (id === 'runway') {
      const r = rep.runway;
      add('Stablecoins', fv(r.stablecoins));
      add('Spent a month', fv(r.monthly_spend));
      add('Covers', fv(r.months));
      add('If it happens again', fv(r.if_again));
    }
    if (id === 'days') for (const d of rep.market_days) add(d.date, daysByFall ? MINUS + fv(d.fall) : d.lost?.value != null && /^\$/.test(fv(d.lost)) ? MINUS + fv(d.lost) : fv(d.lost));
    return out;
  }
  /** The change to make, when the core gives one. */
  function change(id: string): string {
    if (!rep) return '';
    if (id === 'signing') return (rep.signing?.change ?? []).join(' ');
    if (id === 'money' && fixShown(rep) && rep.fix.title) return /[.!?]$/.test(rep.fix.title) ? rep.fix.title : rep.fix.title + '.';
    return '';
  }

  // Sharing: the maker's browser shares the check-up as a read-only link, and can stop the sharing.
  let copiedLink = $state(false);
  const link = $derived(cu?.share ? `${location.origin}${cu.share.path}` : '');
  async function shareIt() {
    if (!cu?.id || busy) return;
    busy = 'share';
    said = '';
    try {
      const sh = await share(cu.id);
      if (cu) cu = { ...cu, share: sh };
      stopped = false;
      await navigator.clipboard?.writeText(`${location.origin}${sh.path}`).then(() => (copiedLink = true), () => {});
    } catch (e) {
      said = e instanceof ApiError && e.sentence ? e.sentence : 'Mandate could not share this check-up just now. Try again in a minute.';
    } finally {
      busy = '';
    }
  }
  // Stop sharing waits 10 seconds before it ends the link, so Undo is possible. Leaving the page ends it at once.
  let stopped = $state(false);
  let stopTimer: ReturnType<typeof setTimeout> | undefined;
  let pendingStop: string | null = null;
  async function endShare(id: string) {
    pendingStop = null;
    try {
      await stopSharing(id);
      if (cu?.id === id) cu = { ...cu, share: null };
    } catch (e) {
      stopped = false;
      said = e instanceof ApiError && e.sentence ? e.sentence : 'Mandate could not stop sharing just now. Try again in a minute.';
    }
  }
  function stopIt() {
    if (!cu?.id || busy) return;
    said = '';
    stopped = true;
    copiedLink = false;
    pendingStop = cu.id;
    clearTimeout(stopTimer);
    stopTimer = setTimeout(() => pendingStop && endShare(pendingStop), 10_000);
  }
  function undoStop() {
    clearTimeout(stopTimer);
    pendingStop = null;
    stopped = false;
  }
  $effect(() => {
    const flush = () => pendingStop && endShare(pendingStop);
    addEventListener('pagehide', flush);
    return () => {
      removeEventListener('pagehide', flush);
      clearTimeout(stopTimer);
      flush();
    };
  });
  async function copyLink() {
    await navigator.clipboard?.writeText(link).catch(() => {});
    copiedLink = true;
  }

  async function again() {
    busy = 'all';
    said = '';
    // The check-up on screen stays until a new one starts. A limit never hides a result.
    const had = cu?.status === 'ready' ? cu : null;
    if (!had) ((startErr = null), (cu = null));
    try {
      const r = await startCheckup(address);
      startErr = null;
      if (!had) cu = null;
      keepCheckup(address, r.id);
      watch(r.id, undefined, !!had);
    } catch (e) {
      if (had) said = toErr(e).line + (toErr(e).sub ? ' ' + toErr(e).sub : '');
      else startErr = toErr(e);
    } finally {
      busy = '';
    }
  }
  async function retry(p: string) {
    if (!cu?.id) return;
    busy = p;
    said = '';
    try {
      await retryPart(cu.id, p);
      watch(cu.id);
    } catch (e) {
      said = e instanceof ApiError ? e.sentence : 'Mandate could not check this part again just now. Try again in a minute.';
    } finally {
      busy = '';
    }
  }
</script>

<svelte:head><title>{looksLikeAddress(address) ? `Check-up of ${short(address)} · Mandate` : 'Check-up · Mandate'}</title><meta name="robots" content="noindex, nofollow" /></svelte:head>

{#if err}
  <header class="ph">
    <p class="eyebrow"><a href="/check?all=1">Squads</a> · check-up{#if looksLikeAddress(address)}{' · '}<span class="mono">{short(address)}</span>{/if}</p>
    <h1 class="h1">{err.line}</h1>
    <p class="lede">{err.sub}</p>
    <p class="acts">
      {#if err.kind === 'failed' && looksLikeAddress(address)}<button class="btn go" disabled={!!busy} onclick={again}>Check it again</button>{/if}
      <!-- The day's check-ups are used. No other address can be checked today, so the next step is the Squads page. -->
      {#if err.kind === 'wallet'}<a class="btn go" href="/wallet/{encodeURIComponent(address)}">See this wallet's coins</a>{/if}
      {#if err.kind === 'noteam'}<a class="btn go" href="/wallet/{encodeURIComponent(address)}">See this address's coins</a>{/if}
      <a class="btn" href="/check?all=1">{err.day ? 'Back to Squads' : 'Check another address'}</a>
    </p>
  </header>
  <Foot />
{:else}
  <header class="ph">
    <p class="eyebrow"><a href="/check?all=1">Squads</a> · {rep?.kind_words && rep.kind_words.toLowerCase() !== 'squads' ? `${rep.kind_words} check-up` : 'check-up'} · <span class="mono">{short(squads)}</span>{#if ready && rep}{' · '}read from Solana {rep.as_of_words}{/if}</p>
    {#if ready && rep}
      <h1 class="h1">{head}</h1>
      {#if sub}<p class="lede">{sub}</p>{/if}
    {:else}
      <h1 class="h1">Reading this {cu?.kind === 'wallet' ? 'wallet' : cu?.kind?.startsWith('squads') ? 'Squads' : 'address'} from Solana.</h1>
      <p class="lede">{cu?.step === 'waiting' && cu.step_sentence ? cu.step_sentence : 'It takes about a minute. You can leave and come back to this page.'}</p>
    {/if}
  </header>
  {#if said}<p class="err" role="status">{said}</p>{/if}
  {#if rereading}<p class="note again-now" role="status">Reading it again from Solana… The check-up below stays until the new one is ready.</p>
  {:else if oldDay && !busy && !token}<p class="note old" role="status">This check-up was read on {oldDay}. Check it again to read it today. <button class="btn sm" onclick={again}>Check it again</button></p>{/if}

  <section class="sec first">
    <header><h2 class="h2">The check-up</h2><span class="by">{#if ready}Every number is read from Solana or CoinGecko{:else if now}{now.title}{:else}Reading{/if}</span></header>
    {#each PARTS as P (P.id)}
      {@const p = part(P.id)}
      {#if p}
        {@const kv = numbers(P.id)}
        {@const ch = change(P.id)}
        <div class="part">
          <div><h3>{p.name}</h3><span class="g">{#if p.grade === 'days'}<Mark st="holds" word="Checked" />{:else}<Mark st={gradeSt(p.grade)} word={p.grade_words} />{/if}</span></div>
          <div>
            <p class="say">{text(p)}</p>
            {#if p.id === 'runway'}{#each rep?.runway.one_offs ?? [] as o, i (i)}<p class="oneoff">{tidy(o)}</p>{/each}{/if}
            {#if ch}<p class="fix"><b>What to change.</b> {ch}</p>{/if}
            {#if p.retry && cu?.mine}<p class="again"><button class="btn sm" disabled={!!busy} onclick={() => retry(p.id)}>Check this part again</button></p>{/if}
          </div>
          {#if kv.length}<dl>{#each kv as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>{:else}<span></span>{/if}
        </div>
      {:else}
        <div class="part" aria-busy="true"><div><h3>{P.name}</h3><span class="g mk unknown"><Icon name="clock" />Reading</span></div><p class="muted">Not ready yet.</p><span></span></div>
      {/if}
    {/each}
    <!-- "Who must sign" comes from Solana. The treasury's value comes from CoinGecko prices. -->
    {#if ready}<Credit kind="price" />{/if}
  </section>

  {#if ready && rep && token}
    <section class="sec">
      <header><h2 class="h2">A shared check-up</h2></header>
      <p class="prose shared">Someone shared this check-up with you. It was read from Solana {rep.as_of_words}, and its addresses are shortened. It does not change when the team's Squads changes.</p>
      <p class="btns"><a class="btn go" href="/check">Check a Squads</a></p>
    </section>
  {:else if ready && rep}
    <section class="sec">
      <header><h2 class="h2">{wallet ? 'Its coins' : 'Keep it checked'}</h2></header>
      <div class="keepit">
        <div>
          {#if wallet}
            <p class="prose">This is a wallet, not a Squads. Mandate keeps rules for a Squads only. For a wallet it researches the coins in it and checks each note every day.</p>
          {:else}
            <p class="prose">A member of this Squads can keep the check-up as rules. Mandate then checks them {every(app.mode?.check_minutes)}, and suggests a change when one breaks; a member proposes it in Squads.</p>
            <p class="fixed-line">{FIXED}</p>
          {/if}
        </div>
        <span class="btns">
          {#if !wallet}<a class="btn go" href={`/check/${encodeURIComponent(squads)}/keep`}>Check this {every(app.mode?.check_minutes)}</a>{/if}
          <a class="btn" class:go={wallet} href={wallet ? `/wallet/${encodeURIComponent(rep.address)}` : `/check/${encodeURIComponent(squads)}/coins`}>See its coins</a>
          <button class="btn" disabled={!!busy} onclick={again}>Check it again</button>
        </span>
      </div>
      {#if cu?.can_share ?? cu?.mine}
        <div class="sharing">
          <h3 class="h3">Share</h3>
          {#if cu.share && !stopped}
            <p class="muted">Shared as a read-only link, {cu.share.views === 0 ? 'not opened yet' : `opened ${cu.share.views === 1 ? 'once' : `${cu.share.views} times`}`}. Addresses are shortened on it. <span class="mono lk">{link}</span></p>
            <span class="btns"><button class="btn sm" onclick={copyLink}>{copiedLink ? 'Copied' : 'Copy the link'}</button><button class="btn sm" disabled={!!busy} onclick={stopIt}>Stop sharing</button></span>
          {:else}
            {#if stopped}<p class="muted" role="status">Sharing stopped. The link no longer opens.{#if cu.share} <button class="undo" onclick={undoStop}>Undo</button>{/if}</p>{/if}
            {#if !(stopped && cu.share)}<button class="btn" disabled={!!busy} onclick={shareIt}>{busy === 'share' ? 'Sharing…' : 'Share this check-up'}</button>{/if}
            {#if !stopped}<p class="muted">Makes a read-only link with shortened addresses. You can stop sharing at any time.</p>{/if}
          {/if}
        </div>
      {/if}
      {#if !wallet && app.signedIn}
        {@const s = mySquads.of(squads)}
        <div class="save">
          {#if s}
            <p class="muted">In your Squads{s.name ? ` as ${s.name}` : ''}{s.member ? ', as a member' : ''}. <a href="/check?all=1">See your Squads</a></p>
          {:else if saving}
            <form class="field nm" onsubmit={saveIt}>
              <input bind:this={saveField} bind:value={saveName} maxlength="24" aria-label="A name for this Squads" placeholder="A name, like Treasury" />
              <button class="btn go" disabled={!!busy}>{busy === 'save' ? 'Saving…' : 'Save'}</button>
              <button class="btn" type="button" onclick={() => (saving = false)}>Cancel</button>
            </form>
            {#if saveSaid}<p class="err" role="alert">{saveSaid}</p>{/if}
          {:else}
            <button class="btn" onclick={openSave}>Save to my Squads</button>
          {/if}
        </div>
      {/if}
    </section>
  {/if}
  <Foot />
{/if}

<style>
  .acts { margin-top: 22px; display: flex; gap: 8px; flex-wrap: wrap; }
  .sec.first { margin-top: 28px; }
  .old, .again-now { margin-top: 18px; display: flex; gap: 12px; align-items: center; flex-wrap: wrap; }
  .part { display: grid; grid-template-columns: 220px minmax(0, 1fr) 300px; gap: 32px; padding: 22px 0; border-bottom: 1px solid var(--rule); align-items: start; }
  .part h3 { font: 500 22px/1.2 var(--serif); }
  .part .g { margin-top: 8px; display: block; }
  .part .g.mk { display: flex; }
  .part .say { font: 400 17px/1.55 var(--serif); }
  .part .oneoff { margin-top: 8px; font-size: 14.5px; color: var(--ink-2); }
  .part .fix { font-size: 14px; color: var(--ink-2); margin-top: 8px; }
  .part .fix b { color: var(--ink); }
  .part .again { margin-top: 12px; }
  .part dl { margin: 0; display: grid; grid-template-columns: 1fr auto; gap: 6px 12px; font-size: 14px; }
  .part dt { color: var(--ink-3); }
  .part dd { margin: 0; font-weight: 600; text-align: right; }
  .keepit { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 24px; align-items: center; padding: 20px 0; }
  .keepit .prose { font-size: 17px; }
  .keepit .fixed-line { margin-top: 10px; }
  .btns { display: flex; gap: 8px; flex-wrap: wrap; }
  .save { padding: 0 0 20px; }
  .sharing { padding: 0 0 20px; display: flex; gap: 12px; flex-wrap: wrap; align-items: center; }
  .sharing .lk { display: block; margin-top: 4px; overflow-wrap: anywhere; word-break: break-all; font-size: 13px; }
  .sharing .h3 { flex-basis: 100%; margin: 0; font-size: 15px; font-weight: 600; }
  .sharing p { min-width: 0; max-width: 100%; }
  .sharing .undo { background: none; border: 0; padding: 0 0 0 6px; font: inherit; font-weight: 600; color: var(--ink); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  @media (max-width: 860px) {
    .sharing .btns { flex-direction: column; width: 100%; }
    .sharing .btns .btn, .sharing > .btn { width: 100%; }
  }
  .shared { font-size: 17px; padding: 16px 0 12px; max-width: 70ch; }
  .save .nm { display: flex; gap: 8px; flex-wrap: wrap; max-width: 640px; }
  .save .nm input { flex: 1 1 220px; min-width: 0; }
  @media (max-width: 860px) {
    .part { grid-template-columns: 1fr; gap: 10px; }
    .keepit { grid-template-columns: 1fr; gap: 16px; }
  }
</style>
