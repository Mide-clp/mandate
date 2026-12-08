<!--
  SectionTabs: the pages of one section as an underline tab strip below the page head.
  Each app gives its own pages. Text is 14/20, with a 1 px baseline and a count in a small filled badge.
  The current page is in ink, medium weight, with a 2 px rule below it.
  The rule slides from the page that you came from.
  The rule offset is kept between pages of the same section, then it eases to the new tab.
  The other tabs are muted, each with its count where the data exists.
  Phone: the strip scrolls horizontally inside itself and keeps the current tab in view.
  With onselect, the tabs are buttons (sub views on one page), not links.
  Props: pages ({ id, label, href?, count? }[]), current (the current page id), section (the memory key for the rule),
  label (the accessible name of the nav), onselect.
-->
<script lang="ts" module>
  /** The position of the rule on the last page. The rule on the next page moves from there. */
  let lastRule: { section: string; left: number; width: number } | null = null;
  export type SectionPage = { id: string; label: string; href?: string; count?: number | string | null };
</script>

<script lang="ts">
  let { pages, current, section = 'section', label = 'Section pages', onselect }: {
    pages: SectionPage[]; current: string; section?: string; label?: string; onselect?: (id: string) => void;
  } = $props();
  let list = $state<HTMLUListElement>();
  let rule = $state<{ left: number; width: number } | null>(null);
  let travel = $state(false);

  $effect(() => {
    void current;
    void pages.length;
    if (!list) return;
    const a = list.querySelector<HTMLElement>('[aria-current="page"]');
    if (!a) return;
    const here = { left: a.offsetLeft, width: a.offsetWidth };
    const from = lastRule && lastRule.section === section ? lastRule : null;
    lastRule = { section, ...here };
    a.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
    if (from && (from.left !== here.left || from.width !== here.width)) {
      rule = from; travel = false;
      requestAnimationFrame(() => requestAnimationFrame(() => { travel = true; rule = here; }));
    } else rule = here;
  });
</script>

{#if pages.length > 1}
  <nav class="stabs" aria-label={label} data-component="SectionTabs">
    <ul bind:this={list}>
      {#each pages as p (p.id)}
        <li>
          {#if onselect}
            <button type="button" class="tab" aria-current={p.id === current ? 'page' : undefined} onclick={() => onselect(p.id)}><span class="l">{p.label}</span>{#if p.count !== undefined && p.count !== null}<span class="t-data c">{p.count}</span>{/if}</button>
          {:else}
            <a class="tab" href={p.href} aria-current={p.id === current ? 'page' : undefined}><span class="l">{p.label}</span>{#if p.count !== undefined && p.count !== null}<span class="t-data c">{p.count}</span>{/if}</a>
          {/if}
        </li>
      {/each}
      {#if rule}<li class="rule" class:travel aria-hidden="true" style:--x={`${rule.left}px`} style:--w={rule.width}></li>{/if}
    </ul>
  </nav>
{/if}

<style>
  .stabs { border-bottom: 1px solid var(--border-subtle); overflow-x: auto; scrollbar-width: none; }
  .stabs::-webkit-scrollbar { display: none; }
  ul { position: relative; display: flex; gap: var(--size-5); margin: 0; padding: 0; list-style: none; width: max-content; }
  .tab { position: relative; display: inline-flex; align-items: center; gap: 6px; height: var(--size-10); padding: 0 2px; border: 0; background: none; font: inherit; color: var(--fg-muted); text-decoration: none; white-space: nowrap; cursor: pointer; }
  @media (hover: hover) { .tab:hover { color: var(--fg); } }
  .tab[aria-current="page"] { color: var(--fg); font-weight: 500; }
  /* Hover hint: a faint rule draws below the tab under the pointer. The rule of the current tab is the moving rule below. */
  .tab::after { content: ""; position: absolute; left: 0; right: 0; bottom: -1px; height: 2px; background: var(--fg); opacity: 0.3; scale: 0 1; transform-origin: left; }
  @media (hover: hover) { .tab:not([aria-current="page"]):hover::after { scale: 1 1; } }
  .rule { position: absolute; left: 0; bottom: -1px; width: 1px; height: 2px; background: var(--fg); transform-origin: left; translate: var(--x) 0; scale: var(--w) 1; pointer-events: none; }
  @media (prefers-reduced-motion: no-preference) {
    .tab::after { transition: scale var(--motion-fast) var(--ease-enter); }
    .rule.travel { transition: translate var(--motion-fill) var(--ease-studio), scale var(--motion-fill) var(--ease-studio); }
  }
  .c { display: inline-flex; align-items: center; height: 18px; padding: 0 6px; border-radius: var(--radius-sm); background: var(--bg-element); color: var(--fg-muted); font-size: var(--text-label); line-height: var(--text-label-lh); font-weight: 500; }
  .tab[aria-current="page"] .c { color: var(--fg); }
</style>
