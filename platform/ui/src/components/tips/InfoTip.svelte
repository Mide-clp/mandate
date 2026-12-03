<!--
  InfoTip: the help mark for anything a newcomer might not know (a column, a section or card heading, a chart axis or
  legend, a status badge, a figure). One plain sentence, what this means for you, plus a link to the glossary word
  when there is one. The words come from the app's copy (setHelp, context/help): pass helpKey, or text (and term)
  read from the copy file by the caller. A key with no copy renders no mark, so the component never makes up words.
  Two forms: a small circled question mark after the thing it explains (default), or, with children, the dotted-word
  treatment Term uses, the words themselves being the trigger.
  Behaviour: opens on hover (150 ms) and on keyboard focus with a pointer that hovers; a tap or click toggles it, and
  on a phone that is the only way, as a small popover. Escape, a tap or click outside, or focus leaving both mark and
  bubble closes it; moving the pointer from the mark into the bubble keeps it open so the link can be used. One open
  at a time. The bubble sits above the mark by default (flipping below only when there is no room), so it never covers
  the row or figure it explains; it is position: fixed from the mark's box, so a scrolling table cannot clip it, and
  it follows the DOM straight after the mark, so Tab reaches its link.
  Screen readers: the mark is a button named by markLabel(label) ("About Amount"), with aria-describedby pointing at
  the sentence (always in the DOM, visually hidden), and aria-expanded and aria-controls for the bubble.
  Look from tokens: tooltip.bg, tooltip.fg, tooltip.border, shadow.dropdown, radius.control; max 280 px wide.
  Motion: the bubble fades in over 120 ms (infotip-in); reduced motion: it is there at once.
  Placement: side (top, bottom, left, right; default top) is tried first, then its opposite, then the other two; the
  first that fits on screen and keeps clear of protect (an element the bubble must never cover, such as a card's hero
  figure) wins. closeOnScroll (default from setHelp, false) closes the bubble on any scroll instead of moving it.
  Keyboard: with the bubble open, Enter or Down moves focus to the glossary link, and Tab reaches it too; Escape comes
  back. tabbable false takes the trigger out of the tab order (a status word inside a row that is one tab stop); it
  still opens on hover and tap. setHelp's onTerm(slug) opens the glossary in place instead of following the link.
  Props: label (what is explained, for the mark's name), helpKey, or text and term; side, protect, tabbable,
  closeOnScroll, children.
  Hooks: [data-component="InfoTip"][data-help-key], [data-infotip-bubble].
-->
<script lang="ts" module>
  let closeOpen: (() => void) | null = null;
  let seq = 0;
  const warned = new Set<string>();
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import { onMount, tick } from 'svelte';
  import { help } from '../../context/help.svelte';

  type Side = 'top' | 'bottom' | 'left' | 'right';
  let { label, helpKey, text, term, side = 'top', protect, tabbable = true, closeOnScroll, children }: {
    label: string; helpKey?: string; text?: string; term?: string; side?: Side; protect?: HTMLElement | null;
    tabbable?: boolean; closeOnScroll?: boolean; children?: Snippet;
  } = $props();
  const scrollCloses = $derived(closeOnScroll ?? help.options.closeOnScroll);

  const entry = $derived(helpKey ? help.find(helpKey) : text ? { text, term } : undefined);
  const link = $derived(help.link(entry?.term));
  $effect(() => {
    if (helpKey && !entry && !warned.has(helpKey)) { warned.add(helpKey); console.warn(`InfoTip: no help copy for "${helpKey}"`); }
  });

  const id = `infotip-${++seq}`;
  let open = $state(false);
  let pinned = false;
  let refocusing = false; // focus handed back by Escape must not reopen it
  let mark = $state<HTMLButtonElement>();
  let bubble = $state<HTMLSpanElement>();
  let pos = $state<{ left: number; top: number; side: Side; placed: boolean }>({ left: 0, top: 0, side: 'top', placed: false });
  let timer: ReturnType<typeof setTimeout> | undefined;
  const canHover = () => typeof matchMedia !== 'undefined' && matchMedia('(hover: hover)').matches;

  function close() {
    clearTimeout(timer);
    open = false;
    pos = { ...pos, placed: false };
    pinned = false;
    if (closeOpen === close) closeOpen = null;
  }
  async function show() {
    clearTimeout(timer);
    if (open) return;
    if (closeOpen && closeOpen !== close) closeOpen();
    closeOpen = close;
    open = true;
    await tick();
    place();
  }
  const ORDER: Record<Side, Side[]> = {
    top: ['top', 'bottom', 'right', 'left'], bottom: ['bottom', 'top', 'right', 'left'],
    left: ['left', 'right', 'top', 'bottom'], right: ['right', 'left', 'top', 'bottom'],
  };
  /** Each side in turn: the first that fits on screen and keeps clear of protect wins; then the first that fits. */
  function place() {
    if (!mark || !bubble) return;
    const m = mark.getBoundingClientRect(), b = bubble.getBoundingClientRect();
    const gap = 6, edge = 8;
    const clampX = (x: number) => Math.min(Math.max(edge, x), innerWidth - edge - b.width);
    const clampY = (y: number) => Math.min(Math.max(edge, y), innerHeight - edge - b.height);
    const at = (s: Side) =>
      s === 'top' ? { left: clampX(m.left + m.width / 2 - b.width / 2), top: m.top - gap - b.height }
      : s === 'bottom' ? { left: clampX(m.left + m.width / 2 - b.width / 2), top: m.bottom + gap }
      : s === 'left' ? { left: m.left - gap - b.width, top: clampY(m.top + m.height / 2 - b.height / 2) }
      : { left: m.right + gap, top: clampY(m.top + m.height / 2 - b.height / 2) };
    const fits = (r: { left: number; top: number }) => r.left >= edge - 0.5 && r.top >= edge - 0.5 && r.left + b.width <= innerWidth - edge + 0.5 && r.top + b.height <= innerHeight - edge + 0.5;
    const keep = protect?.getBoundingClientRect();
    const clear = (r: { left: number; top: number }) => !keep || r.left >= keep.right || r.left + b.width <= keep.left || r.top >= keep.bottom || r.top + b.height <= keep.top;
    const sides = ORDER[side];
    const best = sides.find((s) => fits(at(s)) && clear(at(s))) ?? sides.find((s) => fits(at(s))) ?? side;
    pos = { ...at(best), side: best, placed: true };
  }
  const later = (fn: () => void, ms: number) => { clearTimeout(timer); timer = setTimeout(fn, ms); };

  function onenter(e: PointerEvent) { if (e.pointerType !== 'touch' && canHover()) later(show, 150); }
  function onleave(e: PointerEvent) { if (e.pointerType !== 'touch' && !pinned) later(close, 200); }
  function onfocus() {
    if (refocusing) { refocusing = false; return; }
    if (canHover() && mark?.matches(':focus-visible')) show();
  }
  /** With the bubble open, Enter or Down moves focus to its glossary link (Escape brings it back). */
  async function onkeydown(e: KeyboardEvent) {
    if (!open || !link || (e.key !== 'Enter' && e.key !== 'ArrowDown')) return;
    e.preventDefault();
    await tick();
    bubble?.querySelector<HTMLElement>('a')?.focus();
  }
  function onterm(e: MouseEvent) {
    const go = help.options.onTerm;
    close();
    if (go && link) { e.preventDefault(); go(link.slug); }
  }
  function onclick() {
    if (open && pinned) { close(); return; }
    pinned = true;
    show();
  }
  function onfocusout(e: FocusEvent) {
    const to = e.relatedTarget as Node | null;
    if (to && (mark?.contains(to) || bubble?.contains(to))) return;
    close();
  }

  onMount(() => {
    const key = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || !open) return;
      const inside = bubble?.contains(document.activeElement);
      close();
      if (inside) { refocusing = true; mark?.focus(); }
    };
    const down = (e: PointerEvent) => {
      if (!open) return;
      const t = e.target as Node;
      if (!mark?.contains(t) && !bubble?.contains(t)) close();
    };
    const move = () => { if (!open) return; if (scrollCloses) close(); else place(); };
    const resize = () => { if (open) place(); };
    addEventListener('keydown', key);
    addEventListener('pointerdown', down, true);
    addEventListener('scroll', move, true);
    addEventListener('resize', resize);
    return () => {
      removeEventListener('keydown', key);
      removeEventListener('pointerdown', down, true);
      removeEventListener('scroll', move, true);
      removeEventListener('resize', resize);
      if (closeOpen === close) closeOpen = null;
      clearTimeout(timer);
    };
  });
