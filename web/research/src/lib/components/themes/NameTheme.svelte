<!--
  NameTheme: you name a theme yourself ("privacy: ZEC, NEAR", or for stocks "nuclear: CCJ, OKLO"). First what it is made
  of, Coins or Stocks (a segmented choice, arrow keys move); then two fields under the editorial rule: the theme's name
  and the coins or US tickers that start it, separated by commas. A theme you type skips the detector's evidence and is
  marked Yours; it is adopted at once and its thesis is written once its members' prices are in. A stock theme is
  measured against SPY, and its members must be companies listed on Nasdaq, NYSE or NYSE American (an ETF or a fund is
  refused). Sending checks both fields first and says which is missing; the core's refusal (a coin or ticker it cannot
  match) prints under the fields in its own words, and the fields keep what you typed.
  Props: onsubmit ({ name, coins, market }) returning a promise (a rejection's message is shown), pending, market
  (bindable, 'crypto' by default).
  Hooks: [data-component="NameTheme"][data-market], [data-name-market=<k>], [data-field="name"|"coins"], [data-form-error].
-->
<script lang="ts">
  import Button from '../Button.svelte';
  import { splitCoins, type Market } from '#lib/screens/themes/api';
  let { onsubmit, pending = false, name = $bindable(''), coins = $bindable(''), market = $bindable('crypto') }: {
    onsubmit: (v: { name: string; coins: string[]; market: Market }) => Promise<unknown>; pending?: boolean; name?: string; coins?: string; market?: Market;
  } = $props();
  const uid = $props.id();
  const MARKETS: { k: Market; label: string }[] = [{ k: 'crypto', label: 'Coins' }, { k: 'stocks', label: 'Stocks' }];
  const stocks = $derived(market === 'stocks');
  let error = $state<string | null>(null);
  let missing = $state<'name' | 'coins' | null>(null);
  async function send() {
    const list = splitCoins(coins);
    if (!name.trim()) { missing = 'name'; error = stocks ? 'Give the theme a name, for example Nuclear power.' : 'Give the theme a name, for example Privacy.'; return; }
    if (!list.length) { missing = 'coins'; error = stocks ? 'Name at least one US listed stock that starts it, for example CCJ, OKLO.' : 'Name at least one coin that starts it, for example zcash, near.'; return; }
    missing = null; error = null;
    try { await onsubmit({ name: name.trim(), coins: list, market }); name = ''; coins = ''; } catch (e) { error = (e as Error).message; }
  }
  function pick(k: Market) { market = k; error = null; missing = null; }
  function key(e: KeyboardEvent, i: number) {
    const j = e.key === 'ArrowRight' ? (i + 1) % MARKETS.length : e.key === 'ArrowLeft' ? (i - 1 + MARKETS.length) % MARKETS.length : -1;
    if (j < 0) return;
    e.preventDefault();
    pick(MARKETS[j].k);
    (document.getElementById(`${uid}-m-${MARKETS[j].k}`) as HTMLElement | null)?.focus();
  }
</script>

<form class="nt" data-component="NameTheme" data-market={market} onsubmit={(e) => { e.preventDefault(); void send(); }} novalidate>
  <div class="mk">
    <span class="t-label lab" id={`${uid}-m`}>Made of</span>
    <div class="seg" role="radiogroup" aria-labelledby={`${uid}-m`}>
      {#each MARKETS as m, i (m.k)}
        <button type="button" role="radio" class="opt" id={`${uid}-m-${m.k}`} data-name-market={m.k} aria-checked={market === m.k} tabindex={market === m.k ? 0 : -1}
          onclick={() => pick(m.k)} onkeydown={(e) => key(e, i)}>{m.label}</button>
      {/each}
    </div>
  </div>
  <div class="f" data-field="name">
    <label class="t-label lab" for={`${uid}-n`}>Theme</label>
    <input id={`${uid}-n`} class="in" placeholder={stocks ? 'for example Nuclear power' : 'for example Privacy'} autocomplete="off" bind:value={name} aria-invalid={missing === 'name'} aria-describedby={error ? `${uid}-e` : undefined} />
  </div>
  <div class="f" data-field="coins">
    <label class="t-label lab" for={`${uid}-c`}>{stocks ? 'Stocks that start it' : 'Coins that start it'}</label>
    <input id={`${uid}-c`} class="in t-data" placeholder={stocks ? 'CCJ, OKLO' : 'zcash, near'} autocomplete="off" spellcheck="false" bind:value={coins} aria-invalid={missing === 'coins'} aria-describedby={error ? `${uid}-e` : `${uid}-h`} />
  </div>
  <div class="acts">
    <Button type="submit" variant="primary" size="sm" glyph="plus" {pending} pendingLabel="Adding...">Add theme</Button>
    <span class="t-caption hint" id={`${uid}-h`}>{stocks ? 'Yours skips the detector\'s evidence; it is adopted at once and measured against SPY. Companies only, no ETFs.' : 'Yours skips the detector\'s evidence; it is adopted at once.'}</span>
  </div>
  {#if error}<p class="t-secondary err" id={`${uid}-e`} role="alert" data-form-error>{error}</p>{/if}
</form>

<style>
  .nt { display: grid; gap: var(--size-4); }
  .f { display: grid; gap: var(--size-1); }
  .lab { color: var(--fg-muted); }
  .mk { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3); }
  .seg { display: inline-flex; padding: 2px; border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); }
  .opt { position: relative; height: var(--size-8); padding: 0 var(--size-3); border: 0; border-radius: var(--radius-pill); background: transparent; color: var(--fg-muted); font: inherit; cursor: pointer; white-space: nowrap; }
  .opt::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: currentColor; opacity: 0; pointer-events: none; }
  @media (hover: hover) { .opt:hover { color: var(--fg); } .opt:hover::after { opacity: var(--layer-hover); } }
  .opt[aria-checked="true"] { background: var(--fg); color: var(--bg-app); }
  .opt:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .in { width: 100%; padding: var(--size-2) 0; border: 0; border-bottom: 2px solid var(--fg); border-radius: 0; background: transparent; color: var(--fg); font: inherit; outline: none; }
  .in::placeholder { color: var(--fg-muted); }
  .in[aria-invalid="true"] { border-bottom-color: var(--fg-danger); }
  .in:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3); }
  .hint { color: var(--fg-muted); }
  .err { margin: 0; color: var(--fg-danger-strong); }
</style>
