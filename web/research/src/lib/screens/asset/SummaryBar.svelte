<!--
  SummaryBar: the header condensed (the asset page redesign, motion idea 1). Once the page header scrolls under the
  top bar, a 48 px bar holds what the note is about: the name, the price with its move (digits roll when it updates),
  the P&L when held and the thesis state as a small stamp; on desk the one action sits at its right, on a phone the
  jump button naming the part you are reading. Its bottom rule fills with how far down the page you are.
  The morph: as the bar arrives, the big price in the header glides into the bar's price (a shared element: the
  bar's figure starts at the header figure's place and size and settles, 320 ms) and the rating box's stamp folds
  into the bar's chip; reduced motion shows the bar at once. On a phone it covers the top bar, so the fixed chrome
  stays one bar on top and the tabs below.
  Props: watch (the id of the header element to follow), from ({ price, stamp }: ids of the header figures the
  morph starts at), name, price (text), value (number, for the roll), move (text), moveDir, pnl (text | null),
  pnlDir, stamp (ThesisStamp status), action (snippet), jump (snippet: the phone jump button).
  Hooks: [data-component="SummaryBar"], [data-on], [data-bar-price], [data-bar-stamp].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { motion } from '#lib/motion.svelte';
  import RollingFigure from './RollingFigure.svelte';
  import ThesisStamp from './ThesisStamp.svelte';

  type Stamp = 'intact' | 'at_risk' | 'broken' | 'unchecked' | 'none';
  let { watch, from = {}, name, price, value = null, move = '', moveDir = 'flat', pnl = null, pnlDir = 'flat', stamp, action, jump }: {
    watch: string; from?: { price?: string; stamp?: string }; name: string; price: string; value?: number | null; move?: string; moveDir?: string;
    pnl?: string | null; pnlDir?: string; stamp: Stamp; action?: Snippet; jump?: Snippet;
  } = $props();

  const desk = new MediaQuery('(width >= 1024px)', true);
  let on = $state(false);
  let progress = $state(0);
  let box = $state<{ left: number; width: number }>({ left: 0, width: 0 });
  let bar = $state<HTMLElement>();
  let figure = $state<HTMLElement>();
  let chip = $state<HTMLElement>();

  function glide(src: string | undefined, dst: HTMLElement | undefined) {
    const s = src ? document.getElementById(src) : null;
    if (!s || !dst) return;
    const a = s.getBoundingClientRect(), b = dst.getBoundingClientRect();
    if (!a.width || !b.width) return;
    const k = a.height / (b.height || 1);
    dst.animate([{ transform: `translate(${a.left - b.left}px, ${a.top - b.top}px) scale(${k})`, opacity: 0.6 }, { transform: 'none', opacity: 1 }],
      { duration: 320, easing: 'cubic-bezier(0.22, 1, 0.36, 1)' });
  }

  $effect(() => {
    void watch;
    const target = document.getElementById(watch);
    if (!target) return;
    const top = () => parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--layout-topbar')) || 48;
    let raf = 0;
    const measure = () => {
      const r = target.getBoundingClientRect();
      const next = r.bottom < top() + 8;
      if (next && !on && !motion.reduced) requestAnimationFrame(() => { glide(from.price, figure); glide(from.stamp, chip); });
      on = next;
      // the bar is fixed over the content column: it takes main's box, so it never covers the sidebar
      const m = document.querySelector('main')?.getBoundingClientRect();
      if (m) box = { left: m.left, width: m.width };
      const max = document.documentElement.scrollHeight - innerHeight;
      progress = max > 0 ? Math.min(1, Math.max(0, scrollY / max)) : 0;
    };
    const tick = () => { cancelAnimationFrame(raf); raf = requestAnimationFrame(measure); };
    measure();
    addEventListener('scroll', tick, { passive: true });
    addEventListener('resize', tick);
    return () => { removeEventListener('scroll', tick); removeEventListener('resize', tick); cancelAnimationFrame(raf); };
  });
</script>

<div class="hold" class:hand={!desk.current} aria-hidden={on ? undefined : 'true'} inert={!on}>
  <div bind:this={bar} class="sb" data-component="SummaryBar" data-on={on ? 'true' : undefined} style:--p={progress} style:left={`${box.left}px`} style:width={`${box.width}px`}>
    <span class="t-secondary nm">{name}</span>
    <span class="fig" bind:this={figure} data-bar-price><RollingFigure text={price} {value} class="t-data px" /></span>
    {#if move}<span class="t-data mv" data-dir={moveDir}>{move}</span>{/if}
    {#if pnl}<span class="t-data pnl" data-dir={pnlDir}><span class="t-caption k">P&amp;L</span> {pnl}</span>{/if}
    <span class="chip" bind:this={chip} data-bar-stamp><ThesisStamp status={stamp} size="sm" /></span>
    <span class="end">{#if desk.current}{#if action}{@render action()}{/if}{:else if jump}{@render jump()}{/if}</span>
  </div>
</div>

<style>
  .hold { height: 0; }
  .sb { position: fixed; top: 60px; left: max(0px, calc((100vw - 1320px) / 2)); right: max(0px, calc((100vw - 1320px) / 2)); z-index: var(--z-bar); display: flex; align-items: center; gap: var(--size-3);
    height: var(--layout-topbar); padding: 0 var(--space-gutter-desk); background: var(--bg-app); border-bottom: 1px solid var(--border-subtle);
    opacity: 0; translate: 0 -8px; pointer-events: none; transition: opacity var(--motion-base) var(--ease-in-place), translate var(--motion-fill) var(--ease-studio); }
  @media (width < 1024px) { .sb { padding: 0 var(--space-gutter); gap: var(--size-2); } }
  .sb[data-on="true"] { opacity: 1; translate: 0 0; pointer-events: auto; }
  .sb::after { content: ""; position: absolute; left: 0; right: 0; bottom: -1px; height: 2px; background: var(--fg); transform-origin: left; scale: var(--p) 1; }
  .nm { font-weight: 500; color: var(--fg); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; max-width: 16rem; }
  .fig { display: inline-flex; transform-origin: left center; }
  .mv[data-dir="up"], .pnl[data-dir="up"] { color: var(--fg-success); }
  .mv[data-dir="down"], .pnl[data-dir="down"] { color: var(--fg-danger); }
  .k { color: var(--fg-muted); }
  .chip { display: inline-flex; transform-origin: left center; }
  .end { margin-left: auto; display: inline-flex; align-items: center; gap: var(--size-2); }
  @media (width < 640px) { .pnl, .mv { display: none; } .nm { max-width: 6rem; } }
  @media (prefers-reduced-motion: reduce) { .sb { transition: none; } }
</style>
