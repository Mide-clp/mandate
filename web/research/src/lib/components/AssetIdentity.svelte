<!--
  AssetIdentity: what is needed to find and verify an asset by hand when a site's search does not bring it up (GET
  /api/subjects/{id}/identity, types and words in ./identity.ts). Reused by the Watchlists coin panel and the asset page.
  Reading order: the plain warnings first (an ambiguous identity is said before anything else), then the key (the full
  mint or contract address with its chain and token program, or the ticker with its exchange and CIK), the pools the
  gate read, Find it (direct links by chain and address that work without a site's search), the project's own links
  with where each was found, addresses that are not confirmed as this asset, other assets with the same symbol, and
  where it came from (feed, first seen, first stored price and pool money, lists, research).
  Addresses: mono, ellipsis in the middle so both ends stay readable; the whole value is in the DOM, so selecting it,
  copying it and reading it aloud give the full address, and hovering it (or focusing its Copy) shows it whole. Copy puts the exact value
  on the clipboard and says so in a live region. A guessed address is never shown as the address: the core lists it
  under Not confirmed, with a warning.
  Every external link opens in a new tab and only http or https becomes an href. No motion beyond the link underline.
  Props: identity (null while loading), pending, error (a sentence), onretry, here (true on the asset page itself, so
  it does not link to itself), headingLevel (3 by default, for the sub-heads).
  Hooks: [data-component="AssetIdentity"], [data-identity-warning={code}], [data-identity-address], [data-copy],
  [data-identity-direct], [data-identity-project], [data-identity-provenance], [data-identity-pair].
-->
<script lang="ts">
  import Glyph from './Glyph.svelte';
  import Button from './Button.svelte';
  import Skeleton from './Skeleton.svelte';
  import { type AssetIdentity, safeHref, dateWord, priceWord, moneyShort, addressLabel, foundLine, seenWord, shownUrl, kindWord } from './identity';

  let { identity, pending = false, error, onretry, here = false, headingLevel = 3, sourcing = true }:
    { identity: AssetIdentity | null | undefined; pending?: boolean; error?: string; onretry?: () => void; here?: boolean; headingLevel?: 3 | 4; /** Where it came from and which lists hold it: for the wallets that run Mandate. */ sourcing?: boolean } = $props();

  const h = $derived(`h${headingLevel}`);
  let copied = $state<string | null>(null);
  let said = $state('');
  let timer: ReturnType<typeof setTimeout> | undefined;
  async function copy(value: string, what: string) {
    try {
      await navigator.clipboard.writeText(value);
      copied = value; said = `Copied the ${what}.`;
    } catch {
      copied = null; said = `Could not copy; select the ${what} and copy it by hand.`;
    }
    clearTimeout(timer);
    timer = setTimeout(() => { copied = null; }, 1600);
  }
  $effect(() => () => clearTimeout(timer));

  const id = $derived(identity ?? null);
  const cautions = $derived(id ? id.warnings.filter((w) => w.level === 'caution') : []);
  const notes = $derived(id ? id.warnings.filter((w) => w.level === 'note') : []);
  const keyLine = $derived.by(() => {
    if (!id) return '';
    if (id.address) return [sourcing ? addressLabel(id) : "Coin's address", id.chain_label, id.standard].filter(Boolean).join(' · ');
    if (id.ticker) return ['Ticker', id.exchange || 'exchange not recorded', id.cik ? `CIK ${id.cik}` : null].filter(Boolean).join(' · ');
    return [kindWord(id.kind), id.chain_label || null].filter(Boolean).join(' · ');
  });
  const lists = $derived(id ? [...id.provenance.lists].sort((a, b) => Date.parse(a.added_at) - Date.parse(b.added_at)) : []);
</script>

{#snippet address(value: string, what: string)}
  <span class="addr-row" data-identity-address={value}>
    <code class="addr"><span class="head">{value.slice(0, Math.max(0, value.length - 6))}</span><span class="tail">{value.slice(-6)}</span></code>
    <Button variant="ghost" size="sm" glyph={copied === value ? 'check' : 'copy'} data-copy={value} aria-label={`Copy the ${what}`} onclick={() => copy(value, what)}>{copied === value ? 'Copied' : 'Copy'}</Button>
  </span>
{/snippet}

{#snippet links(ls: { label: string; url: string; note?: string }[], hook: string)}
  <ul class="links" data-links={hook}>
    {#each ls as l (l.url)}
      {@const href = safeHref(l.url)}
      {#if href}
        <li><a class="link ext" {href} target="_blank" rel="noopener noreferrer" title={l.note ? `${l.label}: ${l.note}` : undefined}>{l.label}<Glyph name="external-link" /><span class="sr-only"> (opens in new tab{l.note ? `; ${l.note}` : ''})</span></a></li>
      {/if}
    {/each}
  </ul>
{/snippet}

<div class="idn" data-component="AssetIdentity" data-identity={id?.subject_id}>
  <span class="sr-only" aria-live="polite">{said}</span>
  {#if !id && pending}
    <Skeleton lines={4} />
  {:else if !id && error}
    <p class="t-secondary muted">{error}</p>
    {#if onretry}<div><Button variant="neutral" size="sm" glyph="rotate-cw" onclick={onretry}>Retry</Button></div>{/if}
  {:else if id}
    {#if cautions.length}
      <ul class="warns" aria-label="Check before acting">
        {#each cautions as w (w.code)}<li data-identity-warning={w.code} data-level="caution"><Glyph name="triangle-alert" /><span>{w.text}</span></li>{/each}
      </ul>
    {/if}

    <div class="key">
      <p class="t-label kicker">{keyLine}</p>
      {#if id.address}
        {@render address(id.address, sourcing ? addressLabel(id).toLowerCase() : "coin's address")}
        {#if id.address_source && sourcing}<p class="t-caption muted">From {id.address_source}.</p>{/if}
      {:else if id.ticker}
        <p class="big">{id.ticker}</p>
      {:else if id.identifier}
        <p class="t-secondary"><span class="muted">{id.coingecko_id === id.identifier ? 'CoinGecko id' : id.kind === 'protocol' ? 'DefiLlama name' : 'Known as'}</span> <code class="t-data">{id.identifier}</code></p>
      {/if}
      {#each notes as w (w.code)}<p class="t-caption muted note" data-identity-warning={w.code} data-level="note"><Glyph name="info" /><span>{w.text}</span></p>{/each}
    </div>

    {#if id.pairs.length}
      <section class="part" aria-label="Pools">
        <svelte:element this={h} class="t-label sub">Pools</svelte:element>
        <ul class="rows">
          {#each id.pairs as p (p.address)}
            <li data-identity-pair={p.address}>
              <p class="row-head"><span class="strong">{p.dex ? `${p.dex[0].toUpperCase()}${p.dex.slice(1)} pool` : 'Pool'}</span>
                {#if p.liquidity_usd !== null}<span class="t-caption muted">{moneyShort(p.liquidity_usd)} in it{p.seen_at ? ` on ${dateWord(p.seen_at)}` : ''}</span>{/if}</p>
              {@render address(p.address, 'pool address')}
              {@render links(p.links, 'pair')}
            </li>
          {/each}
        </ul>
      </section>
    {/if}

    {#if id.direct.length}
      <section class="part" aria-label="Find it" data-identity-direct>
        <svelte:element this={h} class="t-label sub">Find it</svelte:element>
        {@render links(id.direct, 'direct')}
        {#each id.direct.filter((l) => l.note) as l (l.url)}<p class="t-caption muted">{l.label} is {l.note}.</p>{/each}
      </section>
    {/if}

    <section class="part" aria-label="The project's own links" data-identity-project>
      <svelte:element this={h} class="t-label sub">The project's own links</svelte:element>
      {#if id.project.length}
        <ul class="rows">
          {#each id.project as l (l.url)}
            {@const href = safeHref(l.url)}
            {#if href}
              <li class="proj" data-kind={l.kind}>
                <span class="t-label kind">{l.kind === 'x' ? 'X' : l.kind === 'github' ? 'GitHub' : `${l.kind[0].toUpperCase()}${l.kind.slice(1)}`}</span>
                <span class="proj-body">
                  <a class="link ext" {href} target="_blank" rel="noopener noreferrer">{shownUrl(href)}<Glyph name="external-link" /><span class="sr-only"> (opens in new tab)</span></a>
                  {#if l.sources?.length}<span class="t-caption muted src">From {l.sources.join(' · ')}</span>{/if}
                </span>
              </li>
            {/if}
          {/each}
        </ul>
      {:else}
        <p class="t-secondary muted">None found yet. Its listings named no site or account, and research has not cited one from the project itself.</p>
      {/if}
    </section>

    {#if id.unconfirmed.length}
      <section class="part" aria-label="Not confirmed as this asset" data-identity-unconfirmed>
        <svelte:element this={h} class="t-label sub">Not confirmed as this asset</svelte:element>
        <ul class="rows">
          {#each id.unconfirmed as u (u.address)}
            <li>
              <p class="t-caption muted">{u.why[0].toUpperCase()}{u.why.slice(1)}{u.liquidity_usd ? `; ${moneyShort(u.liquidity_usd)} in its pools` : ''}.</p>
              {@render address(u.address, 'unconfirmed address')}
              {@render links(u.links.slice(0, 3), 'unconfirmed')}
            </li>
          {/each}
        </ul>
      </section>
    {/if}

    {#if id.same_symbol.length}
      <section class="part" aria-label="Same symbol" data-identity-twins>
        <svelte:element this={h} class="t-label sub">Same symbol, other assets</svelte:element>
        <ul class="links">
          {#each id.same_symbol as t (t.subject_id)}
            <li><a class="link" href={`/research/coin/${encodeURIComponent(t.subject_id)}`}>{t.name || t.identifier || 'Unnamed asset'}{t.chain ? ` on ${t.chain}` : ''}</a></li>
          {/each}
        </ul>
      </section>
    {/if}

    {#if sourcing}
    <section class="part" aria-label="Sourcing" data-identity-provenance>
      <svelte:element this={h} class="t-label sub">Sourcing</svelte:element>
      <p class="t-secondary">{foundLine(id.provenance)}</p>
      <dl class="facts">
        {#if id.provenance.found_by === 'mandate' && id.provenance.seen_count > 0}
          <div><dt class="t-caption">Sightings</dt><dd>{seenWord(id.provenance.seen_count)}{#if safeHref(id.provenance.listing_url)}<span class="sep" aria-hidden="true">·</span><a class="link" href={safeHref(id.provenance.listing_url)} target="_blank" rel="noopener noreferrer">the listing it saw<span class="sr-only"> (opens in new tab)</span></a>{/if}</dd></div>
        {/if}
        {#if id.provenance.first_price_usd !== null}
          <div><dt class="t-caption">First price on record</dt><dd><span class="t-data">{priceWord(id.provenance.first_price_usd)}</span> on {dateWord(id.provenance.first_price_at)}</dd></div>
        {/if}
        {#if id.provenance.first_liquidity_usd !== null}
          <div><dt class="t-caption">Pool money then</dt><dd><span class="t-data">{moneyShort(id.provenance.first_liquidity_usd)}</span> on {dateWord(id.provenance.first_liquidity_at)}</dd></div>
        {/if}
        {#each lists as l (l.list_id)}
          <div><dt class="t-caption">On {l.list}</dt><dd>since {dateWord(l.added_at)}, added by {l.added_by === 'mandate' ? 'the desk' : 'you'}{l.entry_price !== null ? ` at ${priceWord(l.entry_price)}` : ''}</dd></div>
        {/each}
        <div><dt class="t-caption">Research</dt><dd>
          {#if id.provenance.last_researched}last researched {dateWord(id.provenance.last_researched)}{:else if id.provenance.deep_dive_id}a deep dive started {dateWord(id.provenance.deep_dive_at)}, no report yet{:else}not researched yet{/if}
          {#if id.provenance.report_id && !here}<span class="sep" aria-hidden="true">·</span><a class="link" href={`/research/coin/${encodeURIComponent(id.subject_id)}`}>Open the report</a>{/if}
          {#if id.provenance.deep_dive_id}<span class="sep" aria-hidden="true">·</span><a class="link" href={`/research/deep-dive/${encodeURIComponent(id.provenance.deep_dive_id)}`}>Open the deep dive</a>{/if}
        </dd></div>
      </dl>
    </section>
    {/if}
  {/if}
</div>

<style>
  .idn { display: grid; gap: var(--size-4); min-width: 0; }
  .muted { color: var(--fg-muted); margin: 0; }
  p { margin: 0; }
  .warns { display: grid; gap: var(--size-2); margin: 0; padding: var(--size-3); list-style: none; border: 1px solid var(--fg-warning); border-radius: var(--radius-md); background: var(--bg-warning-subtle); color: var(--fg-warning-strong); }
  .warns li { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--size-2); align-items: start; text-wrap: pretty; }
  .note { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--size-2); align-items: start; }
  .key { display: grid; gap: var(--size-2); min-width: 0; }
  .kicker { color: var(--fg-muted); }
  .big { font-family: var(--font-mono); font-size: var(--text-h2); line-height: var(--text-h2-lh); font-weight: 500; }
  .addr-row { display: flex; align-items: center; gap: var(--size-2); min-width: 0; }
  .addr { display: flex; flex: 0 1 auto; min-width: 0; max-width: 100%; font-family: var(--font-mono); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); font-feature-settings: "calt" 0, "zero" 1; user-select: all; cursor: text; border-radius: var(--radius-md); }
  .addr .head { min-width: 2ch; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .addr .tail { flex: none; white-space: nowrap; }
  .addr:hover, .addr-row:focus-within .addr { display: block; overflow-wrap: anywhere; word-break: break-all; }
  .addr:hover .head, .addr-row:focus-within .head { white-space: normal; overflow: visible; }
  .addr:hover .tail, .addr-row:focus-within .tail { white-space: normal; }
  .part { display: grid; gap: var(--size-2); min-width: 0; padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); }
  .sub { margin: 0; color: var(--fg-muted); }
  .links { display: flex; flex-wrap: wrap; gap: var(--size-1) var(--size-4); margin: 0; padding: 0; list-style: none; }
  .links li { display: flex; align-items: center; min-height: var(--size-6); }
  .ext { display: inline-flex; align-items: center; gap: var(--size-1); overflow-wrap: anywhere; }
  .link:hover { text-decoration-thickness: 2px; }
  .rows { display: grid; gap: var(--size-3); margin: 0; padding: 0; list-style: none; }
  .rows > li { display: grid; gap: var(--size-1); min-width: 0; }
  .row-head { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--size-2); }
  .strong { font-weight: 500; }
  .proj { grid-template-columns: 9ch minmax(0, 1fr); align-items: baseline; column-gap: var(--size-3); }
  .kind { color: var(--fg-muted); }
  .proj-body { display: grid; gap: 2px; min-width: 0; justify-items: start; }
  .src { overflow-wrap: anywhere; }
  .facts { display: grid; gap: var(--size-1); margin: 0; }
  .facts div { display: grid; grid-template-columns: minmax(9ch, 14ch) minmax(0, 1fr); gap: var(--size-3); align-items: baseline; }
  .facts dt { color: var(--fg-muted); }
  .sep { margin-inline: var(--size-1); }
  .facts dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
  @media (width < 640px) {
    .links li { min-height: var(--row-touch); }
    .facts div { grid-template-columns: minmax(0, 1fr); gap: 0; }
  }
</style>
