<!--
  Stage: the interactive centre of an Activity screen (docs/design/interaction-feel.md, after Feather Atlas). A
  BlockHead, a tab strip of things to look at, then a rail of round tools, the stage itself and a detail panel, with
  a stepper and a caption in the stage's own voice underneath and a hint that fades after the first interaction.
  Tabs: Left and Right (and Home, End) move between them, roving tabindex; changing tab is direction-aware: a ghost
  of the outgoing stage slides 24 px the way you came and fades in 200 ms while the incoming one arrives from the
  other side with a small overshoot in 480 ms. The detail panel's children arrive one at a time, 45 ms apart
  (aria-live polite). Data never waits: the new content is in the DOM on the frame the selection changes; the
  motion only decorates it, and any input finishes it. Reduced motion: opacity only, no stagger.
  Keys while mounted: [ and ] step (the stepper), F toggles focus, Escape leaves focus. Idle: after 1.8 s with no
  pointer or key the root carries data-idle, which children use for their idle life (the caret, the live dot).
  Phone: the rail is a row above the stage and the detail panel is a bottom sheet over the stage, one line closed.
  Props: id (hint key and ids), label, meta, tabs, order (the selection's position when there are no tabs, for the direction), selected (bindable), tabsLabel, focus (bindable), caption, hint,
  stepper ({ label, prev, next, canPrev, canNext }), rail, stage, detail, detailTitle (the sheet's closed line).
-->
<script lang="ts">
  import { onMount, untrack, type Snippet } from 'svelte';
  import BlockHead from '#lib/components/BlockHead.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';
  import { motion } from '#lib/motion.svelte';

  export type StageTab = { id: string; label: string; sub?: string; live?: boolean; tone?: 'bad' | 'ok' | null };
  let {
    id, label, meta, tabs, order, selected = $bindable(null), tabsLabel, focus = $bindable(false), caption, hint, stepper, rail, stage, detail, detailTitle,
  }: {
    id: string; label: string; meta?: string; tabs: StageTab[]; order?: number; selected?: string | null; tabsLabel: string; focus?: boolean; caption?: string; hint?: string;
    stepper?: { label: string; prev: () => void; next: () => void; canPrev: boolean; canNext: boolean } | null;
    rail: Snippet; stage: Snippet; detail: Snippet; detailTitle?: string;
  } = $props();

  const hintKey = () => `mandate_hint_${id}`;
  let hintGone = $state(false);
  let idle = $state(false);
  let sheetOpen = $state(false);
  let body = $state<HTMLElement>();
  let detailEl = $state<HTMLElement>();
  let tablist = $state<HTMLElement>();
  const index = $derived(order ?? Math.max(0, tabs.findIndex((t) => t.id === selected)));

  // Direction-aware swap. Before the DOM updates, keep a ghost of the outgoing stage and slide it out the way the
  // operator came from; after it updates, bring the new stage in from the other side.
  let lastIndex = -1;
  let lastId: string | null = null;
  let dir = 1;
  let running: Animation[] = [];
  /** Only an operator's own change turns the page; a selection that moves because data arrived swaps at 0 ms. */
  let touchedAt = 0;
  const touched = () => performance.now() - touchedAt < 1000;
  const finishAll = () => { for (const a of running) { try { a.finish(); } catch { /* gone */ } } running = []; };
  $effect.pre(() => {
    const sel = selected;
    const i = index;
    untrack(() => {
      if (sel === lastId) return;
      const had = lastId !== null && lastIndex >= 0;
      dir = i >= lastIndex ? 1 : -1;
      if (had && body && touched() && !motion.reduced && document.visibilityState === 'visible') {
        finishAll();
        const ghost = body.cloneNode(true) as HTMLElement;
        ghost.setAttribute('aria-hidden', 'true');
        ghost.inert = true;
        ghost.classList.add('ghost');
        for (const el of ghost.querySelectorAll('[id], [data-component]')) { el.removeAttribute('id'); el.removeAttribute('data-component'); }
        body.parentElement?.appendChild(ghost);
        const a = ghost.animate([{ opacity: 1, translate: '0 0' }, { opacity: 0, translate: `${-dir * 24}px 0` }], { duration: 200, easing: 'cubic-bezier(0.2, 0, 1, 0.9)', fill: 'forwards' });
        a.finished.then(() => ghost.remove(), () => ghost.remove());
        a.oncancel = () => ghost.remove();
        running.push(a);
      }
      lastIndex = i;
      lastId = sel;
    });
  });
  $effect(() => {
    void selected;
    untrack(() => {
      if (!body || lastIndex < 0 || document.visibilityState !== 'visible') return;
      if (!sw) { sw = true; return; } // first paint: drawn once, no motion
      if (!touched()) return;
      if (motion.reduced) {
        running.push(body.animate([{ opacity: 0.55 }, { opacity: 1 }], { duration: 200, easing: 'ease-out' }));
        return;
      }
      running.push(body.animate([{ opacity: 0, translate: `${dir * 32}px 0` }, { opacity: 1, translate: '0 0' }], { duration: 480, easing: 'cubic-bezier(0.34, 1.4, 0.64, 1)' }));
      const kids = detailEl ? [...detailEl.querySelectorAll<HTMLElement>(':scope > *')] : [];
      kids.forEach((k, n) => running.push(k.animate([{ opacity: 0, translate: '0 10px' }, { opacity: 1, translate: '0 0' }], { duration: 320, delay: 60 + n * 45, easing: 'cubic-bezier(0.22, 1, 0.36, 1)', fill: 'backwards' })));
    });
  });
  let sw = false;

  function pick(i: number) {
    const t = tabs[(i + tabs.length) % tabs.length];
    if (!t) return;
    selected = t.id;
    used();
    queueMicrotask(() => tablist?.querySelector<HTMLElement>(`[data-tab="${CSS.escape(t.id)}"]`)?.focus({ preventScroll: false }));
  }
  function tabKey(e: KeyboardEvent) {
    const k = e.key;
    if (k === 'ArrowRight') { e.preventDefault(); pick(index + 1); }
    else if (k === 'ArrowLeft') { e.preventDefault(); pick(index - 1); }
    else if (k === 'Home') { e.preventDefault(); pick(0); }
    else if (k === 'End') { e.preventDefault(); pick(tabs.length - 1); }
  }
  /** A pointer press finishes running entrances; any press or key counts as use. An observer, not a control. */
  const watchUse = (node: HTMLElement) => {
    const press = () => { finishAll(); used(); };
    const key = () => used();
    node.addEventListener('pointerdown', press); node.addEventListener('keydown', key);
    return () => { node.removeEventListener('pointerdown', press); node.removeEventListener('keydown', key); };
  };
  function used() {
    touchedAt = performance.now();
    if (hintGone) return;
    hintGone = true;
    try { localStorage.setItem(hintKey(), "1"); } catch { /* private window */ }
  }

  onMount(() => {
    try { hintGone = localStorage.getItem(hintKey()) === "1"; } catch { /* ignore */ }
    let t: ReturnType<typeof setTimeout> | null = null;
    const wake = () => { idle = false; if (t) clearTimeout(t); t = setTimeout(() => { idle = true; }, 1800); };
    wake();
    const evs = ['pointermove', 'pointerdown', 'keydown', 'wheel'] as const;
    for (const ev of evs) window.addEventListener(ev, wake, { passive: true });
    const offs = [
      shortcuts.register({ key: 'f', scope: 'global', run: () => { focus = !focus; used(); } }),
      shortcuts.register({ key: '[', scope: 'global', run: () => { finishAll(); stepper?.prev(); used(); } }),
      shortcuts.register({ key: ']', scope: 'global', run: () => { finishAll(); stepper?.next(); used(); } }),
      shortcuts.register({ key: 'Escape', scope: 'global', run: () => { if (focus) focus = false; } }),
    ];
    return () => { for (const ev of evs) window.removeEventListener(ev, wake); if (t) clearTimeout(t); offs.forEach((f) => f()); finishAll(); };
  });
</script>

<section class="stagewrap" class:focus aria-labelledby={`${id}-h`} data-stage={id} data-idle={idle ? '' : undefined} data-component="Stage"
  {@attach watchUse}>
  <BlockHead id={`${id}-h`} {label} {meta} />
  {#if tabs.length}
    <div class="tabs" role="tablist" aria-label={tabsLabel} bind:this={tablist} onkeydown={tabKey} tabindex="-1">
      {#each tabs as t, i (t.id)}
        <button type="button" role="tab" class="tab" data-tab={t.id} aria-selected={i === index} aria-controls={`${id}-panel`} tabindex={i === index ? 0 : -1}
          data-tone={t.tone ?? undefined} onclick={() => pick(i)}>
          <span class="tl">{#if t.live}<i class="dot" aria-hidden="true"></i>{/if}<span class="tn">{t.label}</span></span>
          {#if t.sub}<span class="ts">{t.sub}</span>{/if}
        </button>
      {/each}
    </div>
  {/if}
  <div class="grid">
    <div class="rail" role="toolbar" aria-label="Stage tools" aria-orientation="vertical">{@render rail()}</div>
    <div class="stagecol" id={`${id}-panel`} role={tabs.length ? "tabpanel" : "region"} aria-label={tabs[index]?.label ?? label}>
      <div class="bodyhold"><div class="body" bind:this={body}>{@render stage()}</div></div>
      <div class="under">
        {#if stepper}
          <div class="stepper" role="group" aria-label="Step through">
            <button type="button" class="step" aria-label="Previous step" disabled={!stepper.canPrev} onclick={() => { stepper.prev(); used(); }}><Glyph name="chevron-down" class="l" /></button>
            <span class="t-data sl" aria-live="polite">{stepper.label}</span>
            <button type="button" class="step" aria-label="Next step" disabled={!stepper.canNext} onclick={() => { stepper.next(); used(); }}><Glyph name="chevron-down" class="r" /></button>
          </div>
        {/if}
        {#if caption}<p class="caption t-body">{caption}</p>{/if}
      </div>
      {#if hint && !hintGone}<p class="hint t-secondary" aria-hidden="true">{hint}</p>{/if}
    </div>
    <aside class="detail" class:open={sheetOpen} aria-label="Details">
      <button type="button" class="sheetbar t-secondary" aria-expanded={sheetOpen} onclick={() => (sheetOpen = !sheetOpen)}>
        <span class="grab" aria-hidden="true"></span><span class="st">{detailTitle ?? 'Details'}</span><span class="sv">{sheetOpen ? 'Hide' : 'Show'}</span>
      </button>
      <div class="dbody" aria-live="polite" bind:this={detailEl}>{@render detail()}</div>
    </aside>
  </div>
</section>

<style>
  .stagewrap { position: relative; display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-3); min-width: 0; }
  .tabs { display: flex; gap: var(--size-2); overflow-x: auto; scrollbar-width: none; padding: 2px 2px var(--size-1); margin: 0 -2px; outline: none; }
  .tabs::-webkit-scrollbar { display: none; }
  .tab { position: relative; flex: 0 0 auto; display: grid; gap: 2px; min-width: 132px; max-width: 280px; padding: var(--size-2) var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); text-align: left; cursor: pointer; }
  .tab::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: var(--fg); opacity: 0; pointer-events: none; }
  @media (hover: hover) { .tab:hover::after { opacity: var(--layer-hover); } }
  .tab[aria-selected="true"] { border-color: var(--fg); box-shadow: inset 0 -2px 0 var(--fg); }
  .tl { display: flex; align-items: center; gap: 6px; min-width: 0; }
  .tn { font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .ts { font-size: var(--text-label); line-height: var(--text-label-lh); color: var(--fg-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .tab[data-tone="bad"] .ts { color: var(--fg-danger); }
  .dot { flex: 0 0 auto; width: 8px; height: 8px; border-radius: var(--radius-pill); background: var(--fg-danger); }
  @media (prefers-reduced-motion: no-preference) { .dot { animation: dot-pulse var(--motion-loop) ease-in-out infinite alternate; } }
  :global([data-theme="night"]) .dot { box-shadow: 0 0 4px var(--fg-danger), 0 0 10px var(--fg-danger); }

  .grid { display: grid; grid-template-columns: 38px minmax(0, 1fr) minmax(260px, 320px); gap: var(--size-4); align-items: start; }
  .rail { display: flex; flex-direction: column; gap: var(--size-2); }
  .stagecol { position: relative; min-width: 0; display: grid; gap: var(--size-3); }
  .bodyhold { position: relative; min-width: 0; }
  .bodyhold > :global(.ghost) { position: absolute; inset: 0; pointer-events: none; overflow: hidden; }
  .body { min-width: 0; }
  .under { display: flex; align-items: flex-start; gap: var(--size-4); }
  .stepper { flex: 0 0 auto; display: inline-flex; align-items: center; gap: var(--size-1); border: 1px solid var(--border); border-radius: var(--radius-pill); padding: 2px; }
  .step { display: inline-grid; place-items: center; width: 30px; height: 30px; padding: 0; border: 0; border-radius: var(--radius-pill); background: none; color: var(--fg); cursor: pointer; }
  .step:disabled { color: var(--fg-muted); opacity: 0.5; }
  @media (hover: hover) { .step:not(:disabled):hover { background: var(--bg-element-hover); } }
  .step :global(.l) { rotate: 90deg; }
  .step :global(.r) { rotate: -90deg; }
  .sl { min-width: 104px; text-align: center; }
  .caption { margin: 4px 0 0; color: var(--fg); max-width: 62ch; text-wrap: pretty; }
  .hint { margin: 0; color: var(--fg-muted); }
  @media (prefers-reduced-motion: no-preference) { .hint { animation: dim-in var(--motion-dim) var(--ease-enter) both; } }

  .detail { min-width: 0; border-left: 1px solid var(--border-subtle); padding-left: var(--size-4); }
  .sheetbar { display: none; }
  .dbody { display: grid; gap: var(--size-3); }

  /* Focus: the stage takes the content width; the page steps aside (the screen hides its other blocks). */
  .focus .grid { grid-template-columns: 38px minmax(0, 1fr) minmax(280px, 360px); }
  @media (prefers-reduced-motion: no-preference) { .focus { animation: panel-in var(--motion-enter) var(--ease-enter) both; } }

  @media (width < 1024px) {
    .grid { grid-template-columns: minmax(0, 1fr); gap: var(--size-3); }
    .rail { flex-direction: row; }
    .under { flex-direction: column; gap: var(--size-2); }
    .detail { position: sticky; bottom: calc(var(--layout-tabbar) + var(--layout-killbar) + env(safe-area-inset-bottom)); z-index: 2; border-left: 0; padding: 0 var(--space-gutter) var(--size-3); margin: 0 calc(-1 * var(--space-gutter)); background: var(--bg-popover); border-top: 1px solid var(--border); box-shadow: var(--shadow-ambient); max-height: 40dvh; overflow-y: auto; }
    .sheetbar { position: sticky; top: 0; z-index: 1; display: grid; grid-template-columns: minmax(0, 1fr) auto; grid-template-rows: auto auto; align-items: center; gap: 4px var(--size-2); width: 100%; min-height: 48px; padding: 6px 0 var(--size-2); border: 0; background: var(--bg-popover); color: var(--fg); text-align: left; cursor: pointer; }
    .grab { grid-column: 1 / -1; justify-self: center; width: 36px; height: 4px; border-radius: var(--radius-pill); background: var(--border-strong); }
    .st { font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
    .sv { color: var(--fg-muted); }
    .detail:not(.open) .dbody { display: none; }
  }
</style>
