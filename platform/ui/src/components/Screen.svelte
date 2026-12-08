<!--
  Screen: the frame of a list screen. From top to bottom:
    the page head: the title as the page h1 at text.h1, and one muted line below it when mastMeta is given;
    the tab strip of the section when tabs are given (or a strip snippet in its place, such as a stage rail);
    the On this page map when parts are given;
    the regions of the screen, then children.
  Next to main is the inspector aside (the docked Inspector).
  Desk grid: minmax(0, 1fr), plus the width of the docked pane while a docked inspector is open. Hand: one column.
  A detail screen sets masthead={false} and puts its own PageHeader in the header snippet.
  The app sets document.title itself.
  Regions: the default regions are header, decision, note and list, in the answer order of the memo.
  Each is a snippet prop with that name.
  An app names its own regions with regions (a map of name to snippet, for example { clause, evidence, timeline }).
  order sets their order (names from the two sets). Regions that order does not name follow in the given order.
  Each region renders as section[data-region=<name>]. regionLabels gives its accessible name, if one is given.
  asideLabel is the landmark name of the aside (default "Inspector").
  The editorial Masthead (a dateline in the corner, a 2 px ink rule) is optional: masthead="dateline".
  masthead={false} removes the head.
  Props: id (data-screen), title, masthead (true | false | 'dateline'; default true, the plain page head), mastMeta,
  tabs ({ pages, current, section }), parts (On this page), main (false when the shell of the app already has the
  main landmark), regions, order, regionLabels, asideLabel; snippets header, strip, decision, note, list, children,
  inspector.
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
    /** The regions of the app, by name. */
    regions?: Record<string, Snippet | undefined>;
    /** Region order. Names not in the list follow in the given order. Default: header, decision, note, list, then the app regions. */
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
  /* The docked pane sets its width from its layout token (Inspector width). The column uses that width. */
  @media (width >= 1280px) {
    .screen:has(aside :global([data-inspector][data-state="open"])) { grid-template-columns: minmax(0, 1fr) auto; }
  }
</style>
