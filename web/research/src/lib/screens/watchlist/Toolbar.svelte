<!--
  Toolbar: the row between the add bar and the cards. Group by as a segmented choice (Label, Stage, Chain, Source, Theme
  once themes exist, None; the operator, 12 Oct 2026: "is there a way to have it grouped by something, so it doesn't get
  crowded"), then Sort as a segmented choice (Newest, Best move, Worst move, A to Z); arrow keys move, one tab stop each;
  both remembered choices are the viewer's own (localStorage, best effort),
  and Delete list on the right, unavailable with its reason on the mandate's own list. Under it, the list's switch
  "Research coins I add to this list" (role switch with an On or Off word; turning it on spends money, so the page asks
  first and the thumb moves only once the operator agrees) and, when the list has rejected coins, the toggle button
  Show rejected (aria-pressed) that keeps them in or out of the cards.
  Group by also offers Kind (crypto against stocks, crypto split into coins, tokens and protocols) and Sector (a stock's
  sector, a coin's label); the page remembers the choice per list for this viewer and calls ongroup(k) when it changes.
  Select several (a toggle button, aria-pressed) turns on ticking cards to research them together; the page shows the
  selection bar while it is on.
  Props: sort (bindable), group (bindable), ongroup, groups (the groupings offered), canDelete (reason string when it
  cannot), ondelete, research (the switch's value, undefined while the list is unknown), onresearch(on), rejected (how
  many), showRejected (bindable), selecting (bindable; undefined hides the button).
  Hooks: [data-sort=<k>], [data-group-by=<k>], [data-research-switch], [data-show-rejected], [data-select-mode].
-->
<script lang="ts" module>
  export type Sort = 'newest' | 'best' | 'worst' | 'name';
  export const SORTS: { k: Sort; label: string }[] = [
    { k: 'newest', label: 'Newest' }, { k: 'best', label: 'Best move' }, { k: 'worst', label: 'Worst move' }, { k: 'name', label: 'A to Z' },
  ];
</script>

<script lang="ts">
  import { Switch } from 'bits-ui';
  import Button from '#lib/components/Button.svelte';
  import { GROUP_BYS, type GroupBy } from './group';
  let { sort = $bindable('newest'), group = $bindable('label'), ongroup, groups = GROUP_BYS.filter((g) => g.k !== 'theme'), cannotDelete, ondelete, research, onresearch, rejected = 0, showRejected = $bindable(true), selecting = $bindable(undefined) }:
    { sort?: Sort; group?: GroupBy; ongroup?: (k: GroupBy) => void; groups?: { k: GroupBy; label: string }[]; cannotDelete?: string; ondelete: () => void; research?: boolean;
      onresearch?: (on: boolean) => void; rejected?: number; showRejected?: boolean; selecting?: boolean } = $props();
  function pickGroup(k: GroupBy) { group = k; ongroup?.(k); }
  const sid = $props.id();
  // The thumb shows the list's value, not the click: turning on waits for the page's confirm, so the local copy is put
  // back after every change and follows the value when it lands.
  let local = $derived(research ?? false);
  function change(v: boolean) { onresearch?.(v); local = research ?? false; }
  function key(e: KeyboardEvent, i: number) {
    const n = SORTS.length;
    const j = e.key === 'ArrowRight' ? (i + 1) % n : e.key === 'ArrowLeft' ? (i - 1 + n) % n : -1;
    if (j < 0) return;
    e.preventDefault();
    sort = SORTS[j].k;
    (document.querySelector(`[data-sort="${SORTS[j].k}"]`) as HTMLElement | null)?.focus();
  }
  function groupKey(e: KeyboardEvent, i: number) {
    const n = groups.length;
    const j = e.key === 'ArrowRight' ? (i + 1) % n : e.key === 'ArrowLeft' ? (i - 1 + n) % n : -1;
    if (j < 0) return;
    e.preventDefault();
    pickGroup(groups[j].k);
    (document.querySelector(`[data-group-by="${groups[j].k}"]`) as HTMLElement | null)?.focus();
  }
</script>

<div class="bar" data-component="WatchToolbar">
  <div class="sorts">
  <div class="sort">
    <span class="t-label lab" id="wl-group-l">Group by</span>
    <div class="seg" role="radiogroup" aria-labelledby="wl-group-l">
      {#each groups as g, i (g.k)}
        <button type="button" role="radio" class="opt" data-group-by={g.k} aria-checked={group === g.k} tabindex={group === g.k ? 0 : -1}
          onclick={() => pickGroup(g.k)} onkeydown={(e) => groupKey(e, i)}>{g.label}</button>
      {/each}
    </div>
  </div>
  <div class="sort">
    <span class="t-label lab" id="wl-sort-l">Sort</span>
    <div class="seg" role="radiogroup" aria-labelledby="wl-sort-l">
      {#each SORTS as s, i (s.k)}
        <button type="button" role="radio" class="opt" data-sort={s.k} aria-checked={sort === s.k} tabindex={sort === s.k ? 0 : -1}
          onclick={() => (sort = s.k)} onkeydown={(e) => key(e, i)}>{s.label}</button>
      {/each}
    </div>
  </div>
  </div>
  <div class="ends">
    {#if selecting !== undefined}
      <Button variant="neutral" size="sm" glyph="list-checks" selected={selecting} data-select-mode onclick={() => (selecting = !selecting)}>{selecting ? 'Done selecting' : 'Select to research'}</Button>
    {/if}
    <Button variant="destructive" size="sm" glyph="x" unavailable={cannotDelete} onclick={ondelete}>Delete list</Button>
  </div>
</div>
{#if research !== undefined || rejected > 0}
  <div class="bar second">
    {#if research !== undefined}
      <div class="setting" data-component="Switch" data-research-switch>
        <label class="t-secondary" for={`${sid}-rs`}>Research coins I add to this list</label>
        <span class="state t-secondary" aria-hidden="true">{research ? 'On' : 'Off'}</span>
        <Switch.Root id={`${sid}-rs`} class="wl-switch" bind:checked={local} aria-describedby={`${sid}-rs-d`}
          onCheckedChange={change}>
          <Switch.Thumb class="wl-thumb" />
        </Switch.Root>
        <p id={`${sid}-rs-d`} class="t-caption desc">{research ? 'Each coin you add gets one deep dive, within today\'s budget.' : 'When on, each coin you add gets one deep dive. Asks first.'}</p>
      </div>
    {/if}
    {#if rejected > 0}
      <Button variant="neutral" size="sm" selected={showRejected} data-show-rejected onclick={() => (showRejected = !showRejected)}>Show rejected ({rejected})</Button>
    {/if}
  </div>
{/if}

<style>
  .bar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-3); }
  .ends { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); }
  .sorts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3) var(--size-6); min-width: 0; }
  .sort { display: flex; align-items: center; gap: var(--size-3); min-width: 0; }
  .lab { color: var(--fg-muted); }
  .seg { display: inline-flex; flex-wrap: wrap; padding: 2px; border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); }
  .opt { position: relative; height: var(--size-8); padding: 0 var(--size-3); border: 0; border-radius: var(--radius-pill); background: transparent; color: var(--fg-muted); font: inherit; cursor: pointer; white-space: nowrap; }
  .opt::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: currentColor; opacity: 0; pointer-events: none; }
  @media (hover: hover) { .opt:hover { color: var(--fg); } .opt:hover::after { opacity: var(--layer-hover); } }
  .opt[aria-checked="true"] { background: var(--fg); color: var(--bg-app); }
  .opt:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .second { justify-content: space-between; }
  .setting { display: grid; grid-template-columns: auto auto auto; column-gap: var(--size-2); align-items: center; min-width: 0; }
  .setting label { cursor: pointer; }
  .state { color: var(--fg-muted); }
  .desc { grid-column: 1 / -1; margin: 2px 0 0; color: var(--fg-muted); }
  :global(.wl-switch) { position: relative; display: inline-flex; align-items: center; width: 40px; height: var(--size-6); padding: 2px; border-radius: var(--radius-md); border: 1px solid var(--border); background: var(--bg-subtle); cursor: pointer; }
  :global(.wl-switch::after) { content: ""; position: absolute; inset: 0; border-radius: inherit; background: var(--fg); opacity: 0; pointer-events: none; }
  @media (hover: hover) { :global(.wl-switch:hover::after) { opacity: var(--layer-hover); } }
  :global(.wl-switch:focus-visible) { outline: 2px solid var(--ring); outline-offset: 2px; }
  :global(.wl-switch[data-state="checked"]) { background: var(--fg); border-color: var(--fg); }
  :global(.wl-thumb) { display: block; width: var(--size-4); height: var(--size-4); border-radius: calc(var(--radius-md) - 2px); background: var(--fg-muted); }
  :global(.wl-thumb[data-state="checked"]) { transform: translateX(16px); background: var(--bg-app); }
  @media (prefers-reduced-motion: no-preference) { :global(.wl-thumb) { transition: transform var(--motion-fast) var(--ease-in-place); } }
  @media (width < 640px) {
    .opt { padding: 0 var(--size-2); }
    .sort { flex-wrap: wrap; gap: var(--size-1) var(--size-3); }
    .lab { flex-basis: 100%; }
    .setting { grid-template-columns: minmax(0, 1fr) auto auto; }
  }
  @media (width < 1024px) { .opt { height: var(--row-touch); } }
</style>
