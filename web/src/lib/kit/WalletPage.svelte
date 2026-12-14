<!-- Your coins: the holdings of one wallet, signed in or entered. Mandate reads them from Solana.
     Code filters the holdings before any research. One line says how many have no research and why. -->
<script lang="ts">
  import { untrack } from 'svelte';
  import AnotherAddress from './AnotherAddress.svelte';
  import { notes } from '$lib/notes.svelte';
  notes.ask();
  import Credit from '$lib/research/Credit.svelte';
  import { app } from '$lib/state/app.svelte';
  import { view } from '$lib/state/view.svelte';
  import { ApiError, dayUsed } from '$lib/api';
  import { short, usd, pct } from '$lib/format';
  import { callStage, dd, ddt, markedHead } from '$lib/desk';
  import { getHoldings, getTreasuryCoins, lastVisit, readWords, rememberVisit, type HoldingsPage, type HoldingRow } from '$lib/holdings';
  import Icon from './Icon.svelte';
  import Mark from './Mark.svelte';
  import Foot from './Foot.svelte';
  import YourList from './YourList.svelte';
  import YourPattern from './YourPattern.svelte';
  import AddCoin from './AddCoin.svelte';
  import WhoseLine from './WhoseLine.svelte';
  import Resets from './Resets.svelte';
  import { page } from '$app/state';
  import { getList } from '$lib/list';
  import type { St } from './icons';

  // treasury: the name of the Squads that owns this treasury. The page is then the team's Treasury research.
  // With it, the words say "treasury", and the address does not become the wallet in view.
  // squads: the Squads address of the treasury. With it, each coin shows its tie to a rule or a suggestion.
  let { address, mine = false, treasury = '', squads = '' }: { address: string; mine?: boolean; treasury?: string; squads?: string } = $props();
  const W = $derived(treasury ? 'treasury' : 'wallet');
  /** The core's sentences are about a wallet. For a treasury, they say "treasury". */
  const tw = (t: string | null | undefined) => (!t || !treasury ? (t ?? '') : t.replace(/\b([Tt]his|[Tt]he|[Yy]our) wallet\b/g, (_m, a: string) => `${a.toLowerCase() === 'your' ? (a[0] === 'Y' ? 'This' : 'this') : a} treasury`).replace(/\bwallets\b/g, 'treasuries'));
  let d = $state<HoldingsPage | null>(null);
  let err = $state('');
  // The visitor used all reads for the day. The page says so, with the time they come back.
  let spent = $state(false);
  // The core says that the address is not valid. A read takes more than 3 seconds.
  let notAddress = $state(false);
  let slow = $state(false);
  let slowT: ReturnType<typeof setTimeout> | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;

  function load(a: string, first: boolean) {
    (squads ? getTreasuryCoins(squads) : getHoldings(a, first ? lastVisit(a) : null)).then(
      (r) => {
        if (a !== address) return;
        // The lists can be null. The coin is the key of each row, so no answer can drop a row or stop the page.
        r.judged ??= [];
        r.listed ??= [];
        d = r;
        err = '';
        clearTimeout(slowT);
        if (r.state !== 'unavailable') {
          if (first && !treasury) rememberVisit(a);
          if (!treasury) view.enter(mine ? null : a);
        }
        if (r.writing > 0 || r.state === 'writing') timer = setTimeout(() => load(a, false), 8000);
      },
      (e) => {
        if (a !== address) return;
        spent = dayUsed(e);
        notAddress = e instanceof ApiError && e.status === 400;
        // A wallet that failed to read stays in view. The bar names it, and the menu keeps it as not read yet.
        if (!notAddress && !mine && !treasury) (view.enter(a), view.remember(a, null, null));
        err = e instanceof ApiError && e.sentence ? e.sentence : 'Try again in a minute.';
      }
    );
  }
  $effect(() => {
    const a = address;
    d = null;
    err = '';
    notAddress = false;
    slow = false;
    clearTimeout(slowT);
    slowT = setTimeout(() => (slow = true), 3000);
    load(a, true);
    return () => (clearTimeout(timer), clearTimeout(slowT));
  });

  type Status = { st: St | 'wait'; word: string; icon?: 'clock' | 'pen'; line: string; needs: boolean; look: boolean };
  const REVIEW: Record<string, [St, string]> = { steady: ['holds', 'Steady'], look: ['out', 'Worth a look'], needs_you: ['broken', 'Needs you'] };
  function status(r: HoldingRow, x: HoldingsPage): Status {
    const ns = r.note_state ?? r.state;
    if (r.state !== 'ready' || !r.note) {
      const lim = x.state === 'limit';
      if (ns === 'writing') return { st: 'wait', word: 'Writing the note', icon: 'pen', line: 'About a minute. The facts are ready now.', needs: false, look: false };
      if (ns === 'queued') return { st: 'wait', word: 'Next', icon: 'clock', line: 'The facts are ready now. The note follows.', needs: false, look: false };
      return { st: 'wait', word: 'Facts ready', icon: 'clock', line: lim && !notes.closed ? 'Mandate has written all its notes for today. The facts are ready now.' : 'The facts are ready now.', needs: false, look: false };
    }
    if (r.review && REVIEW[r.review.status]) {
      const [st, word] = REVIEW[r.review.status];
      return { st, word, line: r.review.line, needs: st === 'broken', look: st === 'out' };
    }
    // Before the daily review exists, the status follows the note's conditions.
    if (r.worst === 'broken') return { st: 'broken', word: 'Needs you', line: r.tally, needs: true, look: false };
    if (r.worst === 'out') return { st: 'out', word: 'Worth a look', line: r.tally, needs: false, look: true };
    if (r.worst === 'unknown') return { st: 'unknown', word: 'Could not check', line: r.tally, needs: false, look: false };
    return { st: 'holds', word: 'Steady', line: r.tally, needs: false, look: false };
  }

  const P = $derived(treasury ? 'This treasury' : mine ? 'Your wallet' : 'This wallet');
  // Your list belongs to the signed-in wallet. Thus the tabs show only on that wallet's page.
  const tab = $derived(mine && page.url.searchParams.get('tab') === 'list' ? 'list' : 'hold');
  let listed = $state<number | null>(null);
  $effect(() => { if (mine && listed === null) getList().then((l) => (listed = l.rows.length), () => {}); });
  const rows = $derived.by(() => {
    if (!d) return [];
    const x = d;
    const all = (x.judged ?? []).map((r) => ({ r, s: status(r, x) }));
    const ord = (s: Status) => (s.needs ? 0 : s.look ? 1 : 2);
    // A coin with a broken rule or an open suggestion comes first.
    return all.sort((a, b) => Number(!!b.r.tie) - Number(!!a.r.tie) || ord(a.s) - ord(b.s) || (b.r.value_usd ?? 0) - (a.r.value_usd ?? 0));
  });
  const n = $derived(rows.length);
  const withNote = $derived(rows.filter((x) => x.s.st !== 'wait'));
  const needs = $derived(rows.filter((x) => x.s.needs));
  const look = $derived(rows.filter((x) => x.s.look));
  const writing = $derived(rows.filter((x) => x.s.word === 'Writing the note').length);
  const total = $derived(d?.counts?.total ?? d?.total_of ?? 0);
  /** Every coin with a price: with research, shown, and left out. */
  const priced = $derived(d ? [...d.judged, ...d.listed, ...(d.left_out ?? [])].filter((r) => r.value_usd != null && r.value_usd > 0) : []);
  /** The value of the wallet: the sum of every coin with a price. It is never less than Mandate's total. */
  const worth = $derived(d ? Math.max(d.total_usd ?? 0, priced.reduce((t, r) => t + (r.value_usd ?? 0), 0)) : 0);
  // A checked wallet goes to the top of the switcher's list, with the current words of its page.
  $effect(() => {
    if (d && !mine && !treasury && d.state !== 'unavailable') { const [a, w, n] = [address, priced.length || total === 0 ? worth : null, needs.length]; untrack(() => view.remember(a, w, n)); }
  });
  const shareOf = (v: number | null | undefined) => (v != null && worth > 0 ? v / worth : null);
  /** The coins left out. Coins with enough value for research come first. Then the order is by value. */
  const leftOut = $derived.by(() => {
    const min = d?.rules?.min_value ?? 10;
    const big = (v: number | null) => ((v ?? 0) >= min ? 0 : 1);
    return (d?.left_out ?? []).slice().sort((a, b) => big(a.value_usd) - big(b.value_usd) || (b.value_usd ?? 0) - (a.value_usd ?? 0));
  });
  const minValue = $derived(d?.rules?.min_value ?? 10);
  const loBig = $derived(leftOut.filter((o) => (o.value_usd ?? 0) >= minValue));
  const loRest = $derived(leftOut.filter((o) => (o.value_usd ?? 0) < minValue));
  let loOpen = $state(false);
  /** Every coin in the wallet is left out. The list is then the page, so it is open, and the count sentence shows once. */
  const allLeft = $derived(!!d && !rows.length && !d.listed.length && !!d.left_out?.length);
  let loAll = $state(false);
  const loShown = $derived(loBig.length && !loAll ? loBig : leftOut);
  /** A row's reason, with only its own figures. The thresholds show once, above the list. */
  const own = (t: string) => t.replace(/, under \$?[\d,]+/g, '').replace(/; /g, ', ');
  const canAnyway = (o: { anyway: boolean }) => o.anyway;
  const whole = (v: number) => '$' + v.toLocaleString('en-US');
  const coins = (k: number) => (k === 1 ? '1 coin' : `${k} coins`);
  const name = (r: { symbol: string; mint: string }) => r.symbol || short(r.mint);

  const head = $derived.by(() => {
    if (!d) return '';
    if (!withNote.length) {
      const w = n === 1 ? `${P} holds 1 coin worth researching.` : `${P} holds ${n} coins worth researching.`;
      return `${w} ${writing ? (n === 1 ? 'Mandate is writing its note.' : 'Mandate is writing their notes.') : n === 1 ? 'Mandate has no note on it yet.' : 'Mandate has no note on them yet.'}`;
    }
    if (withNote.length < n) return `${P} holds ${coins(n)} worth researching. ${withNote.length === 1 ? 'One note is ready.' : `${withNote.length} notes are ready.`}`;
    if (needs.length) {
      const other = n - needs.length;
      const lead = needs.length === 1 ? `${name(needs[0].r)} needs you.` : `${needs.length} coins need you.`;
      return other ? `${lead} The other ${other === 1 ? 'coin is' : `${other} coins are`} steady or worth a look.` : lead;
    }
    if (look.length) return look.length === 1 ? `${name(look[0].r)} is worth a look. Nothing needs you.` : `${look.length} coins are worth a look. Nothing needs you.`;
    return n === 1 ? 'The one researched coin is steady.' : `All ${n} researched coins are steady.`;
  });
  const sub = $derived.by(() => {
    if (!d || withNote.length === n) return '';
    // While Mandate writes no new notes, its sentence replaces any invitation or wait.
    if (notes.closed && !writing) return `The facts on each coin are ready now. ${notes.closed}`;
    if (d.state === 'limit') return 'Mandate has written all the notes it writes in a day. New notes start again after midnight UTC. The facts on every coin are ready now.';
    if (writing) return 'A note takes about a minute a coin, largest holding first. The facts on each coin are ready now.';
    // The wallet's own line, such as the day's limit, replaces the invitation to open a coin.
    if (d.sub?.trim()) return `The facts on each coin are ready now. ${d.sub.trim()}`;
    // A signed-in wallet starts a note from the coin's page. Signed out, a coin opens and starts nothing.
    return app.signedIn ? 'The facts on each coin are ready now. Open a coin to have its note written.' : 'The facts on each coin are ready now. Sign in, then open a coin to have its note written.';
  });
  const top2 = $derived.by(() => {
    if (!d) return null;
    const all = priced.slice().sort((a, b) => (b.value_usd ?? 0) - (a.value_usd ?? 0));
    if (all.length < 2 || worth <= 0) return null;
    return { share: ((all[0].value_usd ?? 0) + (all[1].value_usd ?? 0)) / worth, names: `${name(all[0])} and ${name(all[1])} together` };
  });
  const skip = $derived.by(() => {
    const s = d?.skipped ?? '';
    const i = s.indexOf('. ');
    return i < 0 ? [s, ''] : [s.slice(0, i + 1), s.slice(i + 1)];
  });
  const eyebrowAt = $derived(d?.read_at ? ` · ${readWords(d.read_at)}` : '');
