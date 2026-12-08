<!--
  Stage: the frame for the centre of each research screen. It has these parts:
    tabs above. They follow the direction: the stage snippet gets the direction that you went.
    the stage itself.
    a rail of 38 px round tools next to it (aria-pressed; the on state is filled).
    a stepper and a caption below it.
    the detail panel on the right. It changes in reading order: the old children leave together, then the new
      children enter one at a time, 45 ms apart (aria-live polite).
    a hint that fades after the first touch. Each screen remembers it.
    idle life after 1.8 s with no input. The frame gets data-idle, and the stage decides what pulses.
    focus mode (Expand or F): the stage takes the full window, and the panel moves aside 24 px and fades.
      Escape goes back.
  Phone: the rail becomes a row below the stage. When something is selected, the panel becomes a 40 dvh bottom sheet.
  Keys while mounted: Left and Right on the tabs move between them. [ and ] step the selection. F expands.
  The keys use their own window listener. They do nothing in a field, and while a shared dialog is open (ui.blocking).
  The phone sheet is above sheetBottom (default: the tab bar plus the safe area).
  Props: id (hint memory key), label, tabs ({ key, label, n }), tab (bindable), tools ({ key, label, glyph, pressed,
  onclick }), caption, hint, step ({ label, prev, next }), panelKey (what the panel shows; a change replaces it),
  sheet (bindable: phone sheet open), sheetBottom (CSS length), keys (default true); snippets stage({ dir, focus }), panel().
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { onMount, untrack } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { ui } from '../context/ui.svelte';
  import { motion } from '../motion/motion.svelte';
  import Glyph, { type GlyphName } from '../components/Glyph.svelte';
  import Tip from '../components/tips/Tip.svelte';

  export type Tool = { key: string; label: string; glyph: GlyphName; pressed?: boolean; onclick: () => void; kbd?: string };
  let {
    id, label, tabs = [], tab = $bindable(''), tools = [], caption, hint, step, panelKey, sheet = $bindable(false), sheetBottom = 'calc(var(--layout-tabbar) + env(safe-area-inset-bottom))', keys = true, stage, panel,
  }: {
    id: string; label: string; tabs?: { key: string; label: string; n: number }[]; tab?: string; tools?: Tool[]; caption?: string;
    hint?: string; step?: { label: string; prev: () => void; next: () => void }; panelKey?: string | null; sheet?: boolean;
    stage: Snippet<[{ dir: number; focus: boolean }]>; panel?: Snippet; sheetBottom?: string; keys?: boolean;
  } = $props();

  const desk = new MediaQuery('(width >= 1024px)', true);
  let focus = $state(false);
  let dir = $state(1);
  let idle = $state(false);
  let hinted = $state(true);
  let interacted = $state(false);
  let frame = $state<HTMLElement>();
  const tabIndex = $derived(tabs.findIndex((t) => t.key === tab));

  function pickTab(k: string) {
    const to = tabs.findIndex((t) => t.key === k);
    if (to < 0 || k === tab) return;
    dir = to > tabIndex ? 1 : -1;
    tab = k;
    touched();
  }
  function tabKeys(e: KeyboardEvent) {
    if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return;
    e.preventDefault();
    const next = tabs[(tabIndex + (e.key === 'ArrowRight' ? 1 : -1) + tabs.length) % tabs.length];
    if (next) { pickTab(next.key); frame?.querySelector<HTMLElement>(`[data-tab="${CSS.escape(next.key)}"]`)?.focus(); }
  }

  // The hint: it shows until the first touch on the stage of this screen. Then the screen remembers it.
  const HINT = $derived(`longtail.hint.${id}`);
  onMount(() => { try { hinted = localStorage.getItem(HINT) === '1'; } catch { hinted = false; } });
  // Idle life: 1.8 s with no pointer move or key inside the frame.
  let idleTimer: ReturnType<typeof setTimeout> | undefined;
  /** Any pointer or key inside the frame counts as use. It ends idle life and the hint. It is an observer, not a control. */
  const watchUse = (node: HTMLElement) => {
    const move = () => { if (idle) touched(); };
    node.addEventListener('pointermove', move); node.addEventListener('pointerdown', touched); node.addEventListener('keydown', touched);
    return () => { node.removeEventListener('pointermove', move); node.removeEventListener('pointerdown', touched); node.removeEventListener('keydown', touched); };
  };
  function touched() {
    interacted = true;
    if (!hinted) { hinted = true; try { localStorage.setItem(HINT, '1'); } catch { /* Private window: no storage. */ } }
    idle = false;
    clearTimeout(idleTimer);
    if (!motion.reduced) idleTimer = setTimeout(() => (idle = true), 1800);
  }
  onMount(() => { if (!motion.reduced) idleTimer = setTimeout(() => (idle = true), 1800); return () => clearTimeout(idleTimer); });

  function toggleFocus() { focus = !focus; touched(); }
  /** F, [ and ]: they do nothing in an editable target, with a modifier, or while a shared dialog is open. */
  function onWindowKey(e: KeyboardEvent) {
    if (!keys || e.metaKey || e.ctrlKey || e.altKey || ui.blocking > 0) return;
    const t = e.target as HTMLElement | null;
    if (t?.closest?.('input, textarea, select, [contenteditable=""], [contenteditable="true"], [role="textbox"], [role="dialog"]')) return;
    if (e.key === 'f' || e.key === 'F') { e.preventDefault(); toggleFocus(); }
    else if (e.key === ']' && step) { e.preventDefault(); step.next(); touched(); }
    else if (e.key === '[' && step) { e.preventDefault(); step.prev(); touched(); }
  }
  $effect(() => {
    if (!focus) return;
    const esc = (e: KeyboardEvent) => { if (e.key === 'Escape') { e.stopPropagation(); focus = false; } };
    window.addEventListener('keydown', esc, true);
    return () => window.removeEventListener('keydown', esc, true);
  });
  // A new selection on the phone opens the sheet.
  $effect(() => { void panelKey; if (!desk.current && panelKey && untrack(() => interacted)) untrack(() => { sheet = true; }); });
  const allTools = $derived<Tool[]>([...tools, { key: 'focus', label: focus ? 'Leave focus (Esc)' : 'Expand the stage (F)', glyph: focus ? 'minimize-2' : 'maximize-2', pressed: focus, onclick: toggleFocus }]);
