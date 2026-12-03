<!--
  ChainTag: where a crypto asset lives, in a word, for places that cannot hold a control (inside a card's button): the
  chain (Solana, Ethereum, Base), Native coin for a layer 1's own coin, or Chain not known, and with `address` the
  token's address shortened (both ends kept). Text only; the copy control and the explorer link are AddressRow's.
  "Chain not known" is muted, never coloured: the core does not guess, and neither does this.
  Props: place (the core's `place`; nothing renders without one), address (show the short address too).
  Hooks: [data-component="ChainTag"], [data-chain={chain id | "native" | "unknown"}].
-->
<script lang="ts">
  import { type AssetPlace, placeSentence, shortAddress } from './place';

  let { place, address = false }: { place: AssetPlace | null | undefined; address?: boolean } = $props();

  const key = $derived(!place ? '' : place.native ? 'native' : place.known && place.chain ? place.chain : 'unknown');
  const short = $derived(place?.address ? (place.short || shortAddress(place.address)) : '');
</script>

{#if place}
  <span class="tag" data-component="ChainTag" data-chain={key} data-known={place.known ? 'true' : 'false'} title={placeSentence(place)}>
    <span class="w">{place.label}</span>{#if address && short}<span class="a" aria-hidden="true">{short}</span>{/if}
  </span>
{/if}

<style>
  .tag { display: inline-flex; align-items: baseline; gap: var(--size-1); min-width: 0; white-space: nowrap; }
  .tag[data-known="false"] .w { color: var(--fg-muted); }
  .a { font-family: var(--font-code); font-feature-settings: "calt" 0, "zero" 1; text-transform: none; letter-spacing: 0; overflow: hidden; text-overflow: ellipsis; }
</style>
