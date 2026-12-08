<!--
  Banner: one banner at a time, below the top bar.
  Kinds and their grounds:
    paused: the app is paused or halted.
    unavailable: the service does not answer. It has a danger glyph and a heading.
    stale: the figures are old. It is masked in screenshots.
    stopped: the platform kill switch.
    info: a budget step and similar events.
  The copy comes from each app. There are three variants. Each measure is a token that a brand file can change:
    bar    (default) full width, layout.banner tall (40 px), with a hairline below. It pushes content and never overlays it.
    strip  a thin line, layout.strip tall (24 px), with caption text and the action as an underlined text button.
           Use it for a status that must stay on screen without a full row (a frozen edition).
    note   a margin note, layout.margin-note wide at most (240 px), with a rule in the kind colour on its leading edge.
           The heading is on its own line. It goes in the margin of a reading column or next to a figure.
  Props: kind, heading, text, action ({ label, onclick, href }), variant (bar | strip | note), inset (a rounded bar
  inside the content column), children (extra inline content after the text).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Button from '../components/Button.svelte';
  import Glyph from '../components/Glyph.svelte';
  type Kind = 'paused' | 'unavailable' | 'stale' | 'stopped' | 'info';
  let { kind, heading, text, action, variant = 'bar', inset = false, children }:
    { kind: Kind | null; heading?: string; text: string; action?: { label: string; onclick?: () => void; href?: string }; variant?: 'bar' | 'strip' | 'note'; inset?: boolean; children?: Snippet } = $props();
</script>

{#if kind}
  <div class="banner" class:inset={inset && variant === 'bar'} data-banner={kind} data-variant={variant} data-component="Banner" role="status" data-mask={kind === 'stale' ? '' : undefined}>
    <p class="text" class:t-secondary={variant !== 'strip'} class:t-caption={variant === 'strip'}>
      {#if kind === 'unavailable' || kind === 'stopped'}<Glyph name="circle-alert" class="danger" />{/if}
      {#if kind === 'paused'}<Glyph name="pause" />{/if}
      {#if kind === 'info'}<Glyph name="info" />{/if}
      {#if heading}<strong class="h">{heading}</strong>{/if}
      <span class="words">{text}</span>
      {#if children}{@render children()}{/if}
    </p>
    {#if action}
      {#if variant === 'bar'}
        <Button size="sm" allowWhilePaused variant={kind === 'paused' || kind === 'stopped' ? 'primary' : 'neutral'} href={action.href} onclick={action.onclick}>{action.label}</Button>
      {:else if action.href}
        <a class="act t-caption" href={action.href} onclick={action.onclick}>{action.label}</a>
      {:else}
        <button type="button" class="act t-caption" onclick={action.onclick}>{action.label}</button>
      {/if}
    {/if}
  </div>
{/if}

<style>
  .banner { display: flex; align-items: center; justify-content: space-between; gap: var(--size-3); min-width: 0; min-height: var(--layout-banner); padding: var(--size-1) var(--space-gutter-desk); border-bottom: 1px solid var(--border-subtle); color: var(--fg); }
  .banner.inset { padding: var(--size-2) var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-control, var(--radius-md)); margin-bottom: var(--size-4); }
  .banner[data-banner="paused"] { background: var(--banner-bg-paused); border-color: var(--banner-rule-paused); }
  .banner[data-banner="stale"] { background: var(--banner-bg-stale); border-color: var(--banner-rule-stale); }
  .banner[data-banner="unavailable"], .banner[data-banner="stopped"] { background: var(--banner-bg-down); border-color: var(--banner-rule-down); }
  .banner[data-banner="info"] { background: var(--bg-info); border-color: var(--border-subtle); }
  .text { display: flex; align-items: center; gap: var(--size-1); flex-wrap: wrap; margin: 0; min-width: 0; }
  .h { font-weight: 500; }
  :global(.banner .danger) { color: var(--fg-danger); }
  @media (width < 1024px) { .banner { padding-inline: var(--space-gutter); } }

  /* Strip: one thin line. The words truncate and do not wrap. The full text stays in the accessible name. */
  .banner[data-variant="strip"] { min-height: var(--layout-strip); padding-block: 0; gap: var(--size-2); }
  .banner[data-variant="strip"] .text { flex-wrap: nowrap; flex: 1 1 auto; }
  .banner[data-variant="strip"] .words { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .banner[data-variant="strip"] .text :global(.glyph) { width: 12px; height: 12px; }

  /* Note: a margin note with a rule on its leading edge and no ground fill. */
  .banner[data-variant="note"] { display: grid; justify-items: start; gap: var(--size-2); min-height: 0; max-width: var(--layout-margin-note); padding: var(--size-1) 0 var(--size-1) var(--size-3); background: none; border: 0; border-inline-start: 2px solid var(--border-subtle); }
  .banner[data-variant="note"][data-banner="paused"] { border-inline-start-color: var(--banner-rule-paused); }
  .banner[data-variant="note"][data-banner="stale"] { border-inline-start-color: var(--banner-rule-stale); }
  .banner[data-variant="note"][data-banner="unavailable"], .banner[data-variant="note"][data-banner="stopped"] { border-inline-start-color: var(--border-danger); }
  .banner[data-variant="note"][data-banner="info"] { border-inline-start-color: var(--border-info); }
  .banner[data-variant="note"] .text { display: block; font-family: var(--font-text); }
  .banner[data-variant="note"] .text :global(.glyph) { margin-inline-end: var(--size-1); }
  .banner[data-variant="note"] .h { display: inline; margin-inline-end: var(--size-1); }
  @media (width < 1024px) { .banner[data-variant="note"] { padding-inline: var(--size-3) 0; max-width: none; } }

  .act { flex: none; display: inline-flex; align-items: center; min-height: var(--layout-strip); padding: 0; border: 0; background: none; color: var(--fg); font: inherit; text-decoration: underline; text-decoration-thickness: 1px; text-underline-offset: 2px; cursor: pointer; }
  .act:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; border-radius: var(--radius-xs); }
</style>
