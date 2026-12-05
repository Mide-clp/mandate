<!--
  Sidebar (layout and headers skills): paper, one hairline on the right, 240 expanded or 48 rail. The sections come
  from the screens registry as a tree two levels deep (navTree): a section row, and under it its pages with their
  counts. The section you are inside opens by itself; the others open and close on their chevron (aria-expanded),
  and the choice holds while you move around. The current page has the 12 percent selected layer and a 2 px ink bar
  on its left edge; the section holding it reads in ink. Home carries the Needs you count as an ink pill (never the
  danger hue; aria-hidden, the link text carries "n need you").
  Rail: each section is one glyph; a section with pages shows them in a small flyout on hover or keyboard focus (the
  flyout's links follow the glyph in the tab order, Escape folds it away); a single page shows a plain tooltip with
  its chord. Footer: the theme switch, the "Paper trading" reminder, the collapse item (also mod+B). Width never
  animates; children unfold with nav-unfold, the flyout pops with nav-fly (reduced motion: they simply appear).
  Props: rail, current (section id), screen (current screen id), needsYou, signoff (finds waiting for sign-off: a count
  on Research and on its Sign-off page), ontoggle.
-->
<script lang="ts">
  import { SvelteSet } from 'svelte/reactivity';
  import { navTree, lineage } from '#lib/nav/screens';
  import { useNavCounts } from '#lib/nav/counts.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import Kbd from '#lib/components/Kbd.svelte';
  import Tip from '#lib/components/tips/Tip.svelte';
  import { theme } from '#lib/theme.svelte';
  let { rail, current, screen, needsYou = 0, signoff = 0, ontoggle }: { rail: boolean; current?: string; screen?: string; needsYou?: number; signoff?: number; ontoggle: () => void } = $props();
  const signoffCount = $derived(signoff > 9 ? '9+' : String(signoff));
  const tree = navTree();
  const count = $derived(needsYou > 9 ? '9+' : String(needsYou));
  // Counts are read from the cache only: the section's own tab strip fetches them, the sidebar never adds a request.
  const counts = useNavCounts(() => false);
  /** Every screen on the way from the section to the current page (a detail screen keeps its list lit). */
  const trail = $derived(new Set(screen ? lineage(screen).map((s) => s.id) : []));
  /** Sections the operator opened or closed by hand; the current section is open unless closed by hand. */
  const opened = new SvelteSet<string>();
  const closed = new SvelteSet<string>();
  const isOpen = (id: string) => (id === current ? !closed.has(id) : opened.has(id));
  function toggle(id: string) {
    if (isOpen(id)) { opened.delete(id); closed.add(id); } else { closed.delete(id); opened.add(id); }
  }
  /** The rail flyout Escape folded away; it returns on the next hover or focus. */
  let folded = $state<string | null>(null);
  const label = (s: { label: string; navLabel?: string }) => s.navLabel ?? s.label;
  /** Rail flyout keys: Escape folds the open flyout and returns focus to its glyph; pointing or focusing again
   * brings it back. Listeners on the list item, so focus anywhere inside the flyout counts. */
  const flyout = (id: string, has: boolean) => (node: HTMLElement) => {
    if (!has) return;
    const key = (e: KeyboardEvent) => { if (rail && e.key === 'Escape') { e.stopPropagation(); folded = id; node.querySelector<HTMLElement>('a.item')?.focus(); } };
    const enter = () => { if (folded === id) folded = null; };
    const out = (e: FocusEvent) => { if (!node.contains(e.relatedTarget as Node) && folded === id) folded = null; };
    node.addEventListener('keydown', key);
    node.addEventListener('pointerenter', enter);
    node.addEventListener('focusout', out);
    return () => { node.removeEventListener('keydown', key); node.removeEventListener('pointerenter', enter); node.removeEventListener('focusout', out); };
  };
</script>

<nav class="sidebar" class:rail aria-label="Sections" data-component="Sidebar">
  <a class="brand" href="/" aria-label="Mandate, home">
    <svg viewBox="0 0 24 24" role="presentation" focusable="false" class="mark"><rect x="3" y="3" width="18" height="18" rx="1" /><path d="M3 9h18M9 9v12M13 13h5M13 17h5" /></svg>
    {#if !rail}<span class="brand-text"><span class="brand-name">Mandate</span><span class="brand-sub">Research desk</span></span>{/if}
  </a>
  <ul class="items">
    {#each tree as { screen: s, children } (s.id)}
      {@const open = !rail && children.length > 0 && isOpen(s.id)}
      {@const inside = current === s.id}
      <li class="sec" data-section={s.id} data-folded={folded === s.id ? '' : undefined} {@attach flyout(s.id, children.length > 0)}>
        <div class="row">
          {#snippet link(tp: Record<string, unknown>)}
            <a {...tp} href={s.path} class="item" class:inside aria-current={screen === s.id ? 'page' : undefined}
              aria-label={rail ? s.label : undefined} data-shortcut={rail && s.chord ? `g ${s.chord.toLowerCase()}` : undefined}>
              <Glyph name={s.glyph!} size={20} />
              {#if !rail}<span class="t-body name">{s.label}</span>{/if}
              {#if s.id === 'home' && needsYou > 0}<span class="count t-micro" class:dot={rail} aria-hidden="true">{count}</span><span class="sr-only">, {needsYou} action item{needsYou === 1 ? '' : 's'}</span>{/if}
              {#if s.id === 'research' && signoff > 0}<span class="count t-micro wait" class:dot={rail} aria-hidden="true" data-signoff-count>{signoffCount}</span><span class="sr-only">, {signoff} wait{signoff === 1 ? 's' : ''} for research approval</span>{/if}
            </a>
          {/snippet}
          {#if rail && !children.length}
            <Tip text={`Go to ${s.label}`} kbd={s.chord ? `g ${s.chord.toLowerCase()}` : undefined} side="right">{#snippet trigger(tp)}{@render link(tp)}{/snippet}</Tip>
          {:else}{@render link({})}{/if}
          {#if !rail && children.length}
            <button type="button" class="chev" aria-expanded={open} aria-controls={`nav-${s.id}`} aria-label={`${open ? 'Hide' : 'Show'} ${s.label} pages`} onclick={() => toggle(s.id)}>
              <Glyph name="chevron-right" size={16} />
            </button>
          {/if}
        </div>
        {#if children.length && (open || rail)}
          {@const pages = rail ? [s, ...children] : children}
          <ul id={`nav-${s.id}`} class={rail ? 'fly' : 'kids'} aria-label={`${s.label} pages`}>
            {#if rail}<li class="fly-head t-label" aria-hidden="true">{s.label}{#if s.chord}<Kbd keys={`g ${s.chord.toLowerCase()}`} />{/if}</li>{/if}
            {#each pages as c, i (c.id)}
              <li style:--i={i}>
                <a href={c.path} class="kid" aria-current={screen === c.id ? 'page' : undefined} data-trail={screen !== c.id && trail.has(c.id) ? '' : undefined}>
                  <span class="t-secondary kname">{label(c)}</span>
                  {#if c.id === 'signoff' && signoff > 0}<span class="count t-micro wait" aria-hidden="true">{signoffCount}</span><span class="sr-only">, {signoff} waiting</span>
                  {:else if counts.current[c.id]}<span class="t-data kn">{counts.current[c.id]}</span>{/if}
                </a>
              </li>
            {/each}
          </ul>
        {/if}
      </li>
    {/each}
  </ul>
  <div class="foot">
    <button type="button" class="item" aria-pressed={theme.resolved === 'night'} aria-label={rail ? (theme.resolved === 'night' ? 'Switch to paper' : 'Switch to night') : undefined} onclick={() => theme.toggle()}>
      <Glyph name={theme.resolved === 'night' ? 'sun' : 'moon'} size={20} />
      {#if !rail}<span class="t-body name">{theme.resolved === 'night' ? 'Paper' : 'Night'}</span>{/if}
    </button>
    {#if !rail}<p class="t-label mode">Paper trading</p>{/if}
    <Tip text={rail ? 'Expand sidebar' : 'Collapse sidebar'} kbd="mod+b" side="right">
      {#snippet trigger(tp)}
        <button {...tp} type="button" class="item" aria-label={rail ? 'Expand sidebar' : 'Collapse sidebar'} aria-expanded={!rail} onclick={ontoggle} data-shortcut="mod+b">
          <Glyph name={rail ? 'panel-left' : 'panel-left-close'} size={20} />
          {#if !rail}<span class="t-body name">Collapse</span>{/if}
        </button>
      {/snippet}
    </Tip>
  </div>
</nav>

<style>
  .sidebar { position: sticky; top: 0; display: flex; flex-direction: column; gap: var(--size-6); width: var(--layout-sidebar); height: 100dvh; padding: var(--space-nav); background: var(--bg-app); border-right: 1px solid var(--border-subtle); z-index: var(--z-sidebar); flex: none; }
  .sidebar.rail { width: var(--layout-rail); padding: var(--space-nav) var(--size-1); }
  .items { display: grid; gap: var(--size-1); flex: 1; align-content: start; overflow-y: auto; scrollbar-width: none; }
  .rail .items { overflow: visible; }
  .brand { display: flex; align-items: center; gap: var(--size-3); padding: var(--size-1) var(--size-2) 0; color: var(--fg); text-decoration: none; }
  .mark { width: 20px; height: 20px; flex: none; fill: none; stroke: currentColor; stroke-width: 1.5; }
  .brand-text { display: grid; }
  .brand-name { font-weight: 500; letter-spacing: var(--tracking-h2); }
  .brand-sub { font-family: var(--font-mono); font-size: var(--text-micro); line-height: var(--text-micro-lh); letter-spacing: var(--tracking-label); text-transform: uppercase; color: var(--fg-muted); }
  .foot { display: grid; gap: var(--size-1); }
  .mode { padding: var(--size-2) var(--size-2) var(--size-1); color: var(--fg-muted); }
  .sec { position: relative; }
  .row { position: relative; display: flex; align-items: center; }
  .item { position: relative; display: flex; align-items: center; gap: var(--size-3); width: 100%; height: var(--row-nav); padding: 0 var(--size-2); color: var(--fg-muted); border-radius: var(--radius-md); cursor: pointer; text-align: left; }
  /* Hover (system v2): ink text, the glyph steps 2 px right, the film; the current item's bar draws from its centre. */
  @media (hover: hover) { .item:hover { color: var(--fg); } .item:hover > :global(.glyph) { translate: 2px 0; } }
  .item:active > :global(.glyph) { scale: 0.92; }
  .item[aria-current="page"], .item.inside { color: var(--fg); font-weight: 500; }
  button.item { cursor: pointer; color: var(--fg-muted); }
  .item::after, .kid::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: currentColor; opacity: 0; pointer-events: none; transition: opacity var(--motion-fast) var(--ease-in-place); }
  @media (hover: hover) { .item:hover::after, .kid:hover::after { opacity: var(--layer-hover); } }
  .item[aria-current="page"]::after, .kid[aria-current="page"]::after { opacity: var(--layer-selected); }
  .rail .item.inside::after { opacity: var(--layer-selected); }
  @media (hover: hover) { .item[aria-current="page"]:hover::after { opacity: var(--layer-selected-active); } }
  .item[aria-current="page"]::before, .kid[aria-current="page"]::before, .rail .item.inside::before { content: ""; position: absolute; left: 0; top: var(--size-1); bottom: var(--size-1); width: 2px; background: var(--sidebar-bar-current); }
  @media (prefers-reduced-motion: no-preference) {
    .item > :global(.glyph) { transition: translate var(--motion-lift) var(--ease-studio), scale var(--motion-fast) var(--ease-enter); }
    .item[aria-current="page"]::before, .kid[aria-current="page"]::before { animation: bar-draw var(--motion-lift) var(--ease-studio) both; }
  }
  @keyframes -global-bar-draw { from { scale: 1 0; } }
  .name { flex: 1; }
  .count { min-width: var(--size-4); height: var(--size-4); padding: 0 5px; display: inline-flex; align-items: center; justify-content: center; border-radius: var(--radius-pill); background: var(--fg); color: var(--bg-app); font-weight: 500; }
  .count.dot { position: absolute; top: 0; right: 0; }
  /* Finds waiting for sign-off (0032): the decision colour, so it reads apart from the plain counts. */
  .count.wait { background: var(--bg-warning); color: var(--fg-warning-strong); }
  /* The chevron sits over the row's right edge, a 32 px target of its own; it turns a quarter when open. */
  .chev { position: absolute; right: 0; display: inline-flex; align-items: center; justify-content: center; width: var(--size-8); height: var(--row-nav); color: var(--fg-muted); border-radius: var(--radius-md); cursor: pointer; }
  @media (hover: hover) { .chev:hover { color: var(--fg); } }
  .chev > :global(.glyph) { transition: rotate var(--motion-fast) var(--ease-studio); }
  .chev[aria-expanded="true"] > :global(.glyph) { rotate: 90deg; }
  /* Children: a hairline spine under the section glyph, each page a 28 px row, the count right in mono. */
  .kids { position: relative; display: grid; gap: 2px; margin: 2px 0 var(--size-1) var(--size-4); padding-left: var(--size-3); border-left: 1px solid var(--border-subtle); }
  .kid { position: relative; display: flex; align-items: baseline; justify-content: space-between; gap: var(--size-2); min-height: var(--row-tool); padding: var(--size-1) var(--size-2); border-radius: var(--radius-md); color: var(--fg-muted); text-decoration: none; cursor: pointer; }
  @media (hover: hover) { .kid:hover { color: var(--fg); } }
  .kid[aria-current="page"], .kid[data-trail] { color: var(--fg); }
  .kid[aria-current="page"] .kname { font-weight: 500; }
  .kid[data-trail] .kname { text-decoration: underline; text-decoration-color: var(--border); text-underline-offset: 3px; }
  .kn { color: var(--fg-muted); }
  @media (prefers-reduced-motion: no-preference) {
    .kids > li { animation: nav-unfold var(--motion-base) var(--ease-enter) both; animation-delay: calc(var(--i) * 28ms); }
  }
  @keyframes -global-nav-unfold { from { opacity: 0; translate: -6px -2px; } }
  /* Rail flyout: a small card to the right of the glyph, shown on hover or focus within the section, never on a
   * section the operator folded with Escape. */
  .fly { position: absolute; left: calc(100% + var(--size-1)); top: calc(var(--size-1) * -1); z-index: var(--z-popover); display: grid; gap: 2px; min-width: 200px; padding: var(--size-1); border: 1px solid var(--border-subtle); border-radius: var(--radius-lg); background: var(--bg-popover); box-shadow: var(--shadow-ambient); visibility: hidden; opacity: 0; }
  .sec:hover > .fly, .sec:focus-within > .fly { visibility: visible; opacity: 1; }
  .sec[data-folded] > .fly { visibility: hidden; opacity: 0; }
  @media (prefers-reduced-motion: no-preference) { .sec:hover > .fly, .sec:focus-within > .fly { animation: nav-fly var(--motion-base) var(--ease-enter) both; } }
  @keyframes -global-nav-fly { from { opacity: 0; translate: -4px 0; scale: 0.98; } }
  .fly-head { display: flex; align-items: center; justify-content: space-between; gap: var(--size-3); padding: var(--size-1) var(--size-2); color: var(--fg-muted); }
</style>
