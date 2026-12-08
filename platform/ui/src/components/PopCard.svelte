<!--
  PopCard: one card on the Home desk.
  At rest, a card shows a kicker, one big figure, one plain line and a small live illustration.
  It rises into place the first time it scrolls into view (reveal).
  It leans up to 3 degrees toward the pointer (tilt).
  It lifts on hover (.fx-card: a filled card with a shadow that rises). A hard shadow shows only when a brand sets card.offset.
  A click opens the full detail. The card morphs into a centred panel (a View Transition, 280 ms).
  The page behind the panel is inert.
  Escape, the close button or a click outside morphs the panel back into its card.
  Character shortcuts are off while the panel is open. Thus a key for the panel does not decide a coin behind it.
  With no View Transitions, or with reduced motion, the panel only appears.
  Props: id, kicker, line, title (the panel heading), tone ('paper' or 'ink'), span (desk columns), i (stagger
  index), open (bindable; set it to false from outside to close at once, for example before another dialog opens),
  and the snippets figure, viz (decorative) and detail (rendered only while open).
  Hooks: [data-pop={id}] on the card button, [data-pop-panel={id}] on the open dialog.
-->
<script lang="ts">
  import { flushSync, untrack, type Snippet } from 'svelte';
  import Button from './Button.svelte';
  import Glyph from './Glyph.svelte';
  import { tilt } from '../motion/pointer';
  import { reveal } from '../motion/reveal';
  import { motion } from '../motion/motion.svelte';
  import { ui } from '../context/ui.svelte';

  let { id, kicker, line, title, tone = 'paper', span = 1, i = 0, open = $bindable(false), figure, viz, detail }: {
    id: string; kicker: string; line: string; title: string; tone?: 'paper' | 'ink'; span?: 1 | 2 | 3; i?: number; open?: boolean;
    figure: Snippet; viz?: Snippet; detail: Snippet;
  } = $props();

  let card = $state<HTMLButtonElement>();
  let dlg = $state<HTMLDialogElement>();
  let panel = $state<HTMLDivElement>();
  let rendered = $state(false);
  let unblock: (() => void) | null = null;
  const name = $derived(`pop-${id}`);
  type VT = { finished: Promise<void> };
  /** Runs fn inside a View Transition when the browser has them and motion is allowed.
   * Otherwise it runs fn directly and marks the dialog data-plain. Then the panel uses its own short pop, not the morph. */
  const morph = (fn: () => void): VT | null => {
    const d = document as Document & { startViewTransition?: (cb: () => void) => VT };
    const plain = !d.startViewTransition || motion.reduced;
    if (dlg) dlg.toggleAttribute('data-plain', plain);
    if (plain) { fn(); return null; }
    return d.startViewTransition(fn);
  };

  function show() {
    if (!dlg || !card || !panel || dlg.open) return;
    rendered = true;
    open = true;
    flushSync();
    unblock ??= ui.block();
    card.style.viewTransitionName = name;
    morph(() => { card!.style.viewTransitionName = ''; panel!.style.viewTransitionName = name; dlg!.showModal(); });
  }
  function settle() { unblock?.(); unblock = null; rendered = false; if (panel) panel.style.viewTransitionName = ''; if (card) card.style.viewTransitionName = ''; }
  function hide() {
    if (!dlg?.open) return;
    const vt = morph(() => { panel!.style.viewTransitionName = ''; card!.style.viewTransitionName = name; dlg!.close(); open = false; flushSync(); });
    if (vt) vt.finished.then(settle, settle); else settle();
  }
  // Closed from outside (open set to false): close at once, with no morph. Thus another dialog can take the top layer.
  $effect(() => { if (!open) untrack(() => { if (dlg?.open) { dlg.close(); settle(); } }); });
  $effect(() => () => { unblock?.(); unblock = null; });
</script>