</script>

<svelte:window onkeydown={onWindowKey} />

{#snippet rail()}
  <div class="rail" role="toolbar" aria-label={`${label} tools`}>
    {#each allTools as t (t.key)}
      <Tip text={t.label}>
        {#snippet trigger(tp)}
          <button {...tp} type="button" class="tool" aria-pressed={t.pressed ?? undefined} aria-label={t.label} data-tool={t.key} onclick={() => { t.onclick(); touched(); }}>
            <Glyph name={t.glyph} />
          </button>
        {/snippet}
      </Tip>
    {/each}
  </div>
{/snippet}

<section class="frame" class:focus class:hand={!desk.current} data-idle={idle ? '' : undefined} data-component="Stage" data-stage={id} aria-label={label}
  bind:this={frame} {@attach watchUse}>
  <div class="head">
    {#if tabs.length}
      <div class="tabs" role="tablist" aria-label={`${label} sets`} tabindex="-1" onkeydown={tabKeys}>
        {#each tabs as t (t.key)}
          <button type="button" role="tab" class="tab" data-tab={t.key} aria-selected={t.key === tab} tabindex={t.key === tab ? 0 : -1} onclick={() => pickTab(t.key)}>
            {t.label}<span class="t-data tn">{t.n}</span>
          </button>
        {/each}
      </div>
    {/if}
    {#if hint}<p class="t-caption hint" class:gone={hinted} aria-hidden={hinted ? 'true' : undefined}>{desk.current ? hint : 'Tap to pick one; its details open below.'}</p>{/if}
    {#if focus}<p class="t-caption esc">Esc to leave focus</p>{/if}
  </div>

  <div class="body">
    <div class="stagecol">
      <div class="stagebox">
        <div class="canvas">{@render stage({ dir, focus })}</div>
        {#if desk.current}{@render rail()}{/if}
      </div>
      <div class="under">
        {#if step}
          <div class="stepper" role="group" aria-label="Step through">
            <button type="button" class="tool sm" aria-label="Previous" onclick={() => { step.prev(); touched(); }}><Glyph name="chevron-left" /></button>
            <span class="t-secondary sl" aria-live="polite">{step.label}</span>
            <button type="button" class="tool sm" aria-label="Next" onclick={() => { step.next(); touched(); }}><Glyph name="chevron-right" /></button>
          </div>
        {/if}
        {#if !desk.current}{@render rail()}{/if}
        {#if caption}<p class="t-secondary caption">{caption}</p>{/if}
      </div>
    </div>
    {#if panel && desk.current}
      <aside class="panel" aria-live="polite" aria-label="Selected">
        {#key panelKey}<div class="swap" data-swap>{@render panel()}</div>{/key}
      </aside>
    {/if}
  </div>
</section>

{#if panel && !desk.current && sheet && panelKey}
  <div class="sheet" role="dialog" aria-label="Selected" data-component="StageSheet" style:bottom={sheetBottom}>
    <button type="button" class="tool sm close" aria-label="Close" onclick={() => (sheet = false)}><Glyph name="x" /></button>
    {#key panelKey}<div class="swap" data-swap>{@render panel()}</div>{/key}
  </div>
{/if}

<style>
  .frame { position: relative; display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-3); min-width: 0; }
  .frame.hand .head { flex-wrap: wrap; }
  .frame.hand .hint { margin: 0; flex-basis: 100%; }
  .head { display: flex; align-items: center; gap: var(--size-4); min-height: var(--size-8); }
  .tabs { display: flex; flex-wrap: wrap; gap: var(--size-1); outline: none; }
  .frame.hand .tabs { flex-wrap: nowrap; overflow-x: auto; scrollbar-width: none; max-width: 100%; min-width: 0; }
  .frame.hand .tab { flex: none; }
  .tab { display: inline-flex; align-items: center; gap: 6px; height: var(--size-8); padding: 0 var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); background: none; color: var(--fg-muted); cursor: pointer; }
  .tab:hover { color: var(--fg); border-color: var(--border-strong); }
  .tab[aria-selected="true"] { color: var(--bg-app); background: var(--fg); border-color: var(--fg); }
  .tn { font-weight: 500; }
  .hint { margin: 0 0 0 auto; color: var(--fg-muted); opacity: 1; }
  .hint.gone { opacity: 0; visibility: hidden; }
  @media (prefers-reduced-motion: no-preference) { .hint { transition: opacity 300ms var(--ease-exit), visibility 0s linear 300ms; } }
  .esc { margin: 0 0 0 auto; color: var(--fg-muted); }
  .body { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-8); }
  @media (width >= 1024px) { .body { grid-template-columns: minmax(0, 1fr) 320px; gap: var(--size-10); } }
  .stagecol { display: grid; gap: var(--size-3); min-width: 0; }
  .stagebox { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--size-3); align-items: start; }
  .frame.hand .stagebox { grid-template-columns: minmax(0, 1fr); }
  .canvas { min-width: 0; }
  .rail { display: grid; gap: var(--size-2); }
  .frame.hand .rail { display: flex; gap: var(--size-2); }
  .tool { display: inline-grid; place-items: center; width: var(--control-tool); height: var(--control-tool); border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); background: var(--bg-app); color: var(--fg); cursor: pointer; }
  .tool:hover { border-color: var(--fg); }
  .tool:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .tool[aria-pressed="true"] { background: var(--fg); color: var(--bg-app); border-color: var(--fg); }
  .tool.sm { width: var(--size-8); height: var(--size-8); }
  .under { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-6); }
  .stepper { display: inline-flex; align-items: center; gap: var(--size-2); }
  .sl { min-width: 12ch; text-align: center; font-weight: 500; color: var(--fg); }
  .caption { flex: 1 1 320px; margin: 0; color: var(--fg-muted); text-wrap: pretty; }
  .panel { min-width: 0; padding-left: var(--size-6); border-left: 1px solid var(--border-subtle); }
  @media (prefers-reduced-motion: no-preference) { .panel { transition: opacity 200ms var(--ease-exit), translate 200ms var(--ease-exit); } }
  .swap > :global(*) { animation: stagger-in 360ms var(--ease-enter) both; }
  .swap > :global(:nth-child(2)) { animation-delay: 45ms; }
  .swap > :global(:nth-child(3)) { animation-delay: 90ms; }
  .swap > :global(:nth-child(4)) { animation-delay: 135ms; }
  .swap > :global(:nth-child(5)) { animation-delay: 180ms; }
  .swap > :global(:nth-child(n + 6)) { animation-delay: 225ms; }
  @keyframes -global-stagger-in { from { opacity: 0; translate: 0 12px; } }
  @media (prefers-reduced-motion: reduce) { .swap > :global(*) { animation: none; } }

  /* Focus: the stage takes the window, and the panel moves aside. */
  .frame.focus { position: fixed; inset: 0; z-index: var(--z-dialog); padding: var(--size-6) var(--size-8); background: var(--bg-app); align-content: start; overflow: auto; }
  .frame.focus .body { grid-template-columns: minmax(0, 1fr); }
  .frame.focus .panel { position: absolute; right: var(--size-8); top: var(--size-16); width: 300px; opacity: 0; translate: 24px 0; pointer-events: none; }

  .sheet { position: fixed; z-index: var(--z-inspector); left: 0; right: 0; max-height: 40dvh; overflow: auto;
    padding: var(--size-4) var(--space-gutter) var(--size-5); border-top: var(--rule-width, 1px) solid var(--rule-color, var(--border-subtle)); background: var(--bg-popover); box-shadow: var(--shadow-dialog, var(--shadow-ambient)); }
  @media (prefers-reduced-motion: no-preference) { .sheet { animation: stagger-in 240ms var(--ease-enter) both; } }
  .close { float: right; margin-left: var(--size-2); }
</style>
