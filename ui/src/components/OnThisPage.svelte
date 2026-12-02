<!--
  OnThisPage: a slim map of a long page's parts that follows your scroll (scrollspy). The parts are the screen's
  headings the page passes in (parts). Desk: a sticky rail
  under the top bar, "On this page" then each part; the part you are reading is in ink with a 2 px rule that glides
  under it, and a hairline along the bottom fills with how far down the page you are. Phone: one sticky button
  naming the current part opens a small jump menu. Choosing a part lands on its heading (jumpTo: scroll, focus, one
  ring). Parts whose heading is not on the page (yet) are left out. Reduced motion: no glide, no smooth scroll.
  Looks (the asset page redesign, 18 Oct 2026): `strip` is the above; `rail` is a numbered outline down the left of a
  long read (desk), each part with its number, the current part in ink with a 2 px rule that glides down beside it,
  an optional flag per part (`flags`: a red mark for a broken thesis, an amber one for at risk) and the read progress
  as a bar at its foot; `button` is the phone jump button alone, not sticky, for a bar that holds it (the asset page's
  summary bar), opening the same menu.
  Shared by platform/ui (decision D23): the page passes its parts ({ anchor, label }, the ids of its headings).
  Props: parts, look ('strip' | 'rail' | 'button'), flags (anchor to 'danger' | 'warn').
-->
<script lang="ts" module>
  export type PagePart = { anchor: string; label: string };
</script>

<script lang="ts">
  import { untrack } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { jumpTo } from './jump';
  import Glyph from './Glyph.svelte';
  let { parts: all, look = 'strip', flags = {} }: { parts: PagePart[]; look?: 'strip' | 'rail' | 'button'; flags?: Record<string, 'danger' | 'warn'> } = $props();
  const desk = new MediaQuery('(width >= 1024px)');
  let present = $state<string[]>([]);
  let current = $state<string | null>(null);
  let progress = $state(0);
  let menu = $state(false);
  let list = $state<HTMLOListElement>();
  let rule = $state<{ left: number; width: number } | null>(null);
  let vrule = $state<{ top: number; height: number } | null>(null);
  let rail = $state<HTMLOListElement>();
  const parts = $derived(all.filter((v) => present.includes(v.anchor)));
  const currentLabel = $derived(parts.find((p) => p.anchor === current)?.label ?? parts[0]?.label ?? '');

  function measure() {
    present = all.filter((v) => document.getElementById(v.anchor)).map((v) => v.anchor);
    const line = (desk.current ? 80 : 96) + 40;
    let at: string | null = null;
    for (const id of present) { const el = document.getElementById(id); if (el && el.getBoundingClientRect().top <= line) at = id; }
    current = at ?? present[0] ?? null;
    const max = document.documentElement.scrollHeight - innerHeight;
    progress = max > 0 ? Math.min(1, Math.max(0, scrollY / max)) : 0;
  }
  $effect(() => {
    void all;
    let raf = 0;
    const on = () => { cancelAnimationFrame(raf); raf = requestAnimationFrame(measure); };
    untrack(measure);
    // Headings arrive with the page's data, so the map looks again whenever the page grows.
    const ro = new ResizeObserver(on);
    ro.observe(document.body);
    addEventListener('scroll', on, { passive: true });
    addEventListener('resize', on);
    return () => { ro.disconnect(); removeEventListener('scroll', on); removeEventListener('resize', on); cancelAnimationFrame(raf); };
  });
  $effect(() => {
    void current; void parts.length;
    const a = list?.querySelector<HTMLElement>('a[aria-current="true"]');
    rule = a ? { left: a.offsetLeft, width: a.offsetWidth } : null;
    const r = rail?.querySelector<HTMLElement>('a[aria-current="true"]');
    vrule = r ? { top: r.offsetTop, height: r.offsetHeight } : null;
  });
  function pick(e: MouseEvent, id: string) {
    e.preventDefault();
    menu = false;
    current = id;
    history.replaceState(history.state, '', `#${id}`);
    jumpTo(id);
  }
</script>

