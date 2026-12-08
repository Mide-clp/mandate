<!--
  AddressRow: shows the contract or mint address of a token on one line, outside any button.
  It shows the address kind and the chain ("Mint · Solana") and a short address with both ends kept.
  The full address is in the DOM for screen readers and in the title.
  Copy copies the exact value and announces it in a live region.
  The explorer link goes to Solscan (Solana), Etherscan, Basescan or Arbiscan.
  Only an http or https URL becomes an href. The link opens in a new tab.
  A layer 1 coin or an asset with no address renders nothing.
  The only motion is the motion of the button.
  Props: place (the core's `place`), name (the asset name, for the control labels), inset (padding and a hairline
  below, for the top of a bordered footer, such as the book card footer).
  Hooks: [data-component="AddressRow"], [data-address={full address}], [data-copy], [data-explorer].
-->
<script lang="ts">
  import Button from './Button.svelte';
  import Glyph from './Glyph.svelte';
  import { type AssetPlace, addressWord, explorerHref, shortAddress } from './place';

  let { place, name = '', inset = false }: { place: AssetPlace | null | undefined; name?: string; inset?: boolean } = $props();

  const addr = $derived(place?.address ?? '');
  const what = $derived(place ? `${addressWord(place).toLowerCase()} address` : 'address');
  const href = $derived(explorerHref(place));
  let copied = $state(false);
  let said = $state('');
  let timer: ReturnType<typeof setTimeout> | undefined;
  async function copy() {
    try {
      await navigator.clipboard.writeText(addr);
      copied = true; said = `Copied the ${what}${name ? ` of ${name}` : ''}.`;
    } catch {
      copied = false; said = `Could not copy; select the ${what} and copy it by hand.`;
    }
    clearTimeout(timer);
    timer = setTimeout(() => { copied = false; }, 1600);
  }
  $effect(() => () => clearTimeout(timer));
</script>

{#if place && addr}
  <div class="row" class:inset data-component="AddressRow" data-address={addr}>
    <span class="t-label k">{addressWord(place)} · {place.label}</span>
    <code class="t-caption a" data-mono title={addr}><span class="sr-only">{addr}</span><span aria-hidden="true">{place.short || shortAddress(addr)}</span></code>
    <span class="acts">
      <Button variant="ghost" size="sm" glyph={copied ? 'check' : 'copy'} data-copy={addr} aria-label={`Copy the ${what}${name ? ` of ${name}` : ''}`} onclick={copy}>{copied ? 'Copied' : 'Copy'}</Button>
      {#if href && place.explorer}
        <a class="link ext t-secondary" {href} target="_blank" rel="noopener noreferrer" data-explorer={place.explorer.label}>{place.explorer.label}<Glyph name="external-link" /><span class="sr-only"> (opens in new tab)</span></a>
      {/if}
    </span>
    <span class="sr-only" aria-live="polite">{said}</span>
  </div>
{/if}

<style>
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-1) var(--size-2); min-width: 0; }
  .inset { padding: var(--size-2) var(--size-3); border-bottom: 1px solid var(--border-subtle); }
  .k { color: var(--fg-muted); white-space: nowrap; }
  .a { color: var(--fg); white-space: nowrap; user-select: all; }
  .acts { display: inline-flex; align-items: center; gap: var(--size-2); }
  .ext { display: inline-flex; align-items: center; gap: var(--size-1); min-height: var(--size-6); }
  .ext:hover { text-decoration-thickness: 2px; }
  .ext:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  @media (width < 1024px) { .ext { min-height: var(--row-touch); } }
</style>
