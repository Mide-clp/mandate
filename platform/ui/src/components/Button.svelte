<!--
  Button: the one interactive control. Its look comes from tokens.
  Variants:
    primary: the accent fill, shadow.xs.
    accent: btn.accent. Use one per screen at most. It is for a brand whose primary is ink.
      It is the same as primary until the brand sets them apart.
    neutral: a filled surface with a quiet hairline and shadow.xs (secondary).
    destructive: a red label, with a red-tinted fill on hover.
    destructive-solid: the confirm button of a dialog.
    ghost: a quiet verb in a row. link: inline. tool: the stage tool; the on state is filled grey.
  Sizes: sm, md, lg, kill (control.sm 32, md 36, lg 44, xl 56). A brand can change them.
  Corners use radius.control (8 px by default; a brand can set a pill). sm uses radius.control-sm.
  Icon-only buttons are squares with the control height.
  Motion: on hover and focus-visible, the hover face (btn.*.fill) fades in over motion.fast.
  With btn.sweep at 100%, the face grows from the left over motion.fill instead.
  The label inverts below its edge, and the face exits to the right on leave.
  The fill is an aria-hidden copy of the label face. Its text is generated content (data-t).
  Thus accessible names and textContent contain the label one time only.
  With orb, the arrow of a trailing orb slides out and back in.
  Press: scale .97 plus the 10 percent layer. tool: .92 with a spring release. kill and link do not press.
  Pending keeps the variant surface, shows the spinner in place of the glyph and runs a 2 px progress line.
  Only clip-path, translate, scale and opacity animate. Reduced motion keeps each state and stops the movement.
  Ten states:
    default, hover, focus-visible, pressed, selected.
    unavailable: aria-disabled, with a reason tooltip and an sr-only description.
    pending: the width stays the same.
    error: a line below the control, with Retry.
    empty: a sentence in place of the button.
    loading: a skeleton pill.
  While the app is paused (the paused prop, else ui.paused), each primary and accent button renders as neutral.
  Exceptions: the button that resumes the app, and a button with allowWhilePaused.
  data-variant, data-size and data-state copy the props for tests.
  The data-component of a caller has priority (for example, HaltControl).
  Stories force pointer states through .storybook/preview.css.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLButtonAttributes } from 'svelte/elements';
  import Glyph, { type GlyphName } from './Glyph.svelte';
  import Tip from './tips/Tip.svelte';
  import { ui } from '../context/ui.svelte';

  type Variant = 'primary' | 'accent' | 'neutral' | 'destructive' | 'destructive-solid' | 'ghost' | 'link' | 'tool';
  type Size = 'sm' | 'md' | 'lg' | 'kill';
  let {
    variant = 'neutral', size = 'md', glyph, selected = false, unavailable, pending = false, pendingLabel = 'Working...',
    error, empty, loading = false, onclick, onretry, type = 'button', href, current = false, allowWhilePaused = false,
    iconOnly = false, orb = false, paused, class: className = '', children, ...rest
  }: {
    variant?: Variant; size?: Size; glyph?: GlyphName; selected?: boolean; unavailable?: string; pending?: boolean; pendingLabel?: string;
    error?: string; empty?: string; loading?: boolean; onclick?: (e: MouseEvent) => void; onretry?: () => void; type?: 'button' | 'submit';
    href?: string; current?: boolean; allowWhilePaused?: boolean; iconOnly?: boolean; orb?: boolean; class?: string;
    /** The app is paused or halted. A primary renders as neutral unless allowWhilePaused is set. Default: ui.paused. */
    paused?: boolean;
    children?: Snippet;
    /** Goes to the anchor when href is set (external links). */
    target?: string; rel?: string;
  } & Omit<HTMLButtonAttributes, 'type' | 'onclick' | 'class'> = $props();

  const uid = $props.id();
  const reasonId = `${uid}-reason`;
  const errorId = `${uid}-error`;
  let el = $state<HTMLElement | null>(null);
  let face = $state<HTMLElement | null>(null);
  let lockedWidth = $state<number | null>(null);
  let pressed = $state(false);
  let leaving = $state(false);

  const effectiveVariant = $derived<Variant>((variant === 'primary' || variant === 'accent') && (paused ?? ui.paused) && !allowWhilePaused ? 'neutral' : variant);
  const tool = $derived(effectiveVariant === 'tool');
  const round = $derived(iconOnly || tool);
  const isUnavailable = $derived(!!unavailable);
  const inert = $derived(isUnavailable || pending || loading);
  const canSelect = $derived(effectiveVariant === 'neutral' || effectiveVariant === 'destructive' || effectiveVariant === 'ghost' || tool);
  const isSelected = $derived(canSelect && (selected || current));
  const logical = $derived(
    loading ? 'loading' : empty ? 'empty' : pending ? 'pending' : isUnavailable ? 'unavailable' : error ? 'error' : isSelected ? 'selected' : 'default',
  );
  const scales = $derived(size !== 'kill' && effectiveVariant !== 'link');
  /** The growing fill: on each pill, but not on the inline link or the round tool. The tool lifts instead. */
  const fills = $derived(effectiveVariant !== 'link' && !tool);

  $effect.pre(() => { if (pending && el && lockedWidth === null) lockedWidth = el.offsetWidth; if (!pending) lockedWidth = null; });

  function click(e: MouseEvent) { if (inert) { e.preventDefault(); return; } onclick?.(e); }
  function keydown(e: KeyboardEvent) { if (inert || !scales) return; if (e.key === ' ' || e.key === 'Enter') pressed = true; }
  function release() { pressed = false; }
  function blur() { pressed = false; leaving = true; }
  const glyphSize = $derived<16 | 20>(size === 'sm' ? 16 : round || size === 'lg' || size === 'kill' ? 20 : 16);

  /**
   * Copies the label face into the inverted fill face. Each text node becomes a span[data-t].
   * The ::before of the span prints the text. Thus the text shows, but it is not in textContent or the accessibility tree.
   * The copy drops ids and live regions.
   */
  function mirror(node: HTMLElement, src: HTMLElement | null) {
    let mo: MutationObserver | null = null;
    const sync = (from: HTMLElement) => {
      const c = from.cloneNode(true) as HTMLElement;
      const walker = document.createTreeWalker(c, NodeFilter.SHOW_TEXT);
      const texts: Text[] = [];
      while (walker.nextNode()) texts.push(walker.currentNode as Text);
      for (const t of texts) {
        // The browser does not render whitespace between flex items. As a span, it becomes an extra item and makes the gap wider.
        if (!t.data.trim() && t.parentNode === c) { t.remove(); continue; }
        const s = document.createElement('span'); s.dataset.t = t.data; t.replaceWith(s);
      }
      c.querySelectorAll('[id], [aria-live], [aria-label]').forEach((n) => { n.removeAttribute('id'); n.removeAttribute('aria-live'); n.removeAttribute('aria-label'); });
      node.replaceChildren(...Array.from(c.childNodes));
    };
    const watch = (from: HTMLElement | null) => {
      mo?.disconnect();
      if (!from) return;
      sync(from);
      mo = new MutationObserver(() => sync(from));
      mo.observe(from, { subtree: true, childList: true, characterData: true, attributes: true });
    };
    watch(src);
    return { update: watch, destroy: () => mo?.disconnect() };
  }
