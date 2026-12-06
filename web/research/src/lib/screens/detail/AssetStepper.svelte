<!--
  AssetStepper: step to the previous or next researched asset (best evidence score first), replacing the old carousel
  of medallion tabs: the user compares researched assets one after another, and two named links and a count do
  that without a strip of thumbnails taking a row of the page. Plain links (they work without script and open in a
  new tab); [ and ] step from anywhere outside a field. An asset with no report sits first in the order, as before.
  Props: items ({ key, name }[] in order), current (the subject id).
  Hooks: [data-component="AssetStepper"], [data-step="prev" | "next"].
-->
<script lang="ts">
  import { goto } from '$app/navigation';
  import Glyph from '#lib/components/Glyph.svelte';
  import { who } from '#lib/mandate/me.svelte';
  let { items, current }: { items: { key: string; name: string }[]; current: string } = $props();
  const i = $derived(items.findIndex((x) => x.key === current));
  const prev = $derived(i > 0 ? items[i - 1] : null);
  const next = $derived(i >= 0 && i < items.length - 1 ? items[i + 1] : null);
  const href = (k: string) => `/research/coin/${encodeURIComponent(k)}`;
  function onkey(e: KeyboardEvent) {
    const t = e.target as HTMLElement | null;
    if (t?.closest('input, textarea, select, [contenteditable="true"], [role="dialog"]') || e.metaKey || e.ctrlKey || e.altKey) return;
    if (e.key === '[' && prev) goto(href(prev.key));
    if (e.key === ']' && next) goto(href(next.key));
  }
</script>

<svelte:window onkeydown={onkey} />

{#if items.length > 1 && i >= 0}
  <nav class="step" aria-label={who.admin ? 'Researched assets' : 'Your researched coins'} data-component="AssetStepper">
    {#if prev}<a class="lnk" href={href(prev.key)} data-step="prev" aria-label={`Previous: ${prev.name}`}><Glyph name="chevron-left" /><span class="nm">{prev.name}</span></a>{:else}<span class="lnk off" aria-hidden="true"><Glyph name="chevron-left" /></span>{/if}
    <span class="t-data count">{i + 1} of {items.length}</span>
    {#if next}<a class="lnk" href={href(next.key)} data-step="next" aria-label={`Next: ${next.name}`}><span class="nm">{next.name}</span><Glyph name="chevron-right" /></a>{:else}<span class="lnk off" aria-hidden="true"><Glyph name="chevron-right" /></span>{/if}
  </nav>
{/if}

<style>
  .step { display: inline-flex; align-items: center; gap: var(--size-3); min-width: 0; }
  .lnk { display: inline-flex; align-items: center; gap: var(--size-1); min-height: var(--size-8); max-width: 180px; color: var(--fg); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); border-radius: var(--radius-md); }
  .lnk .nm { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .lnk.off { color: var(--fg-muted); opacity: 0.4; }
  @media (hover: hover) { a.lnk:hover .nm { text-decoration: underline; text-underline-offset: 3px; } }
  a.lnk:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .count { color: var(--fg-muted); font-size: var(--text-label); }
  @media (width < 640px) { .lnk .nm { display: none; } .lnk { min-width: var(--row-touch); justify-content: center; } }
</style>
