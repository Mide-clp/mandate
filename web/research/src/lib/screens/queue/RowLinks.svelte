<!--
  RowLinks: the pages behind a queue row, in one quiet line: the asset, the deep dive, the AI session. Only the ones
  the job has are printed; none prints nothing. Each is a real link (Tab reaches it; the name says where it goes).
  Props: links (QueueLinks).
-->
<script lang="ts">
  import type { QueueLinks } from './api';
  let { links }: { links: QueueLinks } = $props();
  const items = $derived([
    links.asset ? { href: links.asset, label: 'Asset' } : null,
    links.deep_dive ? { href: links.deep_dive, label: 'Deep dive' } : null,
    links.session ? { href: links.session, label: 'AI session' } : null,
  ].filter((x): x is { href: string; label: string } => !!x));
</script>

{#if items.length}
  <p class="links t-secondary" data-component="RowLinks">
    {#each items as l (l.href)}<a class="l" href={l.href}>{l.label}</a>{/each}
  </p>
{/if}

<style>
  .links { display: flex; flex-wrap: wrap; gap: 0 var(--size-3); margin: var(--size-1) 0 0; }
  .l { color: var(--fg-muted); text-decoration: underline 1px; text-underline-offset: 3px; }
  @media (hover: hover) { .l:hover { color: var(--fg); } }
</style>
