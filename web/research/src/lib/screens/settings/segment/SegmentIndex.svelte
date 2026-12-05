<!--
  SegmentIndex: the map of an app's Settings segment, by section (the Meme Desk segment's answer to the research
  segment's On this page). It follows your scroll: the section you are reading is in ink with a 2 px rule that glides
  down beside it, and a bar at its foot fills with how far through the segment you are.
  Desk: a sticky numbered rail beside the sections. Each entry names the section, its count of settings (or of
  matches while you search) and how many differ from their defaults, over a strip of ticks, one per setting, ink where
  a setting is changed, raised where a search matches it.
  Phone: one sticky bar under the platform bar naming the section you are in ("3 of 11"), which opens a jump menu with
  the same counts. Choosing a section lands on its heading (jumpTo: scroll under the bars, focus, one ring) and puts
  its anchor in the address (#meme-limits). Reduced motion: no glide, no smooth scroll, the ticks are drawn at once.
  Props: label (the nav's name), entries ({ anchor, n (the section's number), title, count, changed, ticks, hidden,
  matches }), desk.
-->
<script lang="ts" module>
  export type Tick = 'same' | 'changed' | 'hit' | 'dim';
  export type IndexEntry = { anchor: string; n: number; title: string; count: number; changed: number; ticks: Tick[]; hidden?: boolean; matches?: number | null };
</script>

<script lang="ts">
  import { untrack } from 'svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import { jumpTo } from '#lib/nav/jump';

  let { label, entries, desk }: { label: string; entries: IndexEntry[]; desk: boolean } = $props();
  const shown = $derived(entries.filter((e) => !e.hidden));
  let current = $state<string | null>(null);
  let progress = $state(0);
  let menu = $state(false);
  let rail = $state<HTMLOListElement>();
  let bar = $state<HTMLElement>();
  let vrule = $state<{ top: number; height: number } | null>(null);
  const at = $derived(Math.max(0, shown.findIndex((e) => e.anchor === current)));
  const currentEntry = $derived(shown[at] ?? shown[0]);

  function measure() {
    const els = shown.map((e) => document.getElementById(e.anchor)).filter((x): x is HTMLElement => !!x);
    if (!els.length) return;
    const top = document.querySelector('[data-component="PlatformBar"]')?.getBoundingClientRect().height ?? 48;
    const line = top + (bar?.getBoundingClientRect().height ?? 0) + 56;
    let id: string | null = null;
    for (const el of els) if (el.getBoundingClientRect().top <= line) id = el.id;
    current = id ?? els[0].id;
    const first = els[0].getBoundingClientRect().top + scrollY;
    const last = els[els.length - 1].getBoundingClientRect().bottom + scrollY;
    const span = last - first - innerHeight + line;
    progress = span > 0 ? Math.min(1, Math.max(0, (scrollY + line - first) / span)) : 1;
  }
  $effect(() => {
    void shown.length;
    let raf = 0;
    const on = () => { cancelAnimationFrame(raf); raf = requestAnimationFrame(measure); };
    untrack(measure);
    const ro = new ResizeObserver(on);
    ro.observe(document.body);
    addEventListener('scroll', on, { passive: true });
    addEventListener('resize', on);
    return () => { ro.disconnect(); removeEventListener('scroll', on); removeEventListener('resize', on); cancelAnimationFrame(raf); };
  });
  $effect(() => {
    void current; void shown.length; void desk;
    const r = rail?.querySelector<HTMLElement>('a[aria-current="true"]');
    vrule = r ? { top: r.offsetTop, height: r.offsetHeight } : null;
  });
  function pick(e: MouseEvent, id: string) {
    e.preventDefault();
    menu = false;
    current = id;
    history.replaceState(history.state, '', `#${id}`);
    void jumpTo(id);
  }
  const searching = (e: IndexEntry) => e.matches !== null && e.matches !== undefined;
  const counts = (e: IndexEntry) => (searching(e) ? `${e.matches} of ${e.count}` : `${e.count}`);
  const said = (e: IndexEntry) => `${counts(e)} ${e.count === 1 && !searching(e) ? 'setting' : 'settings'}${e.changed ? `, ${e.changed} changed from default` : ''}`;
  const menuId = $props.id();
