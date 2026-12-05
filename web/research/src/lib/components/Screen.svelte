<!--
  Screen: the shell of every screen (stack skill). The only file containing data-region. Publishes its title to the shell
  (the layout writes document.title), then <div data-screen> holding <main aria-label="Content"> with one section per region in the memo's answer order
  (header when passed, decision, note, list) and, beside main, the inspector aside (the layout skill's frame pane).
  Desk grid minmax(0, 1fr) plus the inspector width while a docked inspector is open; one column on hand.
  Every list screen opens with the Masthead (title, dateline, 2 px rule); a detail screen passes masthead={false} and
  brings its own PageHeader in the header snippet. Under the masthead, the section's tab strip (SectionTabs) lists the
  section's sibling pages from the screens registry whenever the section has more than one.
  A long page passes `views` to add the On this page map (its parts are the screen's rows in lib/nav/views.ts).
  A section whose pages are steps of one flow passes `strip` (the Research stage rail): it takes the tab strip's place
  under the masthead, so the pages are reached from the flow itself.
  A platform page (decision D37) passes `platform`: the masthead speaks for every app and no research section strip
  shows (the platform layout's bar carries the platform pages).
  Props: id (a screens.ts id), title, masthead (default true), mastMeta (extra dateline item), views, platform; snippets header?,
  strip?, decision, note, list, inspector.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { screenTitle } from '#lib/nav/title.svelte';
  import Masthead from './Masthead.svelte';
  import SectionTabs from './SectionTabs.svelte';
  import OnThisPage from './OnThisPage.svelte';
  let { id, title, masthead = true, mastMeta, views = false, platform = false, header, strip, decision, note, list, inspector }:
    { id: string; title: string; masthead?: boolean; mastMeta?: string; views?: boolean; platform?: boolean; header?: Snippet; strip?: Snippet; decision: Snippet; note: Snippet; list: Snippet; inspector: Snippet } = $props();
  // One writer of document.title: +layout.svelte composes {state} · {title} · Mandate from what Screen publishes.
  $effect(() => { screenTitle.set(title); return () => screenTitle.clear(); });
</script>

<div class="screen" data-screen={id} data-component="Screen" data-platform={platform ? 'true' : undefined}>
  <main aria-label="Content" id="content" tabindex="-1">
    {#if masthead}<div class="mast"><Masthead {title} meta={mastMeta} {platform} />{#if strip}{@render strip()}{:else if !platform}<SectionTabs current={id} />{/if}</div>{/if}
    {#if views}<OnThisPage screen={id} />{/if}
    {#if header}<section data-region="header">{@render header()}</section>{/if}
    <section data-region="decision">{@render decision()}</section>
    <section data-region="note">{@render note()}</section>
    <section data-region="list">{@render list()}</section>
  </main>
  <aside data-region="inspector" aria-label="Inspector">{@render inspector()}</aside>
</div>

<style>
  .screen { display: grid; grid-template-columns: minmax(0, 1fr); align-items: start; }
  main { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-section); min-width: 0; max-width: var(--layout-content-max); padding: var(--space-gutter) var(--space-gutter) var(--space-page); outline: none; }
  @media (--bp-sm) { main { padding: var(--space-gutter-desk) var(--space-gutter-desk) var(--space-page); } }
  .mast { display: grid; gap: var(--size-3); }
  aside:empty { display: none; }
  @media (--bp-wide) {
    .screen:has(aside :global([data-inspector][data-state="open"])) { grid-template-columns: minmax(0, 1fr) var(--layout-inspector); }
  }
  @media (--bp-xwide) {
    .screen:has(aside :global([data-inspector][data-state="open"])) { grid-template-columns: minmax(0, 1fr) var(--layout-inspector-wide); }
  }
</style>
