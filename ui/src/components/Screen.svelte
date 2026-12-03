<!--
  Screen: the frame of a list screen (stack skill; shared by platform/ui, decision D23). The page head (the title as
  the page h1 at text.h1 and, when mastMeta is given, one muted line under it), then the section's tab strip when tabs are passed (or a strip snippet in its place, such as a
  stage rail), then the On this page map when parts are passed, then the screen's regions, then children, and, beside
  main, the inspector aside (the docked Inspector). Desk grid minmax(0, 1fr) plus the docked pane's own width (the
  Inspector's width token) while a docked inspector is open; one column on hand. A detail screen passes
  masthead={false} and brings its own PageHeader in the header snippet. The console writes document.title itself.
  Regions. The default regions are header, decision, note and list, in the memo's answer order, each passed as a
  snippet prop of that name (unchanged). An app names its own regions with regions (a map of name to snippet, e.g.
  { clause, evidence, timeline }) and sets their order with order (names from either set; regions not named in
  order follow in the order given). Each renders as section[data-region=<name>], with an accessible name from
  regionLabels when one is given. The aside's landmark name is asideLabel (default "Inspector").
  The editorial Masthead (dateline in the corner, a 2 px ink rule) is opt-in: masthead="dateline". masthead={false}
  drops the head.
  Props: id (data-screen), title, masthead (true | false | 'dateline'; default true, the plain page head), mastMeta, tabs ({ pages, current, section }), parts (On this
  page), main (false when the console's shell already holds the main landmark), regions, order, regionLabels,
  asideLabel; snippets header, strip, decision, note, list, children, inspector.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Masthead from './Masthead.svelte';
  import SectionTabs, { type SectionPage } from './SectionTabs.svelte';
  import OnThisPage, { type PagePart } from './OnThisPage.svelte';
  let { id, title, masthead = true, mastMeta, tabs, parts, main = true, header, strip, decision, note, list, children, inspector,
    regions, order, regionLabels, asideLabel = 'Inspector' }: {
    id: string; title: string; masthead?: boolean | 'dateline'; mastMeta?: string | string[];
    tabs?: { pages: SectionPage[]; current: string; section?: string; onselect?: (id: string) => void }; parts?: PagePart[]; main?: boolean;
    header?: Snippet; strip?: Snippet; decision?: Snippet; note?: Snippet; list?: Snippet; children?: Snippet; inspector?: Snippet;
    /** The app's own regions, by name. */
    regions?: Record<string, Snippet | undefined>;
    /** Region order; names not listed follow in the order given. Default: header, decision, note, list, then the app's. */
    order?: string[];
    regionLabels?: Record<string, string>; asideLabel?: string;
  } = $props();

  const metaLine = $derived(mastMeta === undefined ? '' : Array.isArray(mastMeta) ? mastMeta.join(' · ') : mastMeta);
  const DEFAULT_ORDER = ['header', 'decision', 'note', 'list'];
  const all = $derived<Record<string, Snippet | undefined>>({ header, decision, note, list, ...regions });
  const shown = $derived.by(() => {
    const names = [...(order ?? DEFAULT_ORDER), ...DEFAULT_ORDER, ...Object.keys(regions ?? {})];
    return [...new Set(names)].filter((n) => all[n]).map((n) => ({ name: n, render: all[n]! }));
  });
</script>

{#snippet body()}
  {#if masthead}<div class="mast">{#if masthead === 'dateline'}<Masthead {title} meta={mastMeta} />{:else}<header class="head" data-component="ScreenHead"><h1 class="t-title">{title}</h1>{#if metaLine}<p class="t-secondary meta">{metaLine}</p>{/if}</header>{/if}{#if strip}{@render strip()}{:else if tabs}<SectionTabs pages={tabs.pages} current={tabs.current} section={tabs.section ?? id} label={`${title} pages`} onselect={tabs.onselect} />{/if}</div>{/if}
  {#if parts?.length}<OnThisPage {parts} />{/if}
  {#each shown as r (r.name)}
    <section data-region={r.name} aria-label={regionLabels?.[r.name]}>{@render r.render()}</section>
  {/each}
  {@render children?.()}
{/snippet}

<div class="screen" data-screen={id} data-component="Screen">
  {#if main}
    <main class="col" aria-label="Content" id="content" tabindex="-1">{@render body()}</main>
  {:else}
    <div class="col">{@render body()}</div>
  {/if}
  {#if inspector}<aside data-region="inspector" aria-label={asideLabel}>{@render inspector()}</aside>{/if}
</div>

<style>
  .screen { display: grid; grid-template-columns: minmax(0, 1fr); align-items: start; }
  .col { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-section); min-width: 0; max-width: var(--layout-content-max); padding: var(--space-gutter) var(--space-gutter) var(--space-page); outline: none; }
  @media (width >= 640px) { .col { padding: var(--space-gutter-desk) var(--space-gutter-desk) var(--space-page); } }
  .mast { display: grid; gap: var(--size-4); }
  .head { display: grid; gap: var(--size-1); }
  .head h1 { margin: 0; }
  .meta { margin: 0; color: var(--fg-muted); }
  aside:empty { display: none; }
  /* The docked pane sets its own width from its layout token (Inspector width); the column follows it. */
  @media (width >= 1280px) {
    .screen:has(aside :global([data-inspector][data-state="open"])) { grid-template-columns: minmax(0, 1fr) auto; }
  }
</style>
