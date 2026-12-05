<!--
  BasketSpark: a theme's 90 days in one line, word sized, for the Themes list (component-sparkline geometry). The basket
  is the theme's members equal weighted over its benchmark (BTC for coins, SPY for stocks), indexed to 100 on the first
  day, so the dashed rule at 100 is "level with" the benchmark: above it the theme beat it, below it lost. The latest point is the dot. Draw (component-signature-motion): the
  line inks in from the left once per theme per session, the dot lands as it arrives; later mounts, reduced motion and
  keyboard arrival show it formed. Fewer than 2 points renders the caption instead.
  Props: values (indexed to 100, oldest first), key (the theme id for the draw-once memory), tone (the status tone the
  line takes: ok, warn, danger, quiet), first (caption for no data), bench (BTC or SPY, default BTC).
  Hooks: [data-component="BasketSpark"][data-drawn][data-tone].
-->
<script lang="ts" module>
  // Bookkeeping only, never rendered.
  // eslint-disable-next-line svelte/prefer-svelte-reactivity
  const drawn = new Set<string>();
</script>

<script lang="ts">
  import { onMount } from 'svelte';
  import { motion } from '#lib/motion.svelte';
  let { values, key, tone = 'quiet', first = 'no history yet', bench = 'BTC' }: { values: number[]; key: string; tone?: 'ok' | 'warn' | 'danger' | 'act' | 'quiet'; first?: string; bench?: string } = $props();
  const W = 168, H = 40, P = 4;
  const v = $derived(values.filter((x) => Number.isFinite(x)));
  const lo = $derived(Math.min(100, ...v)), hi = $derived(Math.max(100, ...v));
  const x = (i: number) => P + (i * (W - 2 * P)) / Math.max(1, v.length - 1);
  const y = (n: number) => P + (H - 2 * P) * (1 - (n - lo) / (hi - lo || 1));
  const pts = $derived(v.map((n, i) => `${x(i).toFixed(1)},${y(n).toFixed(1)}`).join(' '));
  const last = $derived(v.at(-1) ?? 100);
  const move = (n: number) => `${n >= 100 ? '+' : ''}${Math.round(n - 100)}%`;
  const label = $derived(v.length > 1 ? `Basket against ${bench} over ${v.length} days: ${move(last)} (${last >= 100 ? 'ahead of' : 'behind'} ${bench}).` : '');
  let state = $state<'formed' | 'drawing'>('formed');
  onMount(() => {
    if (v.length < 2 || motion.reduced || document.documentElement.dataset.input === 'keyboard' || drawn.has(key)) return;
    drawn.add(key);
    state = 'drawing';
  });
</script>

{#if v.length > 1}
  <svg class="spark" role="img" aria-label={label} viewBox="0 0 {W} {H}" width={W} height={H} data-component="BasketSpark" data-drawn={state} data-tone={tone}>
    <line class="par" x1="0" x2={W} y1={y(100)} y2={y(100)} />
    <polyline class="line" points={pts} pathLength="1" />
    <circle class="dot" cx={x(v.length - 1)} cy={y(last)} r="2.5" />
  </svg>
{:else}
  <span class="t-caption none" data-component="BasketSpark">{first}</span>
{/if}

<style>
  .spark { display: block; overflow: visible; flex: none; }
  .par { stroke: var(--border); stroke-width: 1; stroke-dasharray: 2 3; vector-effect: non-scaling-stroke; }
  .line { fill: none; stroke: var(--fg); stroke-width: 1.5; stroke-linejoin: round; stroke-linecap: round; vector-effect: non-scaling-stroke; }
  .dot { fill: var(--fg); }
  [data-tone="ok"] .dot { fill: var(--fg-success); }
  [data-tone="warn"] .dot { fill: var(--fg-warning); }
  [data-tone="danger"] .dot { fill: var(--fg-danger); }
  [data-tone="act"] .dot { fill: var(--fg-info); }
  .none { color: var(--fg-muted); }
  @media (prefers-reduced-motion: no-preference) {
    [data-drawn="drawing"] .line { stroke-dasharray: 1; animation: thm-draw 900ms var(--ease-studio) both; }
    [data-drawn="drawing"] .dot { animation: thm-land 360ms 760ms var(--ease-spring) both; }
  }
  @keyframes -global-thm-draw { from { stroke-dashoffset: 1; } to { stroke-dashoffset: 0; } }
  @keyframes -global-thm-land { from { opacity: 0; scale: 0; } }
  .dot { transform-box: fill-box; transform-origin: center; }
</style>