</script>

{#if desk}
  <nav class="rail" aria-label={label} data-component="SegmentIndex" data-look="rail" style:--p={progress}>
    <span class="t-label k" aria-hidden="true">Sections</span>
    <ol bind:this={rail}>
      {#each shown as e, i (e.anchor)}
        <li style:--i={i}>
          <a href={`#${e.anchor}`} aria-current={e.anchor === current ? 'true' : undefined} data-index={e.anchor} aria-label={`${e.title}: ${said(e)}`} onclick={(ev) => pick(ev, e.anchor)}>
            <span class="t-micro num" aria-hidden="true">{String(e.n).padStart(2, '0')}</span>
            <span class="lab" aria-hidden="true">
              <span class="t-secondary name">{e.title}</span>
              <span class="ticks">{#each e.ticks as t, j (j)}<span class="tick" data-tick={t} style:--j={j}></span>{/each}</span>
            </span>
            <span class="t-data cnt" aria-hidden="true">{counts(e)}{#if e.changed}<span class="chg" data-index-changed={e.changed}>{e.changed}</span>{/if}</span>
          </a>
        </li>
      {/each}
      {#if vrule}<li class="vrule" aria-hidden="true" style:--y={`${vrule.top}px`} style:--h={vrule.height}></li>{/if}
    </ol>
    <span class="prog" aria-hidden="true"><span></span></span>
    <span class="t-caption pct" aria-hidden="true">{Math.round(progress * 100)}% through · <span class="chg-key"></span> changed from default</span>
  </nav>
{:else if shown.length}
  <div class="hand" data-component="SegmentIndex" data-look="menu" data-jump-clear bind:this={bar} style:--p={progress}>
    <button type="button" class="jump" aria-expanded={menu} aria-controls={menuId} data-jump-menu onclick={() => (menu = !menu)}>
      <span class="t-label k">Section {at + 1} of {shown.length}</span>
      <span class="t-secondary cur">{currentEntry?.title ?? ''}</span>
      <Glyph name="chevron-down" size={16} />
    </button>
    <span class="bar" aria-hidden="true"></span>
    {#if menu}
      <ol id={menuId} class="menu" aria-label={label}>
        {#each shown as e, i (e.anchor)}
          <li style:--i={i}>
            <a href={`#${e.anchor}`} aria-current={e.anchor === current ? 'true' : undefined} data-index={e.anchor} onclick={(ev) => pick(ev, e.anchor)}>
              <span class="t-micro num" aria-hidden="true">{String(e.n).padStart(2, '0')}</span>
              <span class="name">{e.title}</span>
              <span class="t-caption cnt">{said(e)}</span>
            </a>
          </li>
        {/each}
      </ol>
    {/if}
  </div>
{/if}

<svelte:window onkeydown={(e) => { if (menu && e.key === 'Escape') menu = false; }} />

<style>
  .k { color: var(--fg-muted); white-space: nowrap; }
  .rail { position: sticky; top: calc(var(--layout-topbar) + var(--size-4)); display: grid; gap: var(--size-3); align-self: start; min-width: 0; max-height: calc(100dvh - var(--layout-topbar) - var(--size-8)); overflow-y: auto; scrollbar-width: thin; }
  .rail ol { position: relative; display: grid; gap: 0; margin: 0; padding: 0 0 0 var(--size-3); list-style: none; border-left: 1px solid var(--border-subtle); }
  .rail a { display: grid; grid-template-columns: 1.75em minmax(0, 1fr) auto; align-items: center; gap: var(--size-2); min-height: var(--size-10); padding: var(--size-1) 0; color: var(--fg-muted); text-decoration: none; cursor: pointer; }
  .rail a:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; border-radius: var(--radius-sm); }
  @media (hover: hover) { .rail a:hover { color: var(--fg); } }
  .rail a[aria-current="true"] { color: var(--fg); }
  .rail a[aria-current="true"] .name { font-weight: 500; }
  .num { color: var(--fg-muted); font-variant-numeric: tabular-nums; }
  .rail a[aria-current="true"] .num { color: var(--fg); }
  .lab { display: grid; gap: 3px; min-width: 0; }
  .name { overflow-wrap: anywhere; color: inherit; }
  .ticks { display: flex; flex-wrap: wrap; gap: 2px; }
  .tick { width: 3px; height: 6px; border-radius: 1px; background: var(--border); transform-origin: bottom; }
  .tick[data-tick="changed"] { background: var(--fg); height: 8px; }
  .tick[data-tick="hit"] { background: var(--fg-accent); height: 10px; }
  .tick[data-tick="dim"] { opacity: 0.35; }
  .cnt { display: inline-flex; align-items: center; gap: var(--size-1); color: var(--fg-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .chg { display: inline-grid; place-items: center; min-width: var(--size-4); height: var(--size-4); padding: 0 4px; border-radius: var(--radius-pill); background: var(--fg); color: var(--bg-app); font-size: var(--text-micro); line-height: 1; }
  .chg-key { display: inline-block; width: 8px; height: 8px; border-radius: var(--radius-pill); background: var(--fg); vertical-align: middle; }
  .vrule { position: absolute; left: -1px; top: 0; width: 2px; height: 1px; background: var(--fg); transform-origin: top; translate: 0 var(--y); scale: 1 var(--h); pointer-events: none; }
  .prog { position: relative; display: block; height: 2px; background: var(--border-subtle); }
  .prog span { position: absolute; inset: 0; background: var(--fg); transform-origin: left; scale: var(--p) 1; }
  .pct { color: var(--fg-muted); }

  .hand { position: sticky; top: var(--layout-topbar); z-index: var(--z-inspector); margin: 0 calc(var(--size-3) * -1); padding: 0 var(--size-3); background: var(--bg-app); border-bottom: 1px solid var(--border-subtle); }
  .jump { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; gap: var(--size-2); width: 100%; min-height: var(--row-touch); padding: 0; border: 0; background: none; color: var(--fg); font: inherit; cursor: pointer; text-align: left; }
  .jump:focus-visible { outline: 2px solid var(--ring); outline-offset: -2px; }
  .jump .cur { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 500; }
  .jump > :global(.glyph) { transition: rotate var(--motion-fast) var(--ease-studio); }
  .jump[aria-expanded="true"] > :global(.glyph) { rotate: 180deg; }
  .bar { position: absolute; left: 0; right: 0; bottom: -1px; height: 2px; }
  .bar::after { content: ""; position: absolute; inset: 0; background: var(--fg); transform-origin: left; scale: var(--p) 1; }
  .menu { position: absolute; left: var(--size-2); right: var(--size-2); top: calc(100% + 4px); z-index: var(--z-popover); display: grid; max-height: 64dvh; margin: 0; padding: var(--size-1) var(--size-3); overflow-y: auto; list-style: none; border: 1px solid var(--border-subtle); border-radius: var(--radius-lg); background: var(--bg-popover); box-shadow: var(--shadow-ambient); }
  .menu a { display: grid; grid-template-columns: 1.75em minmax(0, 1fr); column-gap: var(--size-2); align-items: center; min-height: var(--row-touch); padding: var(--size-1) 0; color: var(--fg); text-decoration: none; border-bottom: 1px solid var(--border-subtle); }
  .menu li:last-child a { border-bottom: 0; }
  .menu a[aria-current="true"] .name { font-weight: 500; }
  .menu .cnt { grid-column: 2; color: var(--fg-muted); white-space: normal; }

  @media (prefers-reduced-motion: no-preference) {
    .vrule { transition: translate var(--motion-fill) var(--ease-studio), scale var(--motion-fill) var(--ease-studio); }
    .rail li { animation: segidx-in 420ms var(--ease-studio) backwards; animation-delay: calc(var(--i) * 40ms); }
    .tick { animation: segidx-tick 360ms var(--ease-studio) backwards; animation-delay: calc(240ms + var(--j) * 18ms); }
    .menu { animation: nav-fly var(--motion-base) var(--ease-enter) both; }
    .menu li { animation: nav-unfold var(--motion-fill) var(--ease-enter) both; animation-delay: calc(var(--i) * 24ms); }
  }
  @keyframes -global-segidx-in { from { opacity: 0; translate: -8px 0; } }
  @keyframes -global-segidx-tick { from { scale: 1 0; } }
</style>