{#if parts.length > 1 && look === 'rail'}
  <nav class="rail" aria-label="On this page" data-component="OnThisPage" data-look="rail" style:--p={progress}>
    <span class="t-label k" aria-hidden="true">On this page</span>
    <ol bind:this={rail}>
      {#each parts as p, i (p.anchor)}
        <li><a href={`#${p.anchor}`} aria-current={p.anchor === current ? 'true' : undefined} onclick={(e) => pick(e, p.anchor)}>
          <span class="t-micro num" aria-hidden="true">{i + 1}</span><span class="t-secondary lab">{p.label}</span>
          {#if flags[p.anchor]}<span class="flag" data-flag={flags[p.anchor]}><span class="sr-only">{flags[p.anchor] === 'danger' ? ', needs attention' : ', at risk'}</span></span>{/if}
        </a></li>
      {/each}
      {#if vrule}<li class="vrule" aria-hidden="true" style:--y={`${vrule.top}px`} style:--h={vrule.height}></li>{/if}
    </ol>
    <span class="prog" aria-hidden="true"><span></span></span>
    <span class="t-caption pct" aria-hidden="true">{Math.round(progress * 100)}% read</span>
  </nav>
{:else if parts.length > 1 && look === 'button'}
  <div class="btnwrap" data-component="OnThisPage" data-look="button">
    <button type="button" class="jump small" aria-expanded={menu} aria-controls="otp-menu" aria-label={`On this page: ${currentLabel}`} onclick={() => (menu = !menu)}>
      <span class="t-caption cur">{currentLabel}</span><Glyph name="chevron-down" size={16} />
    </button>
    {#if menu}
      <ol id="otp-menu" class="menu drop" aria-label="On this page">
        {#each parts as p, i (p.anchor)}
          <li style:--i={i}><a href={`#${p.anchor}`} aria-current={p.anchor === current ? 'true' : undefined} onclick={(e) => pick(e, p.anchor)}><span class="t-micro num">{i + 1}</span> {p.label}</a></li>
        {/each}
      </ol>
    {/if}
  </div>
{:else if parts.length > 1}
  <nav class="otp" class:hand={!desk.current} aria-label="On this page" data-component="OnThisPage" style:--p={progress}>
    {#if desk.current}
      <span class="t-label k" aria-hidden="true">On this page</span>
      <ol bind:this={list}>
        {#each parts as p (p.anchor)}
          <li><a href={`#${p.anchor}`} aria-current={p.anchor === current ? 'true' : undefined} onclick={(e) => pick(e, p.anchor)}>{p.label}</a></li>
        {/each}
        {#if rule}<li class="rule" aria-hidden="true" style:--x={`${rule.left}px`} style:--w={rule.width}></li>{/if}
      </ol>
    {:else}
      <button type="button" class="jump" aria-expanded={menu} aria-controls="otp-menu" onclick={() => (menu = !menu)}>
        <span class="t-label k">On this page</span><span class="t-secondary cur">{currentLabel}</span><Glyph name="chevron-down" size={16} />
      </button>
      {#if menu}
        <ol id="otp-menu" class="menu">
          {#each parts as p, i (p.anchor)}
            <li style:--i={i}><a href={`#${p.anchor}`} aria-current={p.anchor === current ? 'true' : undefined} onclick={(e) => pick(e, p.anchor)}>{p.label}</a></li>
          {/each}
        </ol>
      {/if}
    {/if}
    <span class="bar" aria-hidden="true"></span>
  </nav>
{/if}

<svelte:window onkeydown={(e) => { if (menu && e.key === 'Escape') menu = false; }} />

<style>
  .otp { position: sticky; top: var(--layout-topbar); z-index: var(--z-inspector); align-self: start; display: flex; align-items: center; gap: var(--size-4); min-width: 0; height: var(--size-10); margin: calc(var(--space-section) * -0.5) 0; background: var(--bg-app); }
  .k { color: var(--fg-muted); white-space: nowrap; }
  ol { position: relative; display: flex; gap: var(--size-5); min-width: 0; margin: 0; padding: 0; list-style: none; overflow-x: auto; scrollbar-width: none; }
  a { display: inline-flex; align-items: center; height: var(--size-10); color: var(--fg-muted); text-decoration: none; white-space: nowrap; cursor: pointer; font-size: var(--text-secondary); line-height: var(--text-secondary-lh); }
  @media (hover: hover) { a:hover { color: var(--fg); } }
  a[aria-current="true"] { color: var(--fg); font-weight: 500; }
  .rule { position: absolute; left: 0; bottom: 0; width: 1px; height: 2px; background: var(--fg); transform-origin: left; translate: var(--x) 0; scale: var(--w) 1; pointer-events: none; }
  /* Reading progress: a hairline along the bottom that fills left to right as the page scrolls. */
  .bar { position: absolute; left: 0; right: 0; bottom: 0; height: 1px; background: var(--border-subtle); }
  .bar::after { content: ""; position: absolute; inset: 0; background: var(--fg); opacity: 0.4; transform-origin: left; scale: var(--p) 1; }
  @media (prefers-reduced-motion: no-preference) { .rule { transition: translate var(--motion-fill) var(--ease-studio), scale var(--motion-fill) var(--ease-studio); } }
  .hand { margin: calc(var(--space-section) * -0.5) calc(var(--space-gutter) * -1); padding: 0 var(--space-gutter); }
  .rail { position: sticky; top: calc(var(--layout-topbar) + var(--size-16)); display: grid; gap: var(--size-3); align-self: start; min-width: 0; }
  .rail ol { position: relative; display: grid; gap: 0; margin: 0; padding: 0 0 0 var(--size-3); list-style: none; border-left: 1px solid var(--border-subtle); }
  .rail a { display: flex; align-items: center; gap: var(--size-2); height: var(--size-8); width: 100%; }
  .rail .num { width: 1.5em; color: var(--fg-muted); }
  .rail a[aria-current="true"] .num { color: var(--fg); }
  .rail .lab { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; color: inherit; }
  .flag { width: 8px; height: 8px; border-radius: var(--radius-pill); background: var(--fg-danger); flex: none; }
  .flag[data-flag="warn"] { background: var(--fg-warning); }
  .vrule { position: absolute; left: -1px; top: 0; width: 2px; height: 1px; background: var(--fg); transform-origin: top; translate: 0 var(--y); scale: 1 var(--h); pointer-events: none; }
  @media (prefers-reduced-motion: no-preference) { .vrule { transition: translate var(--motion-fill) var(--ease-studio), scale var(--motion-fill) var(--ease-studio); } }
  .prog { position: relative; display: block; height: 2px; background: var(--border-subtle); }
  .prog span { position: absolute; inset: 0; background: var(--fg); transform-origin: left; scale: var(--p) 1; }
  .pct { color: var(--fg-muted); }
  .btnwrap { position: relative; }
  .jump.small { width: auto; max-width: 9rem; min-height: var(--row-touch); padding: 0 var(--size-1) 0 var(--size-2); border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); }
  .drop { position: absolute; right: 0; left: auto; top: calc(100% + 4px); width: 15rem; z-index: var(--z-popover); }
  .drop .num { color: var(--fg-muted); margin-right: var(--size-2); }
  .jump { display: flex; align-items: center; gap: var(--size-2); width: 100%; min-height: var(--row-touch); min-width: 0; color: var(--fg); cursor: pointer; }
  .jump .cur { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; text-align: left; }
  .jump > :global(.glyph) { transition: rotate var(--motion-fast) var(--ease-studio); }
  .jump[aria-expanded="true"] > :global(.glyph) { rotate: 180deg; }
  .menu { position: absolute; left: var(--space-gutter); right: var(--space-gutter); top: 100%; display: grid; gap: 0; padding: var(--size-1) var(--size-3); overflow: visible; border: 1px solid var(--border-subtle); border-radius: var(--radius-lg); background: var(--bg-popover); box-shadow: var(--shadow-ambient); }
  .menu a { width: 100%; min-height: var(--row-touch); }
  @media (prefers-reduced-motion: no-preference) {
    .menu { animation: nav-fly var(--motion-base) var(--ease-enter) both; }
    .menu li { animation: nav-unfold var(--motion-fill) var(--ease-enter) both; animation-delay: calc(var(--i) * 30ms); }
  }
  @keyframes -global-nav-fly { from { opacity: 0; translate: -4px 0; scale: 0.98; } }
  @keyframes -global-nav-unfold { from { opacity: 0; translate: -6px -2px; } }
</style>
