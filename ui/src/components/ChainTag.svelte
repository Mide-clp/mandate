<!--
  ChainTag: shows in words where a crypto asset is. Use it where a control is not possible (inside a card button).
  It shows the chain (Solana, Ethereum, Base), Native coin for the own coin of a layer 1, or Chain not known.
  With `address`, it also shows a short token address with both ends kept.
  It is text only. AddressRow has the copy control and the explorer link.
  "Chain not known" is muted, not coloured. The core does not guess the chain, and this component does not guess.
  Props: place (the core's `place`; nothing renders without it), address (also show the short address).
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