</script>

{#if entry}<span class="infotip" data-component="InfoTip" data-help-key={helpKey} onfocusout={onfocusout}><button bind:this={mark} type="button" class={children ? 'word' : 'mark'}
    aria-label={children ? undefined : help.options.markLabel(label)} aria-describedby={`${id}-text`} aria-expanded={open} aria-controls={`${id}-bubble`}
    tabindex={tabbable ? undefined : -1} onpointerenter={onenter} onpointerleave={onleave} onfocus={onfocus} onclick={onclick} onkeydown={onkeydown}>{#if children}{@render children()}{:else}<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="6.25" /><path d="M6.4 6.3a1.7 1.7 0 0 1 3.3.5c0 1.1-1.7 1.4-1.7 2.4" /><circle class="dot" cx="8" cy="11.4" r="0.55" /></svg>{/if}</button><span id={`${id}-text`} class="sr-only">{entry.text}</span>{#if open}<!-- svelte-ignore a11y_no_static_element_interactions (pointer only keeps it open for a mouse moving in; focus is handled by focusout) --><span bind:this={bubble} id={`${id}-bubble`} class="bubble" data-infotip-bubble data-side={pos.side}
    style:left="{pos.left}px" style:top="{pos.top}px" style:visibility={pos.placed ? undefined : 'hidden'} onpointerenter={() => clearTimeout(timer)} onpointerleave={onleave}><span class="s" aria-hidden="true">{entry.text}</span>{#if link}<a class="more" href={link.href} onclick={onterm}>{link.label}</a>{/if}</span>{/if}</span>{:else if children}{@render children()}{/if}

<style>
  .infotip { position: relative; display: inline; } /* keeps the hidden sentence inside a scrolling table */
  .mark { position: relative; display: inline-grid; place-items: center; width: 16px; height: 16px; margin-inline-start: 4px; padding: 0; border: 0; border-radius: var(--radius-pill); background: none; color: var(--fg-muted); vertical-align: -3px; cursor: help; }
  /* a 24 px target around the 16 px mark (WCAG 2.5.8) */
  .mark::before { content: ""; position: absolute; inset: -4px; }
  .mark svg { width: 16px; height: 16px; fill: none; stroke: currentColor; stroke-width: 1.25; stroke-linecap: round; }
  .mark .dot { fill: currentColor; stroke: none; }
  @media (hover: hover) { .mark:hover { color: var(--fg); } }
  .mark:focus-visible, .word:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .mark[aria-expanded='true'] { color: var(--fg); }
  .word { display: inline; padding: 0; border: 0; background: none; font: inherit; color: inherit; text-align: inherit; text-decoration: underline dotted; text-decoration-thickness: 1px; text-underline-offset: 0.18em; text-decoration-color: var(--fg-muted); cursor: help; }
  @media (hover: hover) { .word:hover { text-decoration-style: solid; text-decoration-color: currentColor; } }
  .bubble { position: fixed; z-index: var(--z-tooltip, 60); display: grid; gap: var(--size-1); width: max-content; max-width: min(280px, calc(100vw - 16px)); padding: var(--size-2) 10px;
    border: 1px solid var(--tooltip-border, var(--border-subtle)); border-radius: var(--radius-control, var(--radius-md)); background: var(--tooltip-bg, var(--bg-popover)); color: var(--tooltip-fg, var(--fg));
    box-shadow: var(--shadow-dropdown, var(--shadow-ambient)); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); font-weight: 400; text-align: left; text-transform: none; letter-spacing: 0; white-space: normal; }
  .more { color: inherit; text-decoration: underline; text-underline-offset: 2px; width: fit-content; }
  .more:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; border-radius: 2px; }
  @media (prefers-reduced-motion: no-preference) { .bubble { animation: infotip-in 120ms linear both; } }
  @keyframes -global-infotip-in { from { opacity: 0; } }
</style>
