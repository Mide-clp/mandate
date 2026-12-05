<!--
  GrowPill: the one primary action of a block (component-effects-studio fill-growing pill). A 44 px pill whose fill
  grows from the left on hover or focus (a clip-path reveal of an inverted copy, 260 ms, so the target never moves
  and no colour transitions), with the accent orb nudging toward the action. On an inverted ink section pass
  surface="ink" so it reads paper on ink. A link when href is given (external links open in a new tab and say so),
  else a button. Reduced motion: the fill swaps at once.
  Props: label, href, onclick, surface (paper | ink), external, describedby.
-->
<script lang="ts">
  import Glyph from '#lib/components/Glyph.svelte';
  let { label, href, onclick, surface = 'paper', external = false, describedby }:
    { label: string; href?: string; onclick?: () => void; surface?: 'paper' | 'ink'; external?: boolean; describedby?: string } = $props();
</script>

{#snippet inner()}
  <span class="txt">{label}</span>
  <span class="fill" aria-hidden="true"><span class="txt inv">{label}</span></span>
  <span class="orb" aria-hidden="true"><Glyph name="arrow-up-right" /></span>
  {#if external}<span class="sr-only"> (opens in a new tab)</span>{/if}
{/snippet}

{#if href}
  <a class="gpill" data-surface={surface} {href} target={external ? '_blank' : undefined} rel={external ? 'noopener noreferrer' : undefined} aria-describedby={describedby} data-component="GrowPill">{@render inner()}</a>
{:else}
  <button type="button" class="gpill" data-surface={surface} {onclick} aria-describedby={describedby} data-component="GrowPill">{@render inner()}</button>
{/if}

<style>
  .gpill { --pill-fg: var(--fg); --pill-bg: var(--bg-app); position: relative; display: inline-flex; align-items: center; gap: var(--size-3); height: var(--row-touch); padding: 0 6px 0 22px; border: 1px solid var(--pill-fg); border-radius: var(--radius-pill); background: var(--pill-bg); color: var(--pill-fg); font: inherit; font-size: var(--text-body); font-weight: 500; text-decoration: none; cursor: pointer; overflow: hidden; isolation: isolate; white-space: nowrap; }
  button.gpill { cursor: pointer; }
  .gpill[data-surface="ink"] { --pill-fg: var(--bg-app); --pill-bg: var(--fg); }
  .txt { position: relative; z-index: 1; }
  .fill { position: absolute; inset: 0; z-index: 2; display: flex; align-items: center; padding-left: 23px; border-radius: inherit; background: var(--pill-fg); clip-path: inset(0 100% 0 0); pointer-events: none; }
  .inv { color: var(--pill-bg); }
  .orb { position: relative; z-index: 3; display: grid; place-items: center; width: var(--size-8); height: var(--size-8); border-radius: var(--radius-pill); background: var(--solid); color: var(--solid-contrast); }
  .gpill:hover .fill, .gpill:focus-visible .fill { clip-path: inset(0 0 0 0); }
  .gpill:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; box-shadow: 0 0 0 6px var(--ring-contrast); }
  @media (prefers-reduced-motion: no-preference) {
    .fill { transition: clip-path 260ms cubic-bezier(.22, 1, .36, 1); }
    .orb { transition: translate 260ms cubic-bezier(.22, 1, .36, 1); }
    .gpill:hover .orb, .gpill:focus-visible .orb { translate: 2px 0; }
  }
</style>
