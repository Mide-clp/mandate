<!--
  Attribution: the credit for each data set that comes from CoinGecko.
  It uses only the forms that the CoinGecko attribution guide allows
  (https://brand.coingecko.com/resources/attribution-guide).
  Put it near the data, above or below the table, chart or figure. A credit only in the page foot is not sufficient.

  source   "coingecko" for prices and market data (prices, coins, categories, global, trending).
           "geckoterminal" for on-chain data (pools, trades, OHLCV, token info, holders).
           Credit only the data that came from that source. Data from Solana or other sources gets its own credit.
  words    the text form. coingecko: "provided" (Data provided by CoinGecko, the default), "price" (Price data by
           CoinGecko), "source" (Source: CoinGecko), "api" (Powered by CoinGecko API).
           geckoterminal: "provided" (On-chain data provided by GeckoTerminal, the default), "powered" (Powered by
           GeckoTerminal), "source" (Source: GeckoTerminal), "api" (Powered by CoinGecko API).
  logo     true shows the official logo after the lead words. Do not change the logo.
           The logo comes from the brand kit, in the light or night form for the theme.
           coingecko: "Data powered by" (default), or "Price data provided by" with words="price".
           geckoterminal: "On-chain data powered by" (words="powered") or "On-chain data provided by" (default).
  app      the app name for the utm_source of the link ("tare", "reckoner", "mandate"). No tag when it is absent.
  variant  "compact" (one caption-size line, the default, for below a chart or a table) or "full" (a quiet bordered
           pill, for a data sources part).
  The words are fixed. Only the type comes from the app tokens.
  The link opens in a new tab and tells screen readers this.
  Hooks: [data-component="Attribution"][data-source][data-variant][data-logo].
-->
<script lang="ts" module>
  export type AttributionSource = 'coingecko' | 'geckoterminal';
  export type AttributionWords = 'provided' | 'price' | 'powered' | 'source' | 'api';

  const SITE = { coingecko: 'https://www.coingecko.com', geckoterminal: 'https://www.geckoterminal.com', api: 'https://www.coingecko.com/en/api/' };
  const NAME = { coingecko: 'CoinGecko', geckoterminal: 'GeckoTerminal' };
  // [lead words, linked name], exactly as the guide gives them.
  const TEXT: Record<AttributionSource, Partial<Record<AttributionWords, [string, string]>>> = {
    coingecko: { provided: ['Data provided by', 'CoinGecko'], price: ['Price data by', 'CoinGecko'], source: ['Source:', 'CoinGecko'], api: ['Powered by', 'CoinGecko API'] },
    geckoterminal: { provided: ['On-chain data provided by', 'GeckoTerminal'], powered: ['Powered by', 'GeckoTerminal'], source: ['Source:', 'GeckoTerminal'], api: ['Powered by', 'CoinGecko API'] },
  };
  const LOGO_LEAD: Record<AttributionSource, Partial<Record<AttributionWords, string>>> = {
    coingecko: { provided: 'Data powered by', price: 'Price data provided by' },
    geckoterminal: { provided: 'On-chain data provided by', powered: 'On-chain data powered by' },
  };
  const LOGOS = {
    coingecko: { light: new URL('../assets/coingecko/coingecko-light.svg', import.meta.url).href, night: new URL('../assets/coingecko/coingecko-night.svg', import.meta.url).href },
    geckoterminal: { light: new URL('../assets/coingecko/geckoterminal-light.svg', import.meta.url).href, night: new URL('../assets/coingecko/geckoterminal-night.svg', import.meta.url).href },
  };

  /** The link for a credit. It adds the referral tag of the app when the app is named. */
  export function attributionHref(source: AttributionSource, words: AttributionWords = 'provided', app?: string): string {
    const base = words === 'api' ? SITE.api : SITE[source];
    return app ? `${base}?utm_source=${encodeURIComponent(app)}&utm_medium=referral` : base;
  }
  /** The full credit as plain text, for a share card, an export or alt text. */
  export function attributionText(source: AttributionSource, words: AttributionWords = 'provided'): string {
    const t = TEXT[source][words] ?? TEXT[source].provided!;
    return `${t[0]} ${t[1]}`;
  }
</script>

<script lang="ts">
  let { source = 'coingecko', words = 'provided', logo = false, app, variant = 'compact', newTab = true }:
    { source?: AttributionSource; words?: AttributionWords; logo?: boolean; app?: string; variant?: 'compact' | 'full'; newTab?: boolean } = $props();

  const text = $derived(TEXT[source][words] ?? TEXT[source].provided!);
  // With a logo, use only the lead words that the guide gives for a logo. Other choices use the default.
  const lead = $derived(logo ? (LOGO_LEAD[source][words] ?? LOGO_LEAD[source].provided!) : text[0]);
  const href = $derived(attributionHref(source, logo && words === 'api' ? 'provided' : words, app));
</script>

<span class="attr" class:t-caption={variant === 'compact'} class:t-secondary={variant === 'full'}
  data-component="Attribution" data-source={source} data-variant={variant} data-logo={logo ? 'true' : undefined}>
  <span class="lead">{lead}</span>
  <a class="link" {href} target={newTab ? '_blank' : undefined} rel={newTab ? 'noopener noreferrer' : undefined}>
    {#if logo}
      <img class="logo light" src={LOGOS[source].light} alt={NAME[source]} />
      <img class="logo night" src={LOGOS[source].night} alt={NAME[source]} />
    {:else}
      <span class="name">{text[1]}</span>
    {/if}{#if newTab}<span class="sr-only"> (opens in a new tab)</span>{/if}
  </a>
</span>

<style>
  .attr { display: inline-flex; align-items: center; gap: 0.35em; color: var(--fg-muted); white-space: nowrap; }
  .attr[data-variant="compact"] { min-height: var(--size-6); }
  .attr[data-variant="full"] { min-height: var(--control-sm); padding: 0 var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); }
  .attr[data-logo] { gap: 0.5em; }
  .link { display: inline-flex; align-items: center; color: var(--fg); text-decoration: none; cursor: pointer; border-radius: var(--radius-sm); }
  .name { text-decoration: underline; text-decoration-color: var(--border); text-decoration-thickness: 1px; text-underline-offset: 2px; }
  .attr[data-variant="full"] .name { font-weight: 500; }
  /* Do not change the shape or colours of the logo. Set only its height, with clear space on each side. */
  .logo { display: block; height: 18px; width: auto; }
  .attr[data-variant="full"] .logo { height: 20px; }
  .night { display: none; }
  :global(:root[data-theme="night"]) .light { display: none; }
  :global(:root[data-theme="night"]) .night { display: block; }
  @media (hover: hover) {
    .link:hover .name { text-decoration-color: currentColor; }
    .link:hover .logo { opacity: 0.85; }
  }
</style>
