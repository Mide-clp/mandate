<!--
  Banner: one banner at a time under the top bar (headers skill; shared by platform/ui, decision D23). 40 px, a
  hairline below, pushes content and never overlays. Kinds and their grounds: paused (the app paused or halted),
  unavailable (the service is not answering; a danger glyph and a heading), stale (figures are old; masked in
  screenshots), stopped (the platform kill switch), info (a budget step and similar). Copy is each console's.
  Props: kind, heading, text, action ({ label, onclick, href }), inset (sits inside the content column, rounded, as
  Meme Desk's banners do), children (extra inline content after the text).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Button from '../components/Button.svelte';
  import Glyph from '../components/Glyph.svelte';
  type Kind = 'paused' | 'unavailable' | 'stale' | 'stopped' | 'info';
  let { kind, heading, text, action, inset = false, children }:
    { kind: Kind | null; heading?: string; text: string; action?: { label: string; onclick?: () => void; href?: string }; inset?: boolean; children?: Snippet } = $props();
</script>

{#if kind}
  <div class="banner" class:inset data-banner={kind} data-component="Banner" role="status" data-mask={kind === 'stale' ? '' : undefined}>
    <p class="t-secondary text">
      {#if kind === 'unavailable' || kind === 'stopped'}<Glyph name="circle-alert" class="danger" />{/if}
      {#if kind === 'paused'}<Glyph name="pause" />{/if}
      {#if kind === 'info'}<Glyph name="info" />{/if}
      {#if heading}<strong class="h">{heading}</strong>{/if}
      <span>{text}</span>
      {#if children}{@render children()}{/if}
    </p>
    {#if action}<Button size="sm" allowWhilePaused variant={kind === 'paused' || kind === 'stopped' ? 'primary' : 'neutral'} href={action.href} onclick={action.onclick}>{action.label}</Button>{/if}
  </div>
{/if}

<style>
  .banner { display: flex; align-items: center; justify-content: space-between; gap: var(--size-3); min-height: var(--size-10); padding: var(--size-1) var(--space-gutter-desk); border-bottom: 1px solid var(--border-subtle); color: var(--fg); }
  .banner.inset { padding: var(--size-2) var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); margin-bottom: var(--size-4); }
  .banner[data-banner="paused"] { background: var(--banner-bg-paused); border-color: var(--banner-rule-paused); }
  .banner[data-banner="stale"] { background: var(--banner-bg-stale); border-color: var(--banner-rule-stale); }
  .banner[data-banner="unavailable"], .banner[data-banner="stopped"] { background: var(--banner-bg-down); border-color: var(--banner-rule-down); }
  .banner[data-banner="info"] { background: var(--bg-info); border-color: var(--border-subtle); }
  .text { display: flex; align-items: center; gap: var(--size-1); flex-wrap: wrap; margin: 0; }
  .h { font-weight: 500; }
  :global(.banner .danger) { color: var(--fg-danger); }
  @media (width < 1024px) { .banner { padding-inline: var(--space-gutter); } }
</style>
