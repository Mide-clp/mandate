<!--
  TipLayer: one designed quick tip for each element that has a `title` or `data-tip`. Mount it one time in the layout.
  - On the first hover or focus, a `title` moves into `data-tip`. Thus the grey tooltip of the browser never shows.
    The words stay for assistive tech: as aria-label when the element has no name of its own, else as aria-description.
  - Hover shows the tip after 300 ms. If another tip was open in the last 300 ms, it shows at once.
    Thus a scan of a toolbar looks like one motion.
    Keyboard focus shows it at once. Leave, blur, Escape, scroll or a press hides it.
  - It is above the element, or below when there is no space, 8 px inside the viewport.
    Its stem is on the centre of the element.
    It pops out of the side of the element: 180 ms, scale 0.92 to 1 and 4 px of travel, on the studio ease.
    Reduced motion: a 120 ms fade, with no travel.
  - A shortcut in brackets at the end ("Focus the case (F)", "Close (Esc)") is split from the words.
    `data-tip-kbd` sets one explicitly.
    It shows as a quiet keycap only when keys are on (the showKeys prop, else ui.showKeys; off by default).
    Thus a tip explains in words, not key chips.
  - Touch input never opens it. Titles also do nothing on touch. InfoPopover is the touch form.
  - To opt out, put data-no-tip on the element or an ancestor.
    Elements inside a Bits UI tooltip trigger never have a title, so the two systems do not overlap.
-->
<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { ui } from '../context/ui.svelte';

  let { showKeys }: { /** Prints the shortcut as a keycap. Default: ui.showKeys (off). */ showKeys?: boolean } = $props();
  const keysOn = $derived(showKeys ?? ui.showKeys);

  const KEY = /^(Esc|Enter|Tab|Space|Shift\+\w+|⌘\s?\w|Ctrl\+\w+|[A-Z0-9?/[\]]|[A-Z] and [A-Z]|\[ and \])$/;
  let shown = $state(false);
  let text = $state('');
  let kbd = $state<string | null>(null);
  let side = $state<'top' | 'bottom'>('top');
  let x = $state(0);
  let y = $state(0);
  let stem = $state(0);
  let tip = $state<HTMLDivElement>();
  let target: HTMLElement | null = null;
  let timer = 0;
  let lastHide = 0;
  const id = 'longtail-tip';

  /** Moves a native title into data-tip one time. Its words stay for assistive tech. */
  function adopt(el: HTMLElement) {
    const t = el.getAttribute('title');
    if (t === null) return;
    el.removeAttribute('title');
    if (!t.trim()) return;
    el.dataset.tip = t;
    const named = el.getAttribute('aria-label') || el.getAttribute('aria-labelledby') || (el.textContent ?? '').trim();
    if (!named) el.setAttribute('aria-label', t);
    else if (!el.hasAttribute('aria-description') && t.trim() !== named) el.setAttribute('aria-description', t);
  }
  function find(node: EventTarget | null): HTMLElement | null {
    const el = node instanceof Element ? node.closest<HTMLElement>('[title], [data-tip]') : null;
    if (!el || el.closest('[data-no-tip]') || el instanceof SVGElement) return null;
    // A Bits UI tooltip trigger (an unavailable Button shows its reason there) keeps its own tip.
    // Only the title of the browser is removed, so two tips never show at the same time.
    if (el.closest('[data-tooltip-trigger]')) { el.removeAttribute('title'); return null; }
    adopt(el);
    return el.dataset.tip ? el : null;
  }
  function split(raw: string): [string, string | null] {
    if (target?.dataset.tipKbd) return [raw, target.dataset.tipKbd];
    const m = /^(.*\S)\s*\(([^()]{1,14})\)$/.exec(raw);
    return m && KEY.test(m[2]) ? [m[1], m[2]] : [raw, null];
  }
  async function place() {
    if (!target || !tip) return;
    const r = target.getBoundingClientRect();
    // Layout size, not the bounding box: the pop starts at scale 0.92, which puts the tip too far out.
    const t = { width: tip.offsetWidth, height: tip.offsetHeight };
    const gap = 8;
    side = r.top - t.height - gap < 8 ? 'bottom' : 'top';
    const cx = r.left + r.width / 2;
    x = Math.max(8, Math.min(innerWidth - t.width - 8, cx - t.width / 2));
    y = side === 'top' ? r.top - t.height - gap : r.bottom + gap;
    stem = Math.max(10, Math.min(t.width - 10, cx - x));
  }
  async function show(el: HTMLElement) {
    target = el;
    [text, kbd] = split(el.dataset.tip ?? '');
    const ids = (el.getAttribute('aria-describedby') ?? '').split(' ').filter(Boolean);
    if (!ids.includes(id)) el.setAttribute('aria-describedby', [...ids, id].join(' '));
    // Lay out the new words while hidden, then place, then show. Thus it never flashes at the position of the last tip.
    await tick();
    if (target !== el) return;
    place();
    shown = true;
  }
  function hide() {
    clearTimeout(timer);
    if (target) {
      const ids = (target.getAttribute('aria-describedby') ?? '').split(' ').filter((s) => s && s !== id);
      if (ids.length) target.setAttribute('aria-describedby', ids.join(' ')); else target.removeAttribute('aria-describedby');
    }
    if (shown) lastHide = performance.now();
    shown = false;
    target = null;
  }

  onMount(() => {
    const over = (e: PointerEvent) => {
      if (e.pointerType === 'touch') return;
      const el = find(e.target);
      if (!el || el === target) return;
      clearTimeout(timer);
      const warm = shown || performance.now() - lastHide < 300;
      if (shown) hide();
      timer = window.setTimeout(() => show(el), warm ? 0 : 300);
    };
    const out = (e: PointerEvent) => {
      const el = find(e.target);
      if (!el) return;
      if (e.relatedTarget instanceof Node && el.contains(e.relatedTarget)) return;
      if (el === target || !shown) hide();
    };
    const focus = (e: FocusEvent) => {
      const el = find(e.target);
      if (el && (e.target as HTMLElement).matches(':focus-visible')) { clearTimeout(timer); show(el); }
    };
    const key = (e: KeyboardEvent) => { if (e.key === 'Escape' && shown) hide(); };
    const opts = { capture: true, passive: true } as const;
    document.addEventListener('pointerover', over, opts);
    document.addEventListener('pointerout', out, opts);
    document.addEventListener('pointerdown', hide, opts);
    document.addEventListener('focusin', focus, opts);
    document.addEventListener('focusout', hide, opts);
    document.addEventListener('keydown', key, opts);
    window.addEventListener('scroll', hide, opts);
    window.addEventListener('resize', hide, opts);
    return () => {
      document.removeEventListener('pointerover', over, opts);
      document.removeEventListener('pointerout', out, opts);
      document.removeEventListener('pointerdown', hide, opts);
      document.removeEventListener('focusin', focus, opts);
      document.removeEventListener('focusout', hide, opts);
      document.removeEventListener('keydown', key, opts);
      window.removeEventListener('scroll', hide, opts);
      window.removeEventListener('resize', hide, opts);
      clearTimeout(timer);
    };
  });
