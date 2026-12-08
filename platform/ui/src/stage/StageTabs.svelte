<!--
  StageTabs: the specimens of the stage as tabs. APG tabs with roving tabindex.
  Left and Right move and select. Home and End go to the ends.
  Each tab shows an optional round thumbnail, a name in ink and an optional second line.
  A stepper at the end shows the position ("2 of 10"), with previous and next.
  A selection calls onselect(key, dir) with dir -1 or 1. Thus the stage can leave in the direction that you came from.
  Looks (the structure only; colours, radii and shadows still come from tokens):
    cards (default): a row of 168 px cards. The selected card has an ink ring.
    segmented: a track on bg.element. The selected tab is a raised pill on bg.surface (radius.control-sm, shadow.xs).
      These are the same faces as the segmented variant of ChoiceGroup.
    underline: plain tabs on a hairline. A 2 px line (--tabs-indicator, default the accent) marks the selected tab.
      The line slides to it over motion.base, with translate and scale only. Reduced motion moves it at once.
  Props: items ({ key, name, sub?, thumb? }), selected (key or null), label, onselect, look, stepper (default: cards only).
-->
<script lang="ts">
  import { icons } from './icons';
  type Item = { key: string; name: string; sub?: string; thumb?: string };
  type Look = 'cards' | 'segmented' | 'underline';
  let { items, selected, label, onselect, look = 'cards', stepper }: {
    items: Item[]; selected: string | null; label: string; onselect: (key: string, dir: number) => void; look?: Look; stepper?: boolean;
  } = $props();
  const showStep = $derived((stepper ?? look === 'cards') && items.length > 1);
  let list: HTMLDivElement;
  let ind = $state<{ x: number; w: number } | null>(null);
  function measure() {
    const el = list?.children[at] as HTMLElement | undefined;
    ind = look === 'underline' && el ? { x: el.offsetLeft, w: el.offsetWidth } : null;
  }
  $effect(() => {
    void at; void look; void items.length;
    measure();
    if (typeof ResizeObserver === 'undefined' || !list) return;
    const ro = new ResizeObserver(measure);
    ro.observe(list);
    return () => ro.disconnect();
  });
  const at = $derived(items.findIndex((i) => i.key === selected));
  function go(i: number, focusTab = false) {
    if (!items.length) return;
    const n = (i + items.length) % items.length;
    if (n === at) return;
    onselect(items[n].key, at < 0 ? 1 : n > at ? 1 : -1);
    if (focusTab) queueMicrotask(() => (list?.children[n] as HTMLElement | undefined)?.focus());
  }
  function onkey(e: KeyboardEvent) {
    if (e.key === 'ArrowRight') go(at + 1, true); else if (e.key === 'ArrowLeft') go(at - 1, true);
    else if (e.key === 'Home') go(0, true); else if (e.key === 'End') go(items.length - 1, true); else return;
    e.preventDefault();
  }
  $effect(() => { const el = list?.children[at] as HTMLElement | undefined; el?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' }); });
</script>

<div class="bar" data-component="StageTabs" data-look={look}>
  <div class="tabs" role="tablist" aria-label={label} bind:this={list} tabindex="-1" onkeydown={onkey}>
    {#each items as it, i (it.key)}
      <button type="button" role="tab" class="tab" aria-selected={i === at} tabindex={i === at || (at < 0 && i === 0) ? 0 : -1} onclick={() => go(i)}>
        {#if it.thumb}<img src={it.thumb} alt="" />{/if}
        <span class="txt"><b>{it.name}</b>{#if it.sub}<span class="sub t-caption num">{it.sub}</span>{/if}</span>
      </button>
    {/each}
    {#if ind}<span class="ind" aria-hidden="true" style:--ind-x="{ind.x}px" style:--ind-w={ind.w}></span>{/if}
  </div>
  {#if showStep}
    <div class="step" role="group" aria-label="Previous and next">
      <button type="button" aria-label="Previous" onclick={() => go(at - 1)}><svg viewBox="0 0 24 24" role="presentation">{#each icons.prev as d (d)}<path {d} />{/each}</svg></button>
      <span class="t-caption num">{at >= 0 ? at + 1 : '-'} of {items.length}</span>
      <button type="button" aria-label="Next" onclick={() => go(at + 1)}><svg viewBox="0 0 24 24" role="presentation">{#each icons.next as d (d)}<path {d} />{/each}</svg></button>
    </div>
  {/if}
</div>

<style>
  .bar { display: flex; align-items: center; gap: var(--size-3); min-width: 0; }
  .tabs { display: flex; gap: var(--size-2); overflow-x: auto; scrollbar-width: none; min-width: 0; flex: 1; padding: 2px; outline: none; }
  .tab { flex: none; width: 168px; display: grid; grid-template-columns: auto minmax(0, 1fr); align-items: center; column-gap: var(--size-2); padding: var(--size-2); text-align: left; border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--bg-app); cursor: pointer; transition: translate var(--motion-base) var(--ease-out); }
  .tab:hover { translate: 0 -2px; border-color: var(--border); }
  .tab[aria-selected="true"] { background: var(--layer-selected); border-color: var(--fg); }
  img { width: 36px; height: 36px; border-radius: 50%; }
  .txt { display: grid; min-width: 0; }
  b { font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sub { color: var(--fg-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .step { flex: none; display: flex; align-items: center; gap: var(--size-1); padding: 2px var(--size-1); border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); }
  .step button { width: var(--control-sm); height: var(--control-sm); display: grid; place-items: center; border-radius: 50%; cursor: pointer; }
  .step button:hover { background: var(--layer-hover); }
  .step span { min-width: 6ch; text-align: center; color: var(--fg-muted); }
  svg { width: 16px; height: 16px; fill: none; stroke: currentColor; stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; }
  @media (width < 1024px) { [data-look='cards'] .tab { width: 132px; } img { width: 28px; height: 28px; } .step span { display: none; } }

  /* segmented: a track that holds pills. */
  [data-look='segmented'] .tabs { flex: none; gap: 2px; padding: 3px; background: var(--bg-element); border-radius: var(--radius-control, var(--radius-md)); }
  [data-look='segmented'] .tab { width: auto; height: var(--control-sm); padding: 0 var(--size-3); grid-template-columns: auto auto; border: 1px solid transparent; border-radius: var(--radius-control-sm, var(--radius-control, var(--radius-md))); background: transparent; color: var(--fg-muted); transition: none; }
  [data-look='segmented'] .tab:hover { translate: none; color: var(--fg); }
  [data-look='segmented'] .tab[aria-selected="true"] { background: var(--bg-surface, var(--bg-app)); border-color: var(--border-subtle); color: var(--fg); box-shadow: var(--shadow-xs); }
  [data-look='segmented'] img { width: 20px; height: 20px; }

  /* underline: plain tabs on a hairline, with a line that slides below the selected tab. */
  [data-look='underline'] .tabs { position: relative; gap: var(--size-5); padding: 0; border-bottom: 1px solid var(--border-subtle); }
  [data-look='underline'] .tab { width: auto; min-height: 40px; padding: 0 2px; grid-template-columns: auto auto; border: 0; border-radius: 0; background: transparent; color: var(--fg-muted); transition: none; }
  [data-look='underline'] .tab:hover { translate: none; color: var(--fg); }
  [data-look='underline'] .tab[aria-selected="true"] { background: transparent; color: var(--fg); }
  [data-look='underline'] .tab:focus-visible { outline: 2px solid var(--ring); outline-offset: -2px; }
  [data-look='underline'] img { width: 20px; height: 20px; }
  .ind { position: absolute; left: 0; bottom: 0; width: 1px; height: 2px; background: var(--tabs-indicator, var(--solid-accent, var(--fg))); transform-origin: left; translate: var(--ind-x) 0; scale: var(--ind-w) 1; pointer-events: none; }
  @media (prefers-reduced-motion: no-preference) { .ind { transition: translate var(--motion-base) var(--ease-out), scale var(--motion-base) var(--ease-out); } }
</style>
