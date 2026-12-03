<!--
  CoinGeckoAttribution: the line every app shows wherever CoinGecko data appears ("Data by CoinGecko API", linking to
  CoinGecko's site), required by CoinGecko's attribution terms and by GUIDE-AND-FRAMES section 4. The words are fixed
  on purpose; only the look is the app's, and it comes from tokens only (type, colour, radius, control height).
  Variants: full (a quiet bordered pill with an outward arrow, for a page foot or a Guide's data sources part) and
  compact (one caption-size line with no box, for under a chart or a table). The link opens in a new tab and says so
  to a screen reader. Props: variant (full | compact), href (default CoinGecko's home page), newTab (default true).
  Hooks: [data-component="CoinGeckoAttribution"][data-variant].
-->
<script lang="ts">
  import Glyph from './Glyph.svelte';
  let { variant = 'full', href = 'https://www.coingecko.com/', newTab = true }:
    { variant?: 'full' | 'compact'; href?: string; newTab?: boolean } = $props();
</script>

<a class="cg" class:t-secondary={variant === 'full'} class:t-caption={variant === 'compact'} data-component="CoinGeckoAttribution" data-variant={variant} {href}
  target={newTab ? '_blank' : undefined} rel={newTab ? 'noopener noreferrer' : undefined}>
  <span class="by">Data by</span> <span class="src">CoinGecko API</span>{#if newTab}<span class="sr-only"> (opens in a new tab)</span>{/if}{#if variant === 'full'}<Glyph name="arrow-up-right" />{/if}
</a>

<style>
  .cg { display: inline-flex; align-items: center; gap: 0.3em; color: var(--fg-muted); text-decoration: none; white-space: nowrap; cursor: pointer; }
  .src { color: var(--fg); font-weight: 500; }
  .cg[data-variant="full"] { min-height: var(--control-sm); padding: 0 var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); }
  .cg[data-variant="compact"] { min-height: var(--size-6); }
  .cg[data-variant="compact"] .src { text-decoration: underline; text-decoration-color: var(--border); text-decoration-thickness: 1px; text-underline-offset: 2px; font-weight: 400; }
  @media (hover: hover) {
    .cg[data-variant="full"]:hover { border-color: var(--border-hover); }
    .cg[data-variant="compact"]:hover .src { text-decoration-color: currentColor; }
  }
</style>
