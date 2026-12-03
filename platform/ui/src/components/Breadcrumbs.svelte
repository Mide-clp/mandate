<!--
  Breadcrumbs: where a detail page sits, from the screens registry's parents ("Research / Deep dives / Jupiter") or
  from a panel's own trail. A nav landmark named "Breadcrumb" holding an ordered list; every ancestor is a link, the
  last item is the page itself (aria-current="page", plain ink). BoardUI breadcrumb: 12/16 medium in the UI face,
  muted ancestors that take a soft filled pill on hover, a chevron separator drawn in CSS so screen readers never read it. Each crumb steps in from the left in turn (nav-unfold); reduced motion shows
  them at once. Phone: the trail keeps one line and the middle crumbs ellipsize first.
  Shared by platform/ui (decision D23).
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
  /* WCAG 2.5.8: a 24 px tall target from 16 px text, without moving the line (the phone bar's bell sits close above) */
  a { position: relative; padding: 4px 6px; margin: -4px -6px; border-radius: var(--radius-control); color: var(--fg-muted); text-decoration: none; cursor: pointer; }
  @media (hover: hover) { a:hover { color: var(--fg); background: var(--bg-element-hover); } }
  [aria-current="page"] { color: var(--fg); }
  @media (prefers-reduced-motion: no-preference) {
    li { animation: nav-unfold var(--motion-fill) var(--ease-enter) both; animation-delay: calc(var(--i) * 40ms); }
  }
  @keyframes -global-nav-unfold { from { opacity: 0; translate: -6px -2px; } }
</style>
