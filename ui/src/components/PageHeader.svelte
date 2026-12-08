<!--
  PageHeader: the header of a detail screen. It replaces the page head. It is 64 tall.
  It shows the entity name only at text.h1, an identity line with middle dots, and up to three actions on the right.
  When the route gives a breadcrumb trail, the trail is above the title.
  List screens have no page header. The top bar has their title.
  Props: title (entity name only), meta (middle dots), actions (Action[], max 3; throws in dev for more than 3),
  crumbs (Crumb[]), mark (an optional snippet: a small 48 px identity mark on the left of the title, such as the asset medallion).
-->
<script lang="ts" module>
  export type Action = { label: string; onclick: () => void; variant?: 'primary' | 'secondary'; pending?: boolean; pendingLabel?: string; unavailable?: string; orb?: boolean };
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import Button from './Button.svelte';
  import Breadcrumbs from './Breadcrumbs.svelte';
  import type { Crumb } from './Breadcrumbs.svelte';
  let { title, meta, actions = [], crumbs, mark }: { title: string; meta: string; actions?: Action[]; crumbs?: Crumb[]; mark?: Snippet } = $props();
  $effect.pre(() => { if (import.meta.env.DEV && actions.length > 3) throw new Error(`PageHeader takes at most 3 actions, got ${actions.length}`); });
</script>

<header class="ph" data-component="PageHeader">
  <div class="lead">
    {#if mark}<div class="mark">{@render mark()}</div>{/if}
    <div class="text">
      {#if crumbs?.length}<Breadcrumbs items={crumbs} />{/if}
      <h1 class="t-title">{title}</h1>
      <p class="t-secondary meta">{meta}</p>
    </div>
  </div>
  {#if actions.length}
    <div class="actions">
      {#each actions.slice(0, 3) as a (a.label)}
        <Button variant={a.variant === 'primary' ? 'primary' : 'neutral'} pending={a.pending} pendingLabel={a.pendingLabel} unavailable={a.unavailable} orb={a.orb} onclick={a.onclick}>{a.label}</Button>
      {/each}
    </div>
  {/if}
</header>

<style>
  .ph { display: flex; align-items: center; justify-content: space-between; gap: var(--size-4); min-height: var(--size-16); padding: var(--size-4) 0; }
  .lead { display: flex; align-items: flex-end; gap: var(--size-3); min-width: 0; }
  .mark { flex: none; padding-bottom: 2px; }
  .text { display: grid; gap: var(--size-1); min-width: 0; }
  .meta { color: var(--fg-muted); }
  /* With a mark on a phone, the verbs go on a row below the name. Thus the title keeps its width. */
  @media (width < 640px) { .ph:has(.mark) { flex-wrap: wrap; align-items: flex-start; } .ph:has(.mark) .actions { flex: 1 1 100%; justify-content: start; } }
  .actions { display: grid; grid-auto-flow: column; align-items: center; gap: var(--size-2); flex: none; }
</style>
