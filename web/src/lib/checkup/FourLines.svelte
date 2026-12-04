<!-- The check-up in four lines (S01 sample, S15 report): each part's name, grade and one line with its reason. The
     whole row opens the part (a stretched link on the line); the grade keeps its own help mark above it. -->
<script lang="ts">
  import type { Part } from '$lib/checkup';
  import Icon from '$lib/ui/Icon.svelte';
  import Grade from './Grade.svelte';
  let { parts, href, home = false, pending = [] }: { parts: Pick<Part, 'id' | 'name' | 'grade' | 'line' | 'say'>[]; href: (p: Pick<Part, 'id'>) => string; home?: boolean; pending?: string[] } = $props();
</script>

<div class="four">
  {#each parts as p (p.id)}
    {#if pending.includes(p.id)}
      <div class="r" aria-busy="true"><span class="nm">{p.name}</span><span class="grade"><span class="skel" style="width:96px;height:24px;border-radius:999px;display:block"></span></span><span class="ln"><span class="skel" style="width:58%;height:16px;display:block"></span><span class="skel" style="width:82%;height:12px;margin-top:8px;display:block"></span></span><span class="go"></span></div>
    {:else}
      <div class="r"><span class="nm">{p.name}</span><span class="grade"><Grade g={p.grade} /></span><span class="ln"><a class="stretch" href={href(p)}><b>{p.line}</b></a><span>{p.say}</span></span><span class="go" aria-hidden="true">See why<Icon name={home ? 'right' : 'down'} /></span></div>
    {/if}
  {/each}
</div>

<style>
  .four { display: grid; }
  .r { position: relative; display: grid; grid-template-columns: 148px 150px minmax(0, 1fr) auto; gap: 16px; align-items: center; padding: 14px 18px; min-height: 64px; border-top: 1px solid var(--rule); }
  .r:first-child { border-top: 0; }
  .r:has(a.stretch):hover { background: var(--stock); }
  .nm { font-weight: 600; }
  .grade { position: relative; z-index: 1; justify-self: start; }
  .ln :global(b) { font-weight: 650; font-size: 16px; display: block; }
  .ln > span { color: var(--ink-soft); font-size: 14px; line-height: 1.45; display: block; margin-top: 2px; }
  a.stretch { color: inherit; text-decoration: none; }
  a.stretch::after { content: ''; position: absolute; inset: 0; }
  a.stretch:focus-visible { outline: none; }
  .r:has(a.stretch:focus-visible) { box-shadow: inset 0 0 0 2px var(--accent); }
  .go { color: var(--ink-faint); font-size: 13px; display: inline-flex; gap: 4px; align-items: center; white-space: nowrap; }
  .go :global(svg) { width: 14px; height: 14px; }
  @media (max-width: 1023px) {
    .r { grid-template-columns: minmax(0, 1fr) auto; gap: 6px 12px; padding: 12px 14px; }
    .nm { grid-row: 1; grid-column: 1; }
    .grade { grid-row: 1; grid-column: 2; justify-self: end; }
    .ln { grid-column: 1 / -1; }
    .go { display: none; }
  }
</style>
