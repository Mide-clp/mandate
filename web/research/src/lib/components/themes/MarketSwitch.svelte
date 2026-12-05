<!--
  MarketSwitch: which market's themes the Themes page shows: All, Crypto (coins against BTC) or Stocks (US companies
  against SPY, an ETF the yardstick). A segmented choice: one tab stop, arrow keys move, the current one in ink; each
  carries its count, and a market with proposals waiting says so in its accessible name. The page remembers the choice
  for this viewer.
  Props: value (bindable: 'all' | 'crypto' | 'stocks'), counts ({ crypto, stocks }: themes in each), waiting ({ crypto,
  stocks }: proposals in each), onchange(k).
  Hooks: [data-component="MarketSwitch"], [data-market-choice=<k>][aria-checked].
-->
<script lang="ts" module>
  export type MarketChoice = 'all' | 'crypto' | 'stocks';
</script>

<script lang="ts">
  let { value = $bindable('all'), counts, waiting = { crypto: 0, stocks: 0 }, onchange }: {
    value?: MarketChoice; counts: { crypto: number; stocks: number }; waiting?: { crypto: number; stocks: number }; onchange?: (k: MarketChoice) => void;
  } = $props();
  const uid = $props.id();
  const CHOICES = $derived([
    { k: 'all' as const, label: 'All', n: counts.crypto + counts.stocks, w: waiting.crypto + waiting.stocks },
    { k: 'crypto' as const, label: 'Crypto', n: counts.crypto, w: waiting.crypto },
    { k: 'stocks' as const, label: 'Stocks', n: counts.stocks, w: waiting.stocks },
  ]);
  function pick(k: MarketChoice) { value = k; onchange?.(k); }
  function key(e: KeyboardEvent, i: number) {
    const n = CHOICES.length;
    const j = e.key === 'ArrowRight' ? (i + 1) % n : e.key === 'ArrowLeft' ? (i - 1 + n) % n : -1;
    if (j < 0) return;
    e.preventDefault();
    pick(CHOICES[j].k);
    (document.getElementById(`${uid}-${CHOICES[j].k}`) as HTMLElement | null)?.focus();
  }
  const aria = (c: { label: string; n: number; w: number }) => `${c.label}: ${c.n} ${c.n === 1 ? 'theme' : 'themes'}${c.w ? `, ${c.w} waiting for you` : ''}`;
</script>

<div class="ms" data-component="MarketSwitch">
  <span class="t-label lab" id={`${uid}-l`}>Market</span>
  <div class="seg" role="radiogroup" aria-labelledby={`${uid}-l`}>
    {#each CHOICES as c, i (c.k)}
      <button type="button" role="radio" class="opt" id={`${uid}-${c.k}`} data-market-choice={c.k} aria-checked={value === c.k} aria-label={aria(c)}
        tabindex={value === c.k ? 0 : -1} onclick={() => pick(c.k)} onkeydown={(e) => key(e, i)}>
        <span>{c.label}</span><span class="t-data n" aria-hidden="true">{c.n}</span>{#if c.w}<span class="dot" aria-hidden="true"></span>{/if}
      </button>
    {/each}
  </div>
</div>

<style>
  .ms { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3); }
  .lab { color: var(--fg-muted); }
  .seg { display: inline-flex; padding: 2px; border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); }
  .opt { position: relative; display: inline-flex; align-items: center; gap: 6px; height: var(--size-8); padding: 0 var(--size-3); border: 0; border-radius: var(--radius-pill); background: transparent; color: var(--fg-muted); font: inherit; cursor: pointer; white-space: nowrap; }
  .opt::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: currentColor; opacity: 0; pointer-events: none; }
  @media (hover: hover) { .opt:hover { color: var(--fg); } .opt:hover::after { opacity: var(--layer-hover); } }
  .opt[aria-checked="true"] { background: var(--fg); color: var(--bg-app); }
  .opt:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .dot { width: 6px; height: 6px; border-radius: var(--radius-pill); background: currentColor; }
</style>
