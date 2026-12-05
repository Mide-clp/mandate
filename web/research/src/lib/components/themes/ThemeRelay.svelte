<!--
  ThemeRelay: who leads a theme and who is catching up, as a relay: the leader's tag, a tether, and the catch-up coins'
  tags at its far end. While the theme is live (proposed, active) ink dots travel the tether from the leader towards the
  coins catching up, the way the move is expected to pass along; when the theme weakens or dies the dots stop where
  they are and the tether turns dashed. No catch-up coin yet: the leader stands alone with "nobody catching up yet".
  The move against the theme's benchmark (BTC for coins, SPY for stocks) sits on each tag, so nothing depends on colour.
  Reduced motion: the dots sit still.
  Props: leader ({ symbol, rel_btc_30d: the move against the benchmark }), catching ({ symbol }[]), live (the dots
  travel), compact (a list row: at most three catch-up tags, then "+2").
  Hooks: [data-component="ThemeRelay"][data-live], [data-relay-leader], [data-relay-coin].
-->
<script lang="ts">
  import { pct } from '#lib/screens/themes/api';
  let { leader, catching = [], live = true, compact = false }: {
    leader: { symbol: string; rel_btc_30d?: number | null } | null; catching?: { symbol: string; rel_btc_30d?: number | null }[]; live?: boolean; compact?: boolean;
  } = $props();
  const shown = $derived(compact ? catching.slice(0, 3) : catching);
  const more = $derived(catching.length - shown.length);
  const sentence = $derived(!leader ? 'No leader yet.' : catching.length
    ? `${leader.symbol} leads; ${catching.map((c) => c.symbol).join(', ')} ${catching.length === 1 ? 'is' : 'are'} catching up.`
    : `${leader.symbol} leads; nobody catching up yet.`);
</script>

{#if leader}
  <div class="relay" class:compact data-component="ThemeRelay" data-live={live && catching.length ? '' : undefined} role="group" aria-label={sentence}>
    <span class="tag lead" data-relay-leader aria-hidden="true">
      <b class="t-data">{leader.symbol}</b>{#if leader.rel_btc_30d !== undefined && leader.rel_btc_30d !== null}<span class="t-data mv">{pct(leader.rel_btc_30d)}</span>{/if}
    </span>
    {#if catching.length}
      <span class="tether" aria-hidden="true">
        <span class="track"></span>
        {#each [0, 1, 2] as k (k)}<span class="run" style:--k={k}><i></i></span>{/each}
        <span class="head"></span>
      </span>
      <span class="coins" aria-hidden="true">
        {#each shown as c (c.symbol)}
          <span class="tag" data-relay-coin={c.symbol}><b class="t-data">{c.symbol}</b>{#if !compact && c.rel_btc_30d !== undefined && c.rel_btc_30d !== null}<span class="t-data mv">{pct(c.rel_btc_30d)}</span>{/if}</span>
        {/each}
        {#if more > 0}<span class="t-caption more">+{more}</span>{/if}
      </span>
    {:else}
      <span class="t-caption alone" aria-hidden="true">nobody catching up yet</span>
    {/if}
  </div>
{/if}

<style>
  .relay { display: flex; align-items: center; gap: var(--size-2); min-width: 0; }
  .tag { display: inline-flex; align-items: baseline; gap: 6px; height: 24px; padding: 0 var(--size-2); border-radius: var(--radius-pill); align-items: center; white-space: nowrap; box-shadow: inset 0 0 0 1px var(--border); background: var(--bg-app); }
  .tag b { font-weight: 500; }
  .lead { background: var(--fg); color: var(--bg-app); box-shadow: none; }
  .mv { color: inherit; opacity: 0.8; }
  .tether { position: relative; flex: 1 1 48px; min-width: 40px; max-width: 160px; height: 8px; overflow: hidden; }
  .compact .tether { flex-basis: 32px; max-width: 72px; }
  .track { position: absolute; left: 0; right: 6px; top: 3px; height: 2px; background: var(--border-strong); }
  .head { position: absolute; right: 0; top: 0; width: 0; height: 0; border-top: 4px solid transparent; border-bottom: 4px solid transparent; border-left: 6px solid var(--border-strong); }
  .run { position: absolute; inset: 0 6px 0 0; }
  .run i { position: absolute; left: 0; top: 1px; width: 6px; height: 6px; border-radius: var(--radius-pill); background: var(--fg); opacity: 0; }
  .relay:not([data-live]) .track { background: transparent; border-top: 2px dashed var(--border); }
  .coins { display: inline-flex; flex-wrap: wrap; gap: var(--size-1); min-width: 0; }
  .more, .alone { color: var(--fg-muted); white-space: nowrap; }
  @media (prefers-reduced-motion: no-preference) {
    .relay[data-live] .run { animation: thm-run 3200ms calc(var(--k) * -1066ms) linear infinite; }
    .relay[data-live] .run i { animation: thm-relay 3200ms calc(var(--k) * -1066ms) linear infinite; }
  }
  @keyframes -global-thm-run { from { translate: 0 0; } to { translate: calc(100% - 6px) 0; } }
  @keyframes -global-thm-relay { 0% { opacity: 0; } 15% { opacity: 1; } 80% { opacity: 1; } 100% { opacity: 0; } }
</style>