</script>

<svelte:head>{#if !treasury}<title>{mine ? 'Your coins' : `Wallet ${short(address)}`} · Mandate</title>{/if}</svelte:head>

{#snippet readAt()}{eyebrowAt}{/snippet}
{#snippet readNote()}{#if d?.read_note}
  <!-- With resets_at, the time it reads again shows in the visitor's own time, UTC on hover. -->
  {@const parts = d.resets_at ? d.read_note.split(/after \d{2}:\d{2} UTC/) : [d.read_note]}
  <p class="rnote" role="status">{#if parts.length === 2}{parts[0]}after <Resets at={d.resets_at} />{parts[1]}{:else}{d.read_note}{/if}</p>
{/if}{/snippet}
{#snippet eyebrow()}{#if treasury}<p class="eyebrow">Treasury research · <span class="mono">{short(address)}</span>{eyebrowAt}</p>{@render readNote()}{/if}{/snippet}
{#snippet whose()}{#if !treasury}<WhoseLine {address} naming after={readAt} />{@render readNote()}{/if}{/snippet}
{#snippet other()}{#if !treasury}<p class="act"><AnotherAddress /></p>{/if}{/snippet}
{#snippet tabs(x: HoldingsPage)}
  {#if mine}<nav class="tabs2" aria-label="Your coins"><a href="/" aria-current={tab === 'hold' ? 'page' : undefined}>Holdings {x.judged.length + x.listed.length}</a><a href="/?tab=list" aria-current={tab === 'list' ? 'page' : undefined}>Your list{listed === null ? '' : ` ${listed}`}</a></nav>
    {#if tab === 'hold'}<section class="addsec" aria-labelledby="addh"><h2 class="h2" id="addh">Add a coin</h2><p class="faint">A coin you do not hold goes on Your list, and Mandate researches it like the coins you hold.</p><AddCoin onadded={(l) => (listed = l.rows.length)} /></section>{/if}
  {/if}
{/snippet}
{#snippet skipped(x: HoldingsPage)}
  {#if x.skipped && !allLeft}
    <section class="skip1" aria-label="What Mandate does not research here">
      <p><b>{tw(skip[0])}</b>{tw(skip[1])}</p>
    </section>
  {/if}
{/snippet}
{#snippet holdings(d: HoldingsPage)}
  <!-- Every coin that Mandate shows for this wallet: coins with research first, then coins without.
       It draws when there is a row of either kind. Thus the page shows every coin in the answer. -->
  {#if rows.length || d.listed.length}
  <section class="sec">
    <header><h2 class="h2">Holdings</h2><span class="by">{withNote.length ? 'What needs you comes first, then the largest' : 'Largest first'}</span></header>
    <div class="rows hold">
      {#each rows as { r, s } (r.mint)}
        <a href="/coin/{encodeURIComponent(r.mint)}{r.note ? '' : '?w=1'}" class:needs={s.needs} class:tied={!!r.tie}>
          <span class="sy"><b>{name(r)}</b>{#if r.name && r.name !== name(r)}<span>{r.name}</span>{/if}</span>
          <span class="val"><b>{r.value_usd != null ? usd(r.value_usd) : 'No price'}</b> {#if shareOf(r.value_usd) != null}<small>{pct(shareOf(r.value_usd))}</small><span class="sharebar"><i style="width:{Math.min(100, (shareOf(r.value_usd) ?? 0) * 100)}%"></i></span>{/if}</span>
          <span>{#if s.st === 'wait'}<span class="mk unknown"><Icon name={s.icon ?? 'clock'} />{s.word}</span>{:else}<Mark st={s.st} word={s.word} />{/if}{#if r.note?.call}{@const k = r.note.call}{@const stage = callStage(k)}<small class="faint call">{stage === 'marked' && k.marked ? `Call m${markedHead(k.marked).slice(1)}` : stage === 'due' ? `The call's week ended on ${dd(k.due_at)}` : k.said_words}</small>{/if}</span>
          <span class="rv" class:plain={s.st === 'wait' && !r.tie}>{#if r.tie}<b class="tie">{r.tie.line}</b>{:else}{s.line}{/if}</span>
          <span class="go">Open {name(r)}<Icon name="right" /></span>
        </a>
      {/each}
      {#each d.listed as r (r.mint)}
        <div>
          <span class="sy"><b>{name(r)}</b>{#if r.name && r.name !== name(r)}<span>{r.name}</span>{/if}</span>
          <span class="val"><b>{r.value_usd != null ? usd(r.value_usd) : 'No price'}</b> {#if shareOf(r.value_usd) != null}<small>{pct(shareOf(r.value_usd))}</small><span class="sharebar"><i style="width:{Math.min(100, (shareOf(r.value_usd) ?? 0) * 100)}%"></i></span>{/if}</span>
          <span class="faint">Not researched</span><span class="rv">{r.why_not}</span><span></span>
        </div>
      {/each}
    </div>
    <p class="note">Mandate reads this {W} from Solana once a day. It only writes down and checks. It never trades.</p>
    <!-- The holdings come from Solana. Their prices and values come from CoinGecko. -->
    <Credit kind="price" />
  </section>
  {/if}
{/snippet}
{#snippet leftout(x: HoldingsPage)}
  {#if x.left_out?.length}
    <section class="sec lo" aria-labelledby="lo-h">
      <header><h2 class="h2" id="lo-h">Left out</h2><span class="by">{loBig.length ? `Worth ${whole(minValue)} or more first` : 'Largest first'}</span></header>
      <!-- With no coin above, the coins left out are all the wallet's coins. The list is open, so every coin shows. -->
      {#if !loOpen && (rows.length || x.listed.length)}
        <p class="more1"><button class="lk green" aria-expanded="false" onclick={() => (loOpen = true)}>See the {x.left_out.length} left out, with each coin's value and reason</button></p>
      {:else}
        {#if x.rules && x.left_out.some((o) => o.rule === 'market')}<p class="rules">A live market means at least {x.rules.min_trades_24h} trades in 24 hours and at least {whole(x.rules.min_pool_usd)} in its pools.</p>{/if}
        <div class="lorows" role="table" aria-label="Coins left out">
          <div class="lohead" role="row"><span role="columnheader">Coin</span><span class="num" role="columnheader">Value held</span><span role="columnheader">Why it is left out</span><span></span></div>
          {#each loShown as o (o.mint)}
            <div role="row">
              <span class="nm" role="cell">{#if o.symbol}<b>{o.symbol}</b>{#if o.name && o.name !== o.symbol}{' '}<span class="faint">{o.name}</span>{/if}{:else}<span class="mono">{short(o.mint)}</span>{/if}</span>
              <span class="num" role="cell">{o.value_usd == null ? 'No price' : o.value_usd > 0 && o.value_usd < 0.01 ? 'Under $0.01' : usd(o.value_usd)}</span>
              <span class="why" role="cell">{own(o.detail)}</span>
              <span class="do" role="cell">{#if canAnyway(o)}{#if app.signedIn}<a href="/coin/{encodeURIComponent(o.mint)}?w=1&anyway=1">Research it anyway</a>{:else}<button class="lk" onclick={() => app.openSignIn()}>Sign in to research it</button>{/if}{:else if o.rule === 'value'}<a href="/coin/{encodeURIComponent(o.mint)}">Open {o.symbol || 'the coin'}</a>{/if}</span>
            </div>
          {/each}
        </div>
        {#if loBig.length && loRest.length && !loAll}
          <p class="more1"><button class="lk green" onclick={() => (loAll = true)}>Show the other {loRest.length}, worth under {whole(minValue)} or with no price</button></p>
        {/if}
        {#if x.rules}<p class="rules">A coin is researched when the {W} holds at least {whole(x.rules.min_value)} of it, it has a live market on CoinGecko, and it is still listed. The same rules apply to every wallet and treasury.</p>{/if}
        <!-- With no coin above, this list shows the values. Thus it also shows their credit. -->
        {#if allLeft}<Credit kind="price" />{/if}
      {/if}
    </section>
  {/if}
{/snippet}

{#if notAddress}
  <header class="ph"><p class="eyebrow">Wallet</p><h1 class="h1">This is not a Solana address.</h1><p class="lede">A Solana address is 32 to 44 letters and numbers. Check that all of it was copied.</p>{@render other()}</header><Foot />
{:else if err || d?.state === 'unavailable'}
  {@render whose()}<header class="ph">{@render eyebrow()}<h1 class="h1">{spent ? `You've reached today's limit for lookups.` : `Mandate could not read this ${W} just now.`}</h1>{#if spent}<p class="lede">More lookups at <Resets />. {app.signedIn ? 'Your list and the pages already open still work.' : 'The pages already open still work.'}</p>{#if mine}<YourList onchange={(k) => (listed = k)} />{:else if app.signedIn}<p class="act two"><a class="btn go" href="/?tab=list">Open your list</a></p>{:else}<p class="act two"><button class="btn go" onclick={() => app.openSignIn()}>Sign in to look up more coins today</button></p>{/if}{:else}<p class="lede">{err || 'Mandate could not reach Solana for its coins. Try again in a minute.'}</p><p class="act two"><button class="btn go" onclick={() => { err = ''; d = null; load(address, true); }}>Try again</button>{#if !treasury}<AnotherAddress />{/if}</p>{/if}</header><Foot />
{:else if !d}
  {@render whose()}<header class="ph" aria-busy="true">{@render eyebrow()}<h1 class="h1"><span class="skel h" aria-hidden="true"></span><span class="vh">Opening this {W}</span></h1><p class="lede say" role="status">{slow ? `Reading this ${W} from Solana…` : ''}</p></header>
  <div class="skrows" aria-hidden="true">{#each [0, 1, 2, 3] as i (i)}<div><span class="skel" style="width:{[18, 24, 15, 21][i]}%"></span><span class="skel" style="width:{[42, 35, 48, 30][i]}%"></span></div>{/each}</div>
{:else if d.state === 'empty' && !d.left_out?.length && !d.listed.length && !n}
  {@render whose()}<header class="ph">{@render eyebrow()}<h1 class="h1">Mandate found no coins in this {W}.</h1><p class="lede">{treasury ? 'The treasury holds no coins right now.' : 'The address is a real wallet on Solana, and it holds no coins right now.'}</p>{@render other()}</header>{#if mine}{@render tabs(d)}{#if tab === 'list'}<YourList onchange={(k) => (listed = k)} />{:else if app.signedIn}<YourPattern {address} />{/if}{/if}<Foot />
{:else if !n}
  {@render whose()}<header class="ph">{@render eyebrow()}<h1 class="h1">Nothing in this {W} meets Mandate's rules for research.</h1><p class="lede">{allLeft ? 'Each coin here is left out for the reason shown below. ' : ''}You can still open any coin by its name or address.</p>{@render other()}</header>
  {@render tabs(d)}
  {#if tab === 'list'}<YourList onchange={(k) => (listed = k)} />{:else}
  {@render skipped(d)}
  {#if mine && app.signedIn}<YourPattern {address} />{/if}
  {@render holdings(d)}
  {@render leftout(d)}
  {/if}
  <Foot />
{:else}
  {@render whose()}<header class="ph">{@render eyebrow()}<h1 class="h1">{tw(head)}</h1>{#if sub}<p class="lede">{tw(sub)}</p>{/if}</header>
  <div class="kpis" style="--n:{top2 ? 3 : 2}">
    <div><span class="lab">In {treasury ? 'the treasury' : 'this wallet'}</span><p class="v">{worth > 0 ? usd(worth) : 'No price'}</p><p class="s">{priced.length < total ? `${coins(total)}, ${priced.length} with a price from CoinGecko` : `${coins(total)}, with prices from CoinGecko`}</p></div>
    <div>
      <span class="lab">Researched</span>
      <p class="v">{n} of {total} {#if withNote.length || writing}<small>· {withNote.length === n ? `${needs.length} ${needs.length === 1 ? 'needs' : 'need'} you, ${look.length} worth a look` : `${withNote.length} ${withNote.length === 1 ? 'note' : 'notes'} ready${writing ? `, ${writing} being written` : ''}`}</small>{/if}</p>
      {#if d.book_review?.at}<p class="s">Daily review written {ddt(d.book_review.at)}</p>{/if}
    </div>
    {#if top2}<div><span class="lab">Largest two</span><p class="v">{pct(top2.share)}</p><p class="s">{top2.names}</p></div>{/if}
  </div>
  {@render tabs(d)}
  {#if tab === 'list'}<YourList onchange={(k) => (listed = k)} />{:else}
  {@render skipped(d)}
  {#if d.book_review?.text}
    <section class="sec tight">
      <header><h2 class="h2">The whole {W}, read once a day</h2><span class="by">{ddt(d.book_review.at)}</span></header>
      <p class="prose">{d.book_review.text}</p>
      <p class="note">Drawn from the notes below and how much of the {W} each coin is. It names what to look at first. It never says buy or sell.</p>
    </section>
  {/if}
  {#if mine && app.signedIn}<YourPattern {address} />{/if}
  {@render holdings(d)}
  {@render leftout(d)}
  {/if}
  {#if !mine && !app.signedIn && !treasury}
    <div class="keepit"><span>Sign in with this wallet and it opens here each time, with what changed since your last visit and your list of coins.</span><button class="btn" onclick={() => app.openSignIn()}>Sign in with your wallet</button></div>
  {/if}
  <Foot />
{/if}

<style>
  .act { margin-top: 20px; }
  .sec.tight { margin-top: 28px; }
  .prose { padding: 18px 0 4px; }
  .hold > a, .hold > div { grid-template-columns: 150px 150px 170px minmax(0, 1fr) auto; align-items: start; }
  .hold > div { display: grid; gap: 16px; padding: 14px 0; border-bottom: 1px solid var(--rule); color: var(--ink-2); }
  .hold > a.tied { background: var(--red-wash); margin: 0 -12px; padding-left: 12px; padding-right: 12px; }
  .hold .tie { font-weight: 600; color: var(--ink); }
  .hold .sy { min-height: 46px; }
  .hold .sy b { font-weight: 700; display: block; overflow-wrap: anywhere; }
  .hold .sy span { color: var(--ink-3); font-size: 13px; }
  .hold .val b { font-weight: 600; }
  .hold .val small { color: var(--ink-3); font-size: 13px; }
  .hold .call { display: block; font-size: 13px; margin-top: 3px; }
  .hold .rv { font: 400 16px/1.5 var(--serif); }
  .hold > div .rv, .hold .rv.plain { font: 400 14.5px/1.5 var(--sans); color: var(--ink-2); }
  .hold a.needs { background: var(--red-wash); box-shadow: -12px 0 0 var(--red-wash), 12px 0 0 var(--red-wash); }
  /* The skipped line: one sentence, then its list. */
  .skip1 { padding: 16px 0; border-bottom: 1px solid var(--rule); }
  .skip1 > p { font-size: 15.5px; max-width: 96ch; }
  .skip1 > p b { font-weight: 600; }
  .hold .go { display: inline-flex; align-items: center; gap: 6px; color: var(--ink); font-weight: 600; white-space: nowrap; }
  .lk { background: none; border: 0; padding: 0; font: inherit; color: var(--ink-2); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; text-align: left; }
  .lk.green { color: var(--green); font-weight: 600; font-size: 14.5px; text-decoration: none; }
  .lk.green:hover { text-decoration: underline; }
  .lo .more1 { padding: 14px 0 0; }
  .lo .rules { margin: 14px 0 0; font-size: 14px; color: var(--ink-2); max-width: 86ch; }
  .lorows { margin-top: 10px; }
  .lorows > div { display: grid; grid-template-columns: 220px 110px minmax(0, 1fr) auto; gap: 6px 24px; align-items: baseline; padding: 12px 0; border-bottom: 1px solid var(--rule); }
  .lorows .lohead { font: 500 12.5px var(--sans); color: var(--ink-3); padding: 10px 0 8px; border-bottom-color: var(--rule-2); }
  .lorows .num { text-align: right; }
  .lorows .nm { overflow-wrap: anywhere; }
  .lorows .why { color: var(--ink-2); }
  .lorows .do { text-align: right; white-space: nowrap; }
  .keepit { display: flex; gap: 16px; align-items: center; flex-wrap: wrap; margin-top: 20px; padding: 14px 0; border-top: 1px solid var(--rule); border-bottom: 1px solid var(--rule); }
  .keepit span { flex: 1 1 320px; color: var(--ink-2); font-size: 15px; }
  @media (max-width: 860px) {
    .hold > a, .hold > div { grid-template-columns: 1fr 1fr; gap: 6px 12px; }
    .hold .rv, .hold .go { grid-column: 1 / -1; }
    .hold a.needs { box-shadow: -20px 0 0 var(--red-wash), 20px 0 0 var(--red-wash); }
    .lorows .lohead { display: none; }
    .lorows > div { grid-template-columns: minmax(0, 1fr) auto; }
    .lorows .why, .lorows .do { grid-column: 1 / -1; text-align: left; }
    .lorows .do:empty { display: none; }
  }
  .say { min-height: 1.5em; }
  .act.two { display: flex; gap: 10px; flex-wrap: wrap; }
  .addsec { margin: 8px 0 28px; }
  .addsec .faint { margin-top: 8px; color: var(--ink-2); }
  .rnote { margin: 6px 0 0; font-size: 14px; color: var(--ink-2); max-width: 72ch; }
</style>
