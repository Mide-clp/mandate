<!--
  Breadcrumbs: where a detail page sits, from the screens registry's parents ("Research / Deep dives / Jupiter") or
  from a panel's own trail. A nav landmark named "Breadcrumb" holding an ordered list; every ancestor is a link, the
  last item is the page itself (aria-current="page", plain ink). Mono micro caps, the separator a thin slash drawn in
  CSS so screen readers never read it. Each crumb steps in from the left in turn (nav-unfold); reduced motion shows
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
  ol { display: flex; align-items: baseline; min-width: 0; margin: 0; padding: 0; list-style: none; font-family: var(--font-mono); font-size: var(--text-micro); line-height: var(--text-micro-lh); letter-spacing: var(--tracking-label); text-transform: uppercase; color: var(--fg-muted); }
  li { display: flex; align-items: baseline; min-width: 0; flex: 0 1 auto; }
  li:last-child { flex: 0 0 auto; max-width: 60%; }
  li + li::before { content: "/"; margin: 0 var(--size-2); color: var(--border-strong); }
  a, span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  /* WCAG 2.5.8: a 24 px tall target from 16 px text, without moving the line (the phone bar's bell sits close above) */
  a { position: relative; padding-block: 4px; margin-block: -4px; color: var(--fg-muted); text-decoration: none; cursor: pointer; }
  a::after { content: ""; position: absolute; left: 0; right: 0; bottom: 2px; height: 1px; background: currentColor; scale: 0 1; transform-origin: left; }
  @media (hover: hover) { a:hover { color: var(--fg); } a:hover::after { scale: 1 1; } }
  [aria-current="page"] { color: var(--fg); }
  @media (prefers-reduced-motion: no-preference) {
    a::after { transition: scale var(--motion-lift) var(--ease-studio); }
    li { animation: nav-unfold var(--motion-fill) var(--ease-enter) both; animation-delay: calc(var(--i) * 40ms); }
  }
  @keyframes -global-nav-unfold { from { opacity: 0; translate: -6px -2px; } }
</style>
