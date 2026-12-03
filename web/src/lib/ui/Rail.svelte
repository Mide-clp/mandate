<!-- A stage's controls: labelled buttons above the stage body (a segmented group for one-of-n choices), never a bare
     icon column. Only tools marked show are drawn; the rest are keys. Hidden when a view has none. -->
<script lang="ts">
  import Icon from './Icon.svelte';
  import type { GlyphName } from './glyphs';
  export type Tool = { id: string; label: string; key?: string; icon?: GlyphName; pressed?: boolean; disabled?: boolean; show?: boolean; seg?: string; onclick: () => void };
  let { tools }: { tools: Tool[] } = $props();
  const vis = $derived(tools.filter((t) => t.show));
  // consecutive tools with the same seg form one segmented group
  const groups = $derived.by(() => {
    const out: { seg: string | null; items: Tool[] }[] = [];
    for (const t of vis) {
      const g = t.seg ?? null, last = out[out.length - 1];
      if (last && last.seg === g && g) last.items.push(t);
      else out.push({ seg: g, items: [t] });
    }
    return out;
  });
</script>

{#if vis.length}
  <div class="rail" role="toolbar" aria-label="Tools">
    {#each groups as g, gi (gi)}
      {#if g.seg}
        <div class="seg" role="group" aria-label={g.seg}>{#each g.items as t (t.id)}<button aria-pressed={!!t.pressed} disabled={t.disabled} aria-keyshortcuts={t.key} onclick={t.onclick}>{t.label}</button>{/each}</div>
      {:else}
        {#each g.items as t (t.id)}<button class="btn alt sm tool2" aria-pressed={!!t.pressed} disabled={t.disabled} aria-keyshortcuts={t.key} onclick={t.onclick}>{#if t.icon}<Icon name={t.icon} />{/if}{t.label}</button>{/each}
      {/if}
    {/each}
  </div>
{/if}
