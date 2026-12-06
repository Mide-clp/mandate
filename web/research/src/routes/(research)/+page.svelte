<!--
  Research, the first page: the coins of the wallet in view, each opening its full research. Mandate never lists a
  coin nobody brought, so with no wallet in view the page asks for one. Holdings come from Mandate's own reading of
  the wallet (GET /api/wallets/{address}); a coin opens its research when the engine knows it, else its note.
-->
<script lang="ts">
  import { who, shortAddress } from '#lib/mandate/me.svelte';
  import { listSubjects, type Subject } from '#lib/api';

  type Row = { mint: string; symbol: string; name?: string; value_usd?: number | null; share?: number | null; research?: { subject_id?: string | null } | null };
  type Wallet = { judged?: Row[]; listed?: Row[]; skipped?: string | null };

  who.start();
  let data = $state<Wallet | null>(null);
  let failed = $state(false);
  let asked = '';
  let known = $state<Record<string, Subject & { value_word?: string | null }>>({});
  $effect(() => {
    const a = who.view;
    if (!who.known || !a || a === asked) return;
    asked = a; data = null; failed = false;
    fetch(`/api/wallets/${encodeURIComponent(a)}`, { credentials: 'same-origin', headers: { Accept: 'application/json' } })
      .then(async (r) => { if (!r.ok) throw new Error(String(r.status)); data = (await r.json()) as Wallet; })
      .catch(() => { failed = true; });
    listSubjects().then((l) => { known = Object.fromEntries(l.map((x) => [x.id, x])); }).catch(() => undefined);
  });
  // one line a coin, even if the wallet's reading lists a coin twice
  const rows = $derived((data?.judged ?? []).filter((r, i, all) => all.findIndex((x) => x.mint === r.mint) === i));
  const usd = (n: number | null | undefined) => (n == null ? '' : n.toLocaleString('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: n >= 100 ? 0 : 2 }));
  const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const day = (iso: string) => { const d = new Date(iso); return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`; };
  /** The coin's state as its research page says it: its rating and the day, or that it is not researched yet. */
  const stateOf = (r: Row) => {
    const x = r.research?.subject_id ? known[r.research.subject_id] : null;
    if (!x || !x.reports) return { text: 'Not researched yet', quiet: true };
    const at = x.latest_rated_at ? `, ${day(x.latest_rated_at)}` : '';
    const w = x.value_word ? x.value_word.charAt(0).toUpperCase() + x.value_word.slice(1) : 'Researched';
    return { text: `${w}${at}`, quiet: false };
  };
  const href = (r: Row) => (r.research?.subject_id ? `/research/coin/${encodeURIComponent(r.research.subject_id)}` : `/coin/${encodeURIComponent(r.mint)}?w=1`);
  /** The wallet in view is the signed-in person's own. */
  const mine = $derived(!!who.wallet && who.wallet === who.view);
</script>

<main class="page" id="content" tabindex="-1">
  <p class="t-label muted">Research{#if mine}{' · '}your wallet{:else if who.view}{' · '}wallet <span class="addr">{shortAddress(who.view)}</span>{/if}</p>
  {#if !who.known}
    <div aria-busy="true" class="wait"></div>
  {:else if !who.view}
    <h1 class="t-h1">Research is about your coins.</h1>
    <p class="t-body muted lede">Sign in with your wallet, or enter a wallet or a coin in the field above. {who.admin ? "Each coin Mandate researches opens here in full: every researcher's section, the case against, each claim with its source, the thesis with its conditions, the valuation and the review." : 'Each coin opens with its rating, the case for and against it, the source behind every claim and what would change the view.'}</p>
    <p><a class="go" href="/?signin=1">Sign in with your wallet</a></p>
  {:else if failed}
    <h1 class="t-h1">Mandate could not read this wallet just now.</h1>
    <p class="t-body muted lede">Nothing was changed. Try again in a minute.</p>
  {:else if !data}
    <div aria-busy="true" class="wait"></div>
  {:else if rows.length === 0}
    <h1 class="t-h1">{mine ? 'Your wallet' : 'This wallet'} holds no coin Mandate researches.</h1>
    {#if data.skipped}<p class="t-body muted lede">{data.skipped}</p>{/if}
    <p><a class="lnk" href={who.home}>Back to your coins</a></p>
  {:else}
    <h1 class="t-h1">{rows.length === 1 ? `The one coin Mandate researches in ${mine ? 'your' : 'this'} wallet.` : `The ${rows.length} coins Mandate researches in ${mine ? 'your' : 'this'} wallet.`}</h1>
    {#if data.skipped}<p class="t-body muted lede">{data.skipped}</p>{/if}
    <ul class="coins">
      {#each rows as r (r.mint)}
        <li><a href={href(r)}><span class="sy">{r.symbol || shortAddress(r.mint)}</span><span class="nm muted">{r.name ?? ''}</span><span class="st" class:muted={stateOf(r).quiet}>{stateOf(r).text}</span><span class="val">{usd(r.value_usd)}</span><span class="open">{r.research?.subject_id ? 'Open the full research' : 'Open the note'}</span></a></li>
      {/each}
    </ul>
  {/if}
</main>

<style>
  .page { padding: var(--space-page) var(--space-gutter); display: grid; gap: var(--size-3); outline: none; }
  @media (--bp-sm) { .page { padding: var(--space-page) var(--space-gutter-desk); } }
  .addr { text-transform: none; font-family: var(--font-mono); letter-spacing: 0; }
  .lede { max-width: 68ch; }
  .wait { min-height: 40vh; }
  .go { display: inline-flex; align-items: center; height: 44px; padding: 0 18px; border-radius: var(--radius-md, 6px); background: var(--color-accent-9); color: var(--fg-on-solid); font-weight: 600; text-decoration: none; }
  .lnk { color: var(--fg); text-decoration: underline; text-underline-offset: 3px; }
  .coins { list-style: none; margin: var(--size-4) 0 0; padding: 0; border-top: 1px solid var(--border-strong); }
  .coins a { display: grid; grid-template-columns: 96px 1fr 200px 110px 190px; gap: var(--size-4); align-items: baseline; padding: 14px 0; border-bottom: 1px solid var(--border-subtle); color: var(--fg); text-decoration: none; }
  .coins a:hover { background: var(--bg-subtle); }
  .sy { font-weight: 600; }
  .val { text-align: right; font-variant-numeric: lining-nums; }
  .open { text-align: right; text-decoration: underline; text-underline-offset: 3px; }
  @media (width < 640px) { .coins a { grid-template-columns: 1fr auto; } .nm { display: none; } .st { grid-column: 1 / -1; grid-row: 2; } .open { grid-column: 1 / -1; text-align: left; } }
</style>
