<!--
  StageTabs: the stage's specimens as tabs (interaction-feel: tabs that switch specimens). APG tabs with roving
  tabindex: Left and Right move and select, Home and End jump. Each tab shows an optional round thumbnail, a name in
  ink and one mono line. A stepper at the end shows where you are ("2 of 10") with previous and next. Selecting calls
  onselect(key, dir) with dir -1 or 1, so the stage can leave the way you came.
  Props: items ({ key, name, sub, thumb? }), selected (key or null), label, onselect.
-->
<script lang="ts">
  import { icons } from './icons';
  type Item = { key: string; name: string; sub: string; thumb?: string };
  let { items, selected, label, onselect }: { items: Item[]; selected: string | null; label: string; onselect: (key: string, dir: number) => void } = $props();
  let list: HTMLDivElement;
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

<div class="bar" data-component="StageTabs">
  <div class="tabs" role="tablist" aria-label={label} bind:this={list} tabindex="-1" onkeydown={onkey}>
    {#each items as it, i (it.key)}
      <button type="button" role="tab" class="tab" aria-selected={i === at} tabindex={i === at || (at < 0 && i === 0) ? 0 : -1} onclick={() => go(i)}>
        {#if it.thumb}<img src={it.thumb} alt="" />{/if}
        <span class="txt"><b>{it.name}</b><span class="sub t-caption" data-mono>{it.sub}</span></span>
      </button>
    {/each}
  </div>
  {#if items.length > 1}
    <div class="step" role="group" aria-label="Previous and next">
      <button type="button" aria-label="Previous" onclick={() => go(at - 1)}><svg viewBox="0 0 24 24" role="presentation">{#each icons.prev as d (d)}<path {d} />{/each}</svg></button>
      <span class="t-caption" data-mono>{at >= 0 ? at + 1 : '-'} of {items.length}</span>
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
  @media (width < 1024px) { .tab { width: 132px; } img { width: 28px; height: 28px; } .step span { display: none; } }
</style>