</script>

<div {@attach (n) => { tip = n; }} {id} role="tooltip" class="tl t-caption" data-component="TipLayer" data-side={side} data-shown={shown ? '' : undefined}
  aria-hidden={shown ? undefined : 'true'} style:left={`${x}px`} style:top={`${y}px`} style:--stem={`${stem}px`}>
  <span class="tl-text">{text}</span>{#if kbd && keysOn}<kbd class="tl-kbd">{kbd}</kbd>{/if}
</div>

<style>
  .tl {
    position: fixed; z-index: var(--z-tooltip); display: inline-flex; align-items: center; gap: var(--size-2); max-width: 280px;
    padding: 6px 10px; border-radius: var(--radius-control); border: 1px solid var(--tooltip-border, transparent); background: var(--tooltip-bg); color: var(--tooltip-fg);
    box-shadow: var(--shadow-dropdown); pointer-events: none; visibility: hidden; opacity: 0;
  }
  .tl[data-shown] { visibility: visible; opacity: 1; }
  .tl::after { content: ""; position: absolute; left: var(--stem); width: 8px; height: 4px; margin-left: -4px; background: var(--tooltip-bg); }
  .tl[data-side="top"]::after { top: 100%; clip-path: polygon(0 0, 100% 0, 50% 100%); }
  .tl[data-side="bottom"]::after { bottom: 100%; clip-path: polygon(50% 0, 100% 100%, 0 100%); }
  .tl-text { white-space: normal; }
  .tl-kbd { padding: 0 6px; border-radius: var(--radius-pill); background: var(--kbd-bg); color: var(--kbd-fg); font-family: var(--font-ui); font-size: var(--text-label); line-height: var(--text-label-lh); font-weight: 500; }
  .tl[data-side="top"] { transform-origin: var(--stem) 100%; }
  .tl[data-side="bottom"] { transform-origin: var(--stem) 0; }
  @media (prefers-reduced-motion: no-preference) {
    .tl[data-shown][data-side="top"] { animation: tip-pop-up 180ms var(--ease-studio) both; }
    .tl[data-shown][data-side="bottom"] { animation: tip-pop-down 180ms var(--ease-studio) both; }
  }
  @media (prefers-reduced-motion: reduce) {
    .tl[data-shown] { animation: tip-fade 120ms linear both; }
  }
  @keyframes -global-tip-pop-up { from { opacity: 0; scale: 0.92; translate: 0 4px; } }
  @keyframes -global-tip-pop-down { from { opacity: 0; scale: 0.92; translate: 0 -4px; } }
  @keyframes -global-tip-fade { from { opacity: 0; } }
</style>
