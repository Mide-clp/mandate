<!--
  PageHeader: the detail-screen header that replaces the masthead. A 2 px ink
  rule (the one per page), the entity name alone at text.h1, an identity line with middle dots, at most three
  actions right-aligned, 64 tall. List screens have no page header; the top bar carries their title.
  Above the title, the breadcrumb trail from the screens registry (crumbsFor) when the route passes one.
  Props: title (entity name only), meta (middle dots), actions (Action[], max 3; throws in dev past 3), crumbs (Crumb[]),
  mark (optional snippet: a small identity mark left of the title, 48 px, the asset page's medallion).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Button from './Button.svelte';
  import Breadcrumbs from './Breadcrumbs.svelte';
  import type { Action } from './types';
  import type { Crumb } from '#lib/nav/screens';
  let { title, meta, actions = [], crumbs, back, mark }: { title: string; meta: string; actions?: Action[]; crumbs?: Crumb[]; /** The way back, as a plain link above the title. */ back?: { label: string; href: string }; mark?: Snippet } = $props();
  $effect.pre(() => { if (import.meta.env.DEV && actions.length > 3) throw new Error(`PageHeader takes at most 3 actions, got ${actions.length}`); });
</script>

<header class="ph" data-component="PageHeader">
  <div class="lead">
    {#if mark}<div class="mark">{@render mark()}</div>{/if}
    <div class="text">
      {#if back}<a class="back t-secondary" href={back.href}><span aria-hidden="true">←</span> {back.label}</a>{:else if crumbs?.length}<Breadcrumbs items={crumbs} />{/if}
      <h1 class="t-title">{title}</h1>
      <p class="t-secondary meta">{meta}</p>
    </div>
  </div>
  {#if actions.length}
    <div class="actions">
      {#each actions.slice(0, 3) as a (a.label)}
        <Button variant={a.variant === 'primary' ? 'primary' : 'neutral'} pending={a.pending} pendingLabel={a.pendingLabel} unavailable={a.unavailable} onclick={a.onclick}>{a.label}</Button>
      {/each}
    </div>
  {/if}
</header>

<style>
  .ph { display: flex; align-items: center; justify-content: space-between; gap: var(--size-4); min-height: var(--size-16); padding: var(--size-4) 0; border-top: 2px solid var(--border-strong); }
  .back { display: inline-block; padding: 13px 0; margin: -13px 0; color: var(--fg-muted); text-decoration: underline; text-underline-offset: 3px; }
  .back:hover { color: var(--fg); }
  .lead { display: flex; align-items: flex-end; gap: var(--size-3); min-width: 0; }
  .mark { flex: none; padding-bottom: 2px; }
  .text { display: grid; gap: var(--size-1); min-width: 0; overflow-wrap: anywhere; }
  .meta { color: var(--fg-muted); }
  /* With a mark on a phone, the verbs take their own row under the name so the title keeps its width. */
  @media (width < 640px) { .ph:has(.mark) { flex-wrap: wrap; align-items: flex-start; } .ph:has(.mark) .actions { flex: 1 1 100%; justify-content: start; } }
  .actions { display: grid; grid-auto-flow: column; align-items: center; gap: var(--size-2); flex: none; }
</style>
