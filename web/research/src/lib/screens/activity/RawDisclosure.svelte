<!--
  RawDisclosure: a raw payload kept behind a counted disclosure (plain-language rule 6: never a raw JSON body outside
  a disclosure). The toggle names what is behind it; the panel is a wrapped pre that breaks long tokens, so a
  1,000-character error never widens the page. Copy puts the exact text on the clipboard.
  Props: label (e.g. "Show the AI company's message"), text, code (the status code, printed as the code note).
-->
<script lang="ts">
  import Glyph from '#lib/components/Glyph.svelte';
  let { label, text, code }: { label: string; text: string; code?: number } = $props();
  const id = $props.id();
  let open = $state(false);
  let copied = $state(false);
  async function copy() { try { await navigator.clipboard.writeText(text); copied = true; setTimeout(() => (copied = false), 1500); } catch { /* clipboard blocked */ } }
</script>

<div class="raw" data-component="RawDisclosure">
  <button type="button" class="toggle t-secondary" aria-expanded={open} aria-controls={id} data-disclosure="section" onclick={() => (open = !open)}>
    <Glyph name={open ? 'minus' : 'plus'} />{open ? label.replace(/^Show/, 'Hide') : label}
  </button>
  {#if open}
    <div class="panel" {id} data-disclosure-panel data-raw>
      {#if code}<p class="t-caption code">Status code {code}</p>{/if}
      <pre class="pre">{text}</pre>
      <button type="button" class="copy t-caption" onclick={copy}>{copied ? 'Copied' : 'Copy text'}</button>
    </div>
  {/if}
</div>

<style>
  .raw { min-width: 0; }
  .toggle { display: inline-flex; align-items: center; gap: var(--size-1); min-height: 24px; padding: 0; background: none; border: 0; color: var(--fg); cursor: pointer; }
  @media (hover: hover) { .toggle:hover { text-decoration: underline 1px; text-underline-offset: 3px; } }
  .panel { margin-top: var(--size-1); padding: var(--size-2) var(--size-3) var(--size-3); background: var(--bg-inset); border-left: 2px solid var(--border-strong); max-width: var(--layout-prose); }
  @media (prefers-reduced-motion: no-preference) { .panel { animation: dim-in var(--motion-base) var(--ease-enter) both; } }
  .code { margin: 0 0 var(--size-1); color: var(--fg-muted); }
  .pre { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; word-break: break-word; color: var(--fg); }
  .copy { margin-top: var(--size-2); padding: 0; background: none; border: 0; color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; cursor: pointer; }
</style>
