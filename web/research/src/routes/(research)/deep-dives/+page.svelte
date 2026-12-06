<!--
  Deep dives, for everyone: the deep dives on the coins of the wallet in view, newest first, each opening in full.
  The list is read for one wallet (GET /api/research/bundles?wallet=), so a coin nobody brought is never shown.
-->
<script lang="ts">
  import { listBundles, type Bundle } from '#lib/api';
  import { who, shortAddress } from '#lib/mandate/me.svelte';

  who.start();
  let rows = $state<Bundle[] | null>(null);
  let failed = $state(false);
  let asked = '';
  $effect(() => {
    const a = who.view;
    if (!who.known || !a || a === asked) return;
    asked = a; rows = null; failed = false;
    listBundles().then((b) => { rows = b; }).catch(() => { failed = true; });
  });

  const ADDRESS = /^[1-9A-HJ-NP-Za-km-z]{32,44}$|^0x[0-9a-fA-F]{40}$/;
  const coin = (b: Bundle) => (b.subject && !ADDRESS.test(b.subject) ? b.subject : 'Coin');
  const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const two = (n: number) => String(n).padStart(2, '0');
  const when = (iso: string) => { const d = new Date(iso); return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]} ${d.getUTCFullYear()}, ${two(d.getUTCHours())}:${two(d.getUTCMinutes())} UTC`; };
  const ended = (b: Bundle) => (b.status === 'done' ? 'Finished' : b.status === 'failed' ? 'Did not finish' : 'In progress');
  const sorted = $derived((rows ?? []).slice().sort((a, b) => b.started_at.localeCompare(a.started_at)));
</script>

<main class="page" id="content" tabindex="-1">
  <p class="t-label muted">Deep dives{#if who.view}{' · '}wallet <span class="addr">{shortAddress(who.view)}</span>{/if}</p>
  {#if !who.known}
    <div aria-busy="true" class="wait"></div>
  {:else if !who.view}
    <h1 class="t-h1">Deep dives are about your coins.</h1>
    <p class="t-body muted lede">Sign in with your wallet, or enter a wallet in the field above. {who.admin ? "Each deep dive on one of its coins opens here in full: every researcher's section, the case against and each claim with its source." : 'Each deep dive opens with the case for and against the coin and the source behind every claim.'}</p>
    <p><a class="go" href="/?signin=1">Sign in with your wallet</a></p>
  {:else if failed}
    <h1 class="t-h1">Mandate could not load the deep dives just now.</h1>
    <p class="t-body muted lede">Nothing was changed. Try again in a minute.</p>
  {:else if !rows}
    <div aria-busy="true" class="wait"></div>
  {:else if sorted.length === 0}
    <h1 class="t-h1">No deep dive on this wallet's coins yet.</h1>
    <p class="t-body muted lede">A deep dive reads the sources on one coin, argues the case against it and writes a report. When one starts on a coin in this wallet, it is listed here.</p>
    <p><a class="lnk" href="/research">Back to this wallet's coins</a></p>
  {:else}
    <h1 class="t-h1">{sorted.length === 1 ? 'One deep dive on this wallet\'s coins.' : `${sorted.length} deep dives on this wallet's coins.`}</h1>
    <ul class="dives">
      {#each sorted as b (b.id)}
        <li><a href="/research/deep-dive/{encodeURIComponent(b.id)}"><span class="sy">{coin(b)}</span><span class="muted num">{when(b.started_at)}</span><span>{ended(b)}</span><span class="open">Open the deep dive</span></a></li>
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
  .dives { list-style: none; margin: var(--size-4) 0 0; padding: 0; border-top: 1px solid var(--border-strong); }
  .dives a { display: grid; grid-template-columns: 160px 1fr 140px 190px; gap: var(--size-4); align-items: baseline; padding: 14px 0; border-bottom: 1px solid var(--border-subtle); color: var(--fg); text-decoration: none; }
  .dives a:hover { background: var(--bg-subtle); }
  .sy { font-weight: 600; }
  .open { text-align: right; text-decoration: underline; text-underline-offset: 3px; }
  @media (width < 640px) { .dives a { grid-template-columns: 1fr auto; } .open { grid-column: 1 / -1; text-align: left; } }
</style>
