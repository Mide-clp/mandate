<!--
  RailButton: one 38 px round tool on the rail of a stage. Tools are near the object, and their state is visible.
  It shows an icon only, or a short text face for a cycling tool (24h, 7d).
  Thus it has a label and a designed tooltip (the tip, or the label when the tool has no other words).
  It has aria-pressed when it toggles. The on state is filled (tool.on).
  The face presses to .92 below the pointer. Below 1024, the touch target is 44 px.
  Props: label (accessible name), tip (tooltip sentence; default: the label), glyph (a Glyph name) or icon (24 px
  path d strings drawn at 1.5 px), text (the short face), pressed (undefined for a plain or cycling action), flip
  (mirror the glyph), kbd (the key, shown in the tooltip only when keys are on), side (tooltip side, default right), onclick.
-->
<script lang="ts">
  import Glyph, { type GlyphName } from './Glyph.svelte';
  import Tip from './tips/Tip.svelte';
  let { label, tip, glyph, icon, text, pressed, flip = false, kbd, side = 'right', onclick }: {
    label: string; tip?: string; glyph?: GlyphName; icon?: string[]; text?: string; pressed?: boolean; flip?: boolean; kbd?: string;
    side?: 'right' | 'bottom' | 'top' | 'left'; onclick: () => void;
  } = $props();
</script>

<Tip text={tip ?? label} {kbd} {side}>
  {#snippet trigger(tp)}
    <button {...tp} type="button" class="rail-btn" class:flip aria-label={label} aria-pressed={pressed} {onclick} data-component="RailButton">
      {#if glyph}<Glyph name={glyph} />{/if}
      {#if icon}<svg viewBox="0 0 24 24" role="presentation" focusable="false">{#each icon as d (d)}<path {d} />{/each}</svg>{/if}
      {#if text}<span class="txt">{text}</span>{/if}
    </button>
  {/snippet}
</Tip>

<style>
  .rail-btn { position: relative; display: grid; place-items: center; width: var(--control-tool); height: var(--control-tool); padding: 0; border: 1px solid var(--btn-border); border-radius: var(--radius-control); background: var(--bg-surface, var(--bg-app)); color: var(--fg); box-shadow: var(--shadow-xs); cursor: pointer; }
  .rail-btn::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: currentColor; opacity: 0; pointer-events: none; }
  @media (hover: hover) { .rail-btn:hover { border-color: var(--border-hover); } .rail-btn:hover::after { opacity: var(--layer-hover); } }
  .rail-btn:active::after { opacity: var(--layer-pressed); }
  .rail-btn:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; box-shadow: 0 0 0 6px var(--ring-contrast); }
  .rail-btn[aria-pressed="true"] { background: var(--tool-on-bg); border-color: var(--border-hover); color: var(--tool-on-fg); box-shadow: none; }
  .flip :global(.glyph) { transform: scaleX(-1); }
  svg { width: 17px; height: 17px; fill: none; stroke: currentColor; stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; }
  .txt { font-family: var(--font-micro); font-size: var(--text-micro); line-height: var(--text-micro-lh); font-weight: 500; }
  @media (prefers-reduced-motion: no-preference) { .rail-btn { transition: scale var(--motion-fast) var(--ease-enter); } .rail-btn:active { scale: 0.92; } }
  @media (width < 1024px) { .rail-btn { width: var(--row-touch); height: var(--row-touch); } }
</style>
