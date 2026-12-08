<!--
  Breadcrumbs: shows where a detail page is ("Research / Deep dives / Jupiter").
  The trail comes from the parents in the screens registry, or from the trail of a panel.
  It is a nav landmark named "Breadcrumb" with an ordered list.
  Each ancestor is a link. The last item is the page itself (aria-current="page", plain ink).
  Type: 12/16 medium in the UI face. Ancestors are muted and get a soft filled pill on hover.
  CSS draws the chevron separator, so screen readers do not read it.
  The crumbs step in from the left, one after the other (nav-unfold). Reduced motion: they show at once.
  Phone: the trail stays on one line. The middle crumbs ellipsize first.
  Props: items (Crumb[]: label, href?), label (landmark name, default "Breadcrumb").
-->
<script lang="ts" module>
  export type Crumb = { label: string; href?: string };
</script>

<script lang="ts">
  let { items, label = 'Breadcrumb' }: { items: Crumb[]; label?: string } = $props();
</script>

<nav class="crumbs" aria-label={label} data-component="Breadcrumbs">
  <ol>
    {#each items as c, i (i)}
      <li style:--i={i}>
        {#if c.href && i < items.length - 1}<a href={c.href}>{c.label}</a>{:else}<span aria-current="page">{c.label}</span>{/if}
      </li>
    {/each}
  </ol>
</nav>

<style>
  .crumbs { min-width: 0; }
  ol { display: flex; align-items: baseline; min-width: 0; margin: 0; padding: 0; list-style: none; font-family: var(--font-ui); font-size: var(--text-label); line-height: var(--text-label-lh); font-weight: 500; color: var(--fg-muted); }
  li { display: flex; align-items: baseline; min-width: 0; flex: 0 1 auto; }
  li:last-child { flex: 0 0 auto; max-width: 60%; }
  li + li::before { content: ""; flex: none; align-self: center; width: 5px; height: 5px; margin: 0 10px 0 8px; border-top: 1.5px solid var(--fg-muted); border-right: 1.5px solid var(--fg-muted); rotate: 45deg; opacity: 0.7; }
  a, span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  /* WCAG 2.5.8: a 24 px tall target around 16 px text. The line does not move, because the phone bell is close above. */
  a { position: relative; padding: 4px 6px; margin: -4px -6px; border-radius: var(--radius-control); color: var(--fg-muted); text-decoration: none; cursor: pointer; }
  @media (hover: hover) { a:hover { color: var(--fg); background: var(--bg-element-hover); } }
  [aria-current="page"] { color: var(--fg); }
  @media (prefers-reduced-motion: no-preference) {
    li { animation: nav-unfold var(--motion-fill) var(--ease-enter) both; animation-delay: calc(var(--i) * 40ms); }
  }
  @keyframes -global-nav-unfold { from { opacity: 0; translate: -6px -2px; } }
</style>
