<!--
  Banner slot (headers skill): one banner at a time under the top bar, precedence paused, then unavailable, then
  stale; 40 px, a hairline below, pushes content and never overlays. Copy is the headers and empty states skills'.
  Props: kind (paused | unavailable | stale | null), text, action ({ label, onclick }).
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import { who } from '#lib/mandate/me.svelte';
  let { kind, heading, text, action }: { kind: 'paused' | 'unavailable' | 'stale' | null; heading?: string; text: string; action?: { label: string; onclick: () => void } } = $props();
  // People never see a request line, a status code or the service's own words; admin wallets keep the detail.
  const plain = $derived(kind === 'unavailable' && !who.admin);
  const said = $derived(plain && text ? 'Try again in a minute.' : text);
  const verb = $derived(plain && action && /^(retry|reconnect)$/i.test(action.label) ? 'Try again' : action?.label);
</script>

{#if kind}
  <div class="banner" data-banner={kind} role="status" data-mask={kind === 'stale' ? '' : undefined}>
    <p class="t-secondary text">
      {#if kind === 'unavailable'}<Glyph name="circle-alert" class="danger" /> <strong class="h">{heading}</strong>{/if}
      <span>{said}</span>
    </p>
    {#if action}<Button size="sm" allowWhilePaused variant={kind === 'paused' ? 'primary' : 'neutral'} onclick={action.onclick}>{verb}</Button>{/if}
  </div>
{/if}

<style>
  .banner { display: flex; align-items: center; justify-content: space-between; gap: var(--size-3); min-height: var(--size-10); padding: 0 var(--space-gutter-desk); border-bottom: 1px solid var(--border-subtle); color: var(--fg); }
  .banner[data-banner="paused"] { background: var(--banner-bg-paused); border-color: var(--banner-rule-paused); }
  .banner[data-banner="stale"] { background: var(--banner-bg-stale); border-color: var(--banner-rule-stale); }
  .banner[data-banner="unavailable"] { background: var(--banner-bg-down); border-color: var(--banner-rule-down); }
  .text { display: flex; align-items: center; gap: var(--size-1); flex-wrap: wrap; }
  .h { font-weight: 500; }
  :global(.banner .danger) { color: var(--fg-danger); }
</style>