<div class="cell" data-tone={tone} data-span={span} style:--span={span} {@attach reveal(i)}>
  <button {@attach (n) => { card = n; }} type="button" class="pop fx-card" data-pop={id} aria-haspopup="dialog" aria-expanded={open} onclick={show}>
    <span class="face" use:tilt={{ max: 3 }}>
      <span class="kicker t-label">{kicker}<span class="open-hint" aria-hidden="true"><Glyph name="maximize-2" /></span></span>
      <span class="figure">{@render figure()}</span>
      <span class="line">{line}</span>
      {#if viz}<span class="viz" aria-hidden="true">{@render viz()}</span>{/if}
    </span>
  </button>
</div>

<dialog {@attach (n) => { dlg = n; }} class="sheet" data-tone={tone} data-pop-panel={rendered ? id : undefined} aria-labelledby={`${name}-h`}
  oncancel={(e) => { e.preventDefault(); hide(); }} onclick={(e) => { if (e.target === dlg) hide(); }}>
  <div {@attach (n) => { panel = n; }} class="panel">
    <header class="head">
      <div>
        <p class="t-label kicker">{kicker}</p>
        <h2 id={`${name}-h`} class="title">{title}</h2>
      </div>
      <Button variant="ghost" size="sm" iconOnly glyph="x" aria-label="Close" title="Close (Esc)" onclick={hide}>Close</Button>
    </header>
    <div class="body">{#if rendered}{@render detail()}{/if}</div>
  </div>
</dialog>

<style>
  .cell { grid-column: span var(--span); min-width: 0; display: grid; }
  .pop { display: grid; width: 100%; min-height: 248px; padding: 0; border: 0; border-radius: var(--radius-card, var(--radius-lg)); color: var(--fg); font: inherit; text-align: left; cursor: pointer; }
  .pop:focus-visible { outline: 2px solid var(--ring); outline-offset: 3px; }
  .face { display: grid; grid-template-rows: auto auto auto 1fr; gap: var(--size-1); padding: var(--size-5) var(--size-5) var(--size-4); min-width: 0; }
  .kicker { display: flex; justify-content: space-between; align-items: center; color: var(--fg-muted); }
  .open-hint { display: inline-flex; color: var(--fg-muted); opacity: 0.5; }
  @media (hover: hover) { .pop:hover .open-hint { opacity: 1; color: var(--fg); } }
  .figure { display: block; margin-top: var(--size-3); font-family: var(--font-figure); font-size: var(--text-display); line-height: var(--text-display-lh); letter-spacing: var(--tracking-display); font-weight: var(--weight-title, 600); font-variant-numeric: var(--figure-numeric); }
  .line { display: block; color: var(--fg-muted); max-width: 44ch; }
  .viz { display: block; align-self: end; margin-top: var(--size-4); min-width: 0; }
  /* A card across the full desk is a spread: the words on the left, the illustration on the right. */
  @media (width >= 1024px) {
    .cell[data-span="3"] .face { grid-template-columns: minmax(0, 5fr) minmax(0, 7fr); grid-template-rows: auto auto 1fr; column-gap: var(--size-7, 48px); }
    .cell[data-span="3"] .kicker { grid-column: 1 / -1; }
    .cell[data-span="3"] .viz { grid-column: 2; grid-row: 2 / span 2; align-self: center; margin-top: 0; }
  }
  /* Ink tone: the one inverted card on the desk. */
  .cell[data-tone="ink"] .pop { color: var(--bg-app); }
  .cell[data-tone="ink"] .pop::after { background: var(--fg); box-shadow: none; }
  .cell[data-tone="ink"] .pop::before { background: var(--fg-danger); } /* An ink shadow is not visible on ink. */
  .cell[data-tone="ink"] .kicker, .cell[data-tone="ink"] .line, .cell[data-tone="ink"] .open-hint { color: var(--bg-app); }
  .cell[data-tone="ink"] .line { opacity: 0.72; }
  .cell[data-tone="ink"] .pop:focus-visible { outline-color: var(--fg); }

  .sheet { width: 100vw; height: 100dvh; max-width: none; max-height: none; margin: 0; padding: var(--size-4); border: 0; background: transparent; display: grid; place-items: center; overflow: auto; }
  .sheet:not([open]) { display: none; }
  .sheet::backdrop { background: var(--scrim); }
  .panel { width: min(100%, 760px); max-height: min(86dvh, 880px); overflow: auto; background: var(--bg-popover); color: var(--fg); border: 1px solid var(--border-subtle); border-radius: var(--radius-card, var(--radius-lg)); box-shadow: var(--shadow-dialog, var(--shadow-ambient)); }
  .sheet[data-tone="ink"] .panel, .sheet[data-tone="ink"] .head { background: var(--fg); color: var(--bg-app); }
  .head { position: sticky; top: 0; z-index: 1; display: flex; justify-content: space-between; align-items: start; gap: var(--size-4); padding: var(--size-5) var(--size-5) var(--size-3); background: var(--bg-popover); border-bottom: 1px solid var(--border-subtle); }
  .head .kicker { margin: 0; }
  .title { margin: var(--size-1) 0 0; font-size: var(--text-h1); line-height: var(--text-h1-lh); letter-spacing: var(--tracking-h1); font-weight: var(--weight-title, 600); }
  .body { padding: var(--size-4) var(--size-5) var(--size-5); }
  .sheet[data-tone="ink"] .body { padding: 0; }

  @media (prefers-reduced-motion: no-preference) {
    .cell:global([data-reveal="wait"]) { opacity: 0; }
    .cell:global([data-reveal="in"]) { animation: card-rise 560ms calc(var(--i, 0) * 70ms) var(--ease-studio) both; }
    .sheet:global([open][data-plain]) .panel { animation: panel-pop 200ms var(--ease-enter) both; }
  }
  @keyframes -global-card-rise { from { opacity: 0; transform: perspective(900px) translateY(28px) rotateX(9deg); } }
  @keyframes -global-panel-pop { from { opacity: 0; scale: 0.96; } }
</style>