</script>

{#snippet content()}
  {#if pending}
    <Glyph name="loader-circle" size={16} class="spin" />
  {:else if isSelected && !current && !tool}
    <Glyph name="check" size={glyphSize} />
  {:else if glyph}
    <Glyph name={glyph} size={glyphSize} />
  {/if}
  {#if pending && !round}
    <span class="text" aria-live="polite">{pendingLabel}</span>
  {:else if children}
    <span class="text">{@render children()}</span>
  {/if}
  {#if orb && !round}
    <span class="orb"><Glyph name="arrow-right" size={16} class="a1" /><Glyph name="arrow-right" size={16} class="a2" /></span>
  {/if}
{/snippet}

{#snippet control(tipProps: Record<string, unknown>)}
  <svelte:element
    this={href && !inert ? 'a' : 'button'}
    bind:this={el}
    data-component="Button"
    {...rest}
    {...tipProps}
    href={href && !inert ? href : undefined}
    type={href ? undefined : type}
    class="btn {className}"
    class:icon-only={round}
    class:has-orb={orb && !round}
    data-variant={effectiveVariant}
    data-size={size}
    data-state={logical}
    data-pressed={pressed ? 'true' : undefined}
    data-leave={leaving ? 'true' : undefined}
    aria-pressed={isSelected && !current ? 'true' : undefined}
    aria-current={current ? 'page' : undefined}
    aria-disabled={inert ? 'true' : undefined}
    aria-busy={pending ? 'true' : undefined}
    aria-describedby={isUnavailable ? reasonId : error ? errorId : undefined}
    style:min-inline-size={lockedWidth ? `${lockedWidth}px` : undefined}
    onclick={click}
    onkeydown={keydown}
    onkeyup={release}
    onblur={blur}
    onfocus={() => (leaving = false)}
    onpointerenter={() => (leaving = false)}
    onpointerleave={() => (leaving = true)}
  >
    <span class="face" bind:this={face}>{@render content()}</span>
    {#if fills}<span class="face inv" aria-hidden="true" use:mirror={face} ontransitionend={(e) => { if (leaving && !el?.matches(':hover, :focus-visible') && e.propertyName === 'clip-path') leaving = false; }}></span>{/if}
    {#if pending}<span class="progress" aria-hidden="true"></span>{/if}
  </svelte:element>
{/snippet}

{#if loading}
  <span class="btn skel" class:icon-only={round} data-component="Button" data-variant={effectiveVariant} data-state="loading" data-size={size} aria-hidden="true"></span>
{:else if empty}
  <span class="btn-empty t-secondary" data-component="Button" data-state="empty">{empty}</span>
{:else}
  <span class="btn-wrap" class:block={size === 'kill' || !!error}>
    {#if isUnavailable}
      <Tip text={unavailable ?? ''}>
        {#snippet trigger(props)}{@render control(props)}{/snippet}
      </Tip>
      <span id={reasonId} class="sr-only">{unavailable}</span>
    {:else}
      {@render control({})}
    {/if}
    {#if error}
      <p class="btn-error t-caption" id={errorId} role="status">
        <Glyph name="circle-alert" size={16} />
        <span>{error}</span>
        {#if onretry}<button type="button" class="btn-retry link" onclick={onretry}>Retry</button>{/if}
      </p>
    {/if}
  </span>
{/if}

<style>
  .btn-wrap { display: inline-flex; flex-direction: column; align-items: flex-start; gap: var(--size-1); max-width: 100%; vertical-align: middle; }
  .btn-wrap.block { display: flex; width: 100%; }

  /* Each variant sets five colours. The box, the fill face and the orb use them. */
  .btn {
    --b-bg: var(--bg-surface, var(--bg-app)); --b-fg: var(--fg); --b-border: var(--btn-border); --b-shadow: var(--shadow-xs); --b-fill: var(--btn-neutral-fill); --b-fill-fg: var(--btn-neutral-fill-fg); --b-hover-border: var(--border-hover);
    position: relative; isolation: isolate; overflow: hidden; display: inline-flex; align-items: center; justify-content: center; flex: none;
    border-radius: var(--radius-control, var(--radius-md)); border: 1px solid var(--b-border); background: var(--b-bg); color: var(--b-fg);
    box-shadow: var(--b-shadow, none);
    font-family: var(--font-ui, var(--font-sans)); font-weight: 500; letter-spacing: 0; text-align: center;
    white-space: nowrap; cursor: pointer; text-decoration: none; user-select: none; -webkit-tap-highlight-color: transparent;
  }
  .btn[data-variant="primary"] { --b-bg: var(--btn-primary-bg); --b-fg: var(--btn-primary-fg); --b-border: var(--btn-primary-bg); --b-hover-border: var(--b-fill); --b-fill: var(--btn-primary-fill); --b-fill-fg: var(--btn-primary-fill-fg); }
  .btn[data-variant="accent"] { --b-bg: var(--btn-accent-bg); --b-fg: var(--btn-accent-fg); --b-border: var(--btn-accent-bg); --b-hover-border: var(--b-fill); --b-fill: var(--btn-accent-fill); --b-fill-fg: var(--btn-accent-fill-fg); }
  .btn[data-variant="destructive"] { --b-fg: var(--fg-danger); --b-hover-border: var(--border-danger-subtle); --b-fill: var(--btn-danger-fill); --b-fill-fg: var(--btn-danger-fill-fg); }
  .btn[data-variant="destructive-solid"] { --b-bg: var(--solid-danger); --b-fg: var(--solid-danger-contrast); --b-border: var(--solid-danger); --b-hover-border: var(--b-fill); --b-fill: var(--btn-danger-solid-fill); --b-fill-fg: var(--btn-danger-solid-fill-fg); }
  .btn[data-variant="ghost"] { --b-bg: transparent; --b-border: transparent; --b-shadow: none; --b-hover-border: transparent; --b-fill: var(--btn-ghost-fill); --b-fill-fg: var(--btn-ghost-fill-fg); }
  .btn[data-variant="tool"] { --b-border: var(--tool-border); }

  /* Sizes: control.sm, md, lg and the 56 px phone kill bar. The face has the padding, so the fill face aligns exactly. */
  .btn[data-size="sm"] { border-radius: var(--radius-control-sm, var(--radius-control, var(--radius-md))); height: var(--control-sm); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); --pad: 10px; --gap: 6px; --orb: 18px; --h: var(--control-sm); }
  .btn[data-size="md"] { height: var(--control-md); font-size: var(--text-body); line-height: var(--text-body-lh); --pad: var(--size-3); --gap: 6px; --orb: 20px; --h: var(--control-md); }
  .btn[data-size="lg"] { height: var(--control-lg); font-size: var(--text-body); line-height: var(--text-body-lh); --pad: var(--size-5); --gap: var(--size-2); --orb: 28px; --h: var(--control-lg); }
  .btn[data-size="kill"] { height: var(--control-xl); width: 100%; font-size: var(--text-body); line-height: var(--text-body-lh); --pad: var(--size-5); --gap: var(--size-2); --orb: 28px; --h: var(--control-xl); }
  .btn.icon-only[data-size="sm"] { width: var(--control-sm); --pad: 0px; }
  .btn.icon-only[data-size="md"] { width: var(--control-md); --pad: 0px; }
  .btn.icon-only[data-size="lg"] { width: var(--control-lg); --pad: 0px; }
  .btn[data-variant="tool"][data-size="md"] { width: var(--control-tool); height: var(--control-tool); }
  .btn.icon-only .text { display: none; }

  .face { display: inline-flex; align-items: center; justify-content: center; gap: var(--gap); height: 100%; padding-inline: var(--pad); --orb-ink: var(--b-bg); }
  .btn.has-orb .face { padding-inline-end: calc((var(--h) - 2px - var(--orb)) / 2); }
  .btn.icon-only .face { width: 100%; }
  .text { display: inline-block; }
  /* Glyphs align to the center of the label line box, moved to its x-height, so arrows align with lowercase letters. */
  .face :global(.glyph) { vertical-align: 0; translate: 0 -0.5px; }
  .btn.icon-only .face :global(.glyph) { translate: none; }

  /* The hover face: the same layout, with the btn.*.fill colours. By default it fades in place.
     With btn.sweep (100%), it shows from the left and exits to the right on leave. */
  .inv { position: absolute; inset: 0; z-index: 1; border-radius: inherit; background: var(--b-fill); color: var(--b-fill-fg); --orb-ink: var(--b-fill); pointer-events: none; opacity: 0; clip-path: inset(0 var(--btn-sweep, 0%) 0 0); }
  .btn[data-leave="true"] .inv { clip-path: inset(0 0 0 var(--btn-sweep, 0%)); }
  .inv :global([data-t])::before { content: attr(data-t); }
  .btn[data-variant="ghost"] .face { --orb-ink: var(--bg-app); }
  @media (hover: hover) { .btn:hover .inv { clip-path: inset(0); opacity: 1; } }
  .btn:focus-visible .inv { clip-path: inset(0); opacity: 1; }
  /* The hairline gets the fill colour when the pointer arrives. The border clips the fill face.
     Thus the outline closes first and the fill sweeps into it. No edge of the rest colour stays. */
  @media (hover: hover) { .btn:not([aria-disabled="true"], [data-variant="link"], [data-variant="tool"]):hover { border-color: var(--b-hover-border, var(--b-fill)); } }
  .btn:not([aria-disabled="true"], [data-variant="link"], [data-variant="tool"]):focus-visible { border-color: var(--b-hover-border, var(--b-fill)); }
  .btn:is([aria-disabled="true"]) .inv { display: none; }

  /* Trailing arrow orb: a solid disc in the label colour. Its arrow slides out to the right, and a second arrow slides in. */
  .orb { position: relative; display: inline-grid; place-items: center; width: var(--orb); height: var(--orb); margin-inline-start: 2px; border-radius: var(--radius-pill); background: currentColor; overflow: hidden; flex: none; }
  .orb :global(.glyph) { grid-area: 1 / 1; color: var(--orb-ink); translate: none; }
  .orb :global(.a2) { translate: -160% 0; }
  @media (hover: hover) {
    .btn:hover .orb :global(.a1) { translate: 160% 0; }
    .btn:hover .orb :global(.a2) { translate: 0 0; }
  }
  .btn:focus-visible .orb :global(.a1) { translate: 160% 0; }
  .btn:focus-visible .orb :global(.a2) { translate: 0 0; }

  .btn[data-variant="link"] { height: auto; padding: 0; border: 0; border-radius: 0; overflow: visible; background: none; font: inherit; font-weight: 400; text-decoration: underline; text-decoration-thickness: 1px; text-underline-offset: 2px; cursor: pointer; display: inline; vertical-align: baseline; }
  .btn[data-variant="link"] .face { display: inline; padding: 0; height: auto; }
  a.btn { cursor: pointer; }
  .btn[aria-disabled="true"] { cursor: default; } /* Unavailable or in flight: the arrow cursor. The reason tip gives the reason. */
  /* Link: the underline stays at rest. On hover and focus, a red stroke draws in from the left. */
  .btn[data-variant="link"]::before { content: ""; position: absolute; left: 0; right: 0; bottom: 0.11em; height: 1px; background: var(--link-hover); scale: 0 1; transform-origin: left; pointer-events: none; }
  @media (hover: hover) { .btn[data-variant="link"]:hover::before { scale: 1 1; } }
  .btn[data-variant="link"]:focus-visible::before { scale: 1 1; }

  /* State layer: one film above the two faces. On a filled (hovered) pill, it uses the label colour of the fill. */
  .btn::after { content: ""; position: absolute; inset: 0; z-index: 2; border-radius: inherit; background: var(--layer-c, currentColor); opacity: 0; pointer-events: none; transition: opacity var(--motion-fast) var(--ease-in-place); }
  .btn[data-variant="link"]::after { content: none; }
  @media (hover: hover) {
    .btn:hover { --layer-c: var(--b-fill-fg); }
    .btn[data-variant="tool"]:hover::after { opacity: var(--layer-hover); }
    .btn:is([aria-pressed="true"], [aria-current]):hover::after { opacity: var(--layer-hover); }
  }
  .btn:focus-visible { --layer-c: var(--b-fill-fg); }
  .btn:is(:active, [data-pressed="true"])::after { opacity: var(--layer-pressed); }
  .btn:is([aria-pressed="true"], [aria-current])::after { opacity: var(--layer-selected); }
  .btn:is([aria-pressed="true"], [aria-current]):is(:active, [data-pressed="true"])::after { opacity: var(--layer-selected-active); }
  .btn:is([aria-disabled="true"], [aria-busy="true"], [data-state="loading"])::after { opacity: 0; }

  /* Selected (toggle, segmented choice, nav tab): a filled face and a stronger hairline. tool: filled (tool.on). */
  .btn:is([aria-pressed="true"], [aria-current]):not([data-variant="tool"]) { --b-bg: var(--bg-element); --b-border: var(--border-hover); --b-shadow: none; }
  .btn:is([aria-pressed="true"], [aria-current])::after { opacity: 0; }
  .btn[data-variant="tool"][aria-pressed="true"] { --b-bg: var(--tool-on-bg); --b-fg: var(--tool-on-fg); --b-border: var(--border-hover); --b-shadow: none; }
  .btn[data-variant="tool"][aria-pressed="true"]::after { opacity: 0; }
  @media (hover: hover) { .btn[data-variant="tool"]:hover { --b-border: var(--tool-border-hover); } .btn[data-variant="tool"][aria-pressed="true"]:hover { --b-border: var(--border-hover); } }

  /* Unavailable: all variants use the same surface. The accent and the red must not show an action that is not possible. */
  .btn[aria-disabled="true"]:not([aria-busy="true"]) { --b-bg: var(--bg-subtle); --b-fg: var(--fg-muted); --b-border: var(--btn-border-quiet); --b-shadow: none; }
  .btn[data-variant="link"][aria-disabled="true"] { border: 0; }
  /* Pending keeps the variant surface. Neutral and ghost labels become muted. The line below them shows the progress. */
  .btn[aria-busy="true"]:is([data-variant="neutral"], [data-variant="ghost"]) { --b-fg: var(--fg-muted); }
  .progress { position: absolute; left: 0; right: 0; bottom: 0; height: 2px; z-index: 3; overflow: hidden; pointer-events: none; }
  .progress::before { content: ""; position: absolute; inset: 0 auto 0 0; width: 40%; background: currentColor; opacity: 0.9; }
  :global(.btn .spin) { animation: spin var(--motion-spin) linear infinite; }

  @media (prefers-reduced-motion: no-preference) {
    .inv { transition: clip-path var(--motion-fill) var(--ease-studio), opacity var(--motion-fast) var(--ease-in-place); }
    .btn[data-leave="true"] .inv { transition-duration: var(--motion-enter); }
    .orb :global(.glyph) { transition: translate var(--motion-fill) var(--ease-studio); }
    .btn[data-variant="link"]::before { transition: scale var(--motion-exit) var(--ease-exit); }
    .btn[data-variant="link"]:is(:hover, :focus-visible)::before { transition: scale var(--motion-enter) var(--ease-enter); }
    .btn:not([data-size="kill"], [data-variant="link"]) { transition: scale var(--motion-fast) var(--ease-enter), translate var(--motion-lift) var(--ease-studio); }
    .btn:not([data-size="kill"], [data-variant="link"], [aria-disabled="true"]):is(:active, [data-pressed="true"]) { scale: 0.97; }
    /* Tool: lifts 2 px on hover, presses to .92 and springs back. */
    .btn[data-variant="tool"]:not([aria-disabled="true"]) { transition: scale var(--motion-lift) var(--ease-spring), translate var(--motion-lift) var(--ease-studio); }
    @media (hover: hover) { .btn[data-variant="tool"]:not([aria-disabled="true"]):hover { translate: 0 -2px; } }
    .btn[data-variant="tool"]:not([aria-disabled="true"]):is(:active, [data-pressed="true"]) { scale: 0.92; transition-duration: var(--motion-fast); }
    .progress::before { animation: btn-progress var(--motion-progress) var(--ease-in-place) infinite; }
  }
  @media (prefers-reduced-motion: reduce) {
    :global(.btn .spin) { animation: none; }
    .progress::before { width: 100%; opacity: 0.4; }
  }
  .btn[data-size="kill"]::after { transition: none; }

  .skel { display: inline-block; height: var(--control-md); width: 72px; border: 0; background: var(--bg-element); animation: skeleton-pulse var(--motion-loop) ease-in-out infinite alternate; }
  .skel[data-size="sm"] { height: var(--control-sm); } .skel[data-size="lg"] { height: var(--control-lg); } .skel[data-size="kill"] { height: var(--control-xl); width: 100%; }
  .skel.icon-only { width: var(--control-md); } .skel.icon-only[data-size="sm"] { width: var(--control-sm); } .skel.icon-only[data-size="lg"] { width: var(--control-lg); } .skel[data-variant="tool"][data-size="md"] { width: var(--control-tool); height: var(--control-tool); }
  .skel:hover { animation-play-state: paused; }
  @media (prefers-reduced-motion: reduce) { .skel { animation: none; opacity: 0.7; } }
  .btn-empty { color: var(--fg-muted); }
  .btn-error { display: inline-flex; align-items: center; gap: var(--size-1); color: var(--fg-danger); }
  .btn-retry { color: inherit; cursor: pointer; text-decoration: underline; text-decoration-thickness: 1px; text-underline-offset: 2px; }

  @keyframes -global-btn-progress { from { translate: -100% 0; } to { translate: 250% 0; } }
</style>
