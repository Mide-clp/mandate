<!--
  SectionTabs: one section's pages as a strip under the masthead, like a newspaper's section index (replaces the
  Research-only strip). The pages come from the screens registry (sectionPages), so Records lists Researched, All new
  finds, All assets, Deep dives, AI sessions and Claims, and Activity lists Live, Activity log and System status (the
  Research stage pages carry the stage rail instead: Screen's strip).
  The current page in ink with a 2 px rule under it that slides from the page you came from (the rule's offset is
  kept between pages, then eased to the new tab); the rest muted, each with its count where the data exists
  (Records' from /api/research/counts). Phone: the strip scrolls sideways inside itself and keeps the current tab
  in view.
  Props: current (the page's screen id).
-->
<script lang="ts" module>
  /** Where the rule sat on the last page, so the next page's rule can travel from there. */
  let lastRule: { section: string; left: number; width: number } | null = null;
</script>

<script lang="ts">
  import { lineage, sectionPages } from '#lib/nav/screens';
  import { who } from '#lib/mandate/me.svelte';
  import { useNavCounts } from '#lib/nav/counts.svelte';
  let { current }: { current: string } = $props();
  const section = $derived(lineage(current)[0]?.id ?? current);
  const pages = $derived(sectionPages(section));
  const counts = useNavCounts(() => who.admin && (section === 'research' || section === 'researched'), () => true);
  let list = $state<HTMLUListElement>();
  let rule = $state<{ left: number; width: number } | null>(null);
  let travel = $state(false);

  $effect(() => {
    void current;
    if (!list) return;
    const a = list.querySelector<HTMLElement>('a[aria-current="page"]');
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
  <nav class="stabs" aria-label={`${pages[0].label} pages`} data-component="SectionTabs">
    <ul bind:this={list}>
      {#each pages as p (p.id)}
        <li><a href={p.path} aria-current={p.id === current ? 'page' : undefined}><span class="l">{p.navLabel ?? p.label}</span>{#if counts.current[p.id]}<span class="t-data c">{counts.current[p.id]}</span>{/if}</a></li>
      {/each}
      {#if rule}<li class="rule" class:travel aria-hidden="true" style:--x={`${rule.left}px`} style:--w={rule.width}></li>{/if}
    </ul>
  </nav>
{/if}

<style>
  .stabs { border-bottom: 1px solid var(--border-subtle); overflow-x: auto; scrollbar-width: none; }
  .stabs::-webkit-scrollbar { display: none; }
  ul { position: relative; display: flex; gap: var(--size-6); margin: 0; padding: 0; list-style: none; width: max-content; }
  a { position: relative; display: inline-flex; align-items: baseline; gap: 6px; height: var(--size-10); padding-top: var(--size-3); color: var(--fg-muted); text-decoration: none; white-space: nowrap; cursor: pointer; }
  @media (hover: hover) { a:hover { color: var(--fg); } }
  a[aria-current="page"] { color: var(--fg); font-weight: 500; }
  /* Hover hint: a faint rule draws under the tab you point at; the current tab's rule is the travelling one below. */
  a::after { content: ""; position: absolute; left: 0; right: 0; bottom: -1px; height: 2px; background: var(--fg); opacity: 0.3; scale: 0 1; transform-origin: left; }
  @media (hover: hover) { a:not([aria-current="page"]):hover::after { scale: 1 1; } }
  .rule { position: absolute; left: 0; bottom: -1px; width: 1px; height: 2px; background: var(--fg); transform-origin: left; translate: var(--x) 0; scale: var(--w) 1; pointer-events: none; }
  @media (prefers-reduced-motion: no-preference) {
    a::after { transition: scale var(--motion-fast) var(--ease-enter); }
    .rule.travel { transition: translate var(--motion-fill) var(--ease-studio), scale var(--motion-fill) var(--ease-studio); }
  }
  .c { color: var(--fg-muted); font-weight: 400; }
</style>
