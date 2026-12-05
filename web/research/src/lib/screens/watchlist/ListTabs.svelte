<!--
  ListTabs: the lists as Mainframe pills under the masthead (the old page's folder tabs). One pill per list with its
  coin count; the open list is filled in ink. APG tabs with automatic activation: Left and Right move and open, Home
  and End jump to the ends, one tab stop. The mandate's own list carries a small mark. After the tabs, New list
  turns into an underline field in place: Enter makes the list, Escape or an empty blur puts the pill back. On a
  phone the row scrolls sideways inside itself, never the page.
  Props: lists, current (id), panel (id of the region the tabs control), onpick(id, dir), oncreate(name).
  Hooks: [data-list-tab={id}], [data-new-list].
-->
<script lang="ts">
  import { tick } from 'svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import type { Watchlist } from './api';
  let { lists, current, panel, onpick, oncreate }:
    { lists: Watchlist[]; current: string | null; panel: string; onpick: (id: string, dir: number) => void; oncreate: (name: string) => void } = $props();

  let naming = $state(false);
  let name = $state('');
  let field = $state<HTMLInputElement>();
  /** Keeps the open list's pill in view inside its own row (never scrolls the page); reruns when the list changes. */
  const keepInView = (id: string | null) => (row: HTMLDivElement) => {
    const el = id ? (row.querySelector(`[data-list-tab="${CSS.escape(id)}"]`) as HTMLElement | null) : null;
    if (!el) return;
    const l = el.offsetLeft - row.offsetLeft, r = l + el.offsetWidth;
    if (l < row.scrollLeft) row.scrollLeft = l - 8;
    else if (r > row.scrollLeft + row.clientWidth) row.scrollLeft = r - row.clientWidth + 8;
  };
  const at = $derived(lists.findIndex((l) => l.id === current));

  function move(e: KeyboardEvent, i: number) {
    const n = lists.length;
    let j = -1;
    if (e.key === 'ArrowRight') j = (i + 1) % n;
    else if (e.key === 'ArrowLeft') j = (i - 1 + n) % n;
    else if (e.key === 'Home') j = 0;
    else if (e.key === 'End') j = n - 1;
    if (j < 0) return;
    e.preventDefault();
    onpick(lists[j].id, j > i ? 1 : -1);
    (document.querySelector(`[data-list-tab="${lists[j].id}"]`) as HTMLElement | null)?.focus();
  }
  async function start() { naming = true; await tick(); field?.focus(); }
  function finish(commit: boolean) {
    const n = name.trim();
    naming = false; name = '';
    if (commit && n) oncreate(n);
  }
</script>

<div class="tabs-row" data-component="ListTabs">
  <div class="scroll" {@attach keepInView(current)}>
    <div class="tabs" role="tablist" aria-label="Your watchlists">
      {#each lists as l, i (l.id)}
        <button type="button" role="tab" class="pill" id={`wl-tab-${l.id}`} data-list-tab={l.id} aria-selected={l.id === current} aria-controls={panel}
          tabindex={l.id === current || (at < 0 && i === 0) ? 0 : -1} disabled={l.id.startsWith('pending:')}
          onclick={() => onpick(l.id, i > at ? 1 : -1)} onkeydown={(e) => move(e, i)}>
          {#if l.owner === 'mandate'}<span class="mark" aria-hidden="true"><Glyph name="sparkles" /></span>{/if}
          <span class="lname">{l.name}</span>
          <span class="t-data n">{l.items}</span>
          {#if l.owner === 'mandate'}<span class="sr-only">, kept by the desk</span>{/if}
        </button>
      {/each}
    </div>
    {#if naming}
      <span class="new-field">
        <label class="sr-only" for="wl-new-name">New list name</label>
        <input id="wl-new-name" bind:this={field} bind:value={name} class="inp" type="text" autocomplete="off" maxlength="60" placeholder="Name the list"
          onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); finish(true); } else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); finish(false); } }}
          onblur={() => finish(name.trim().length > 0)} />
      </span>
    {:else}
      <button type="button" class="pill ghost" data-new-list onclick={start}><Glyph name="plus" />New list</button>
    {/if}
  </div>
</div>

<style>
  .tabs-row { margin-top: calc(var(--size-3) * -1); min-width: 0; }
  .scroll { position: relative; display: flex; align-items: center; gap: var(--size-2); overflow-x: auto; scrollbar-width: none; padding: var(--size-1) var(--size-1) var(--size-2); margin: 0 calc(var(--size-1) * -1); }
  .scroll::-webkit-scrollbar { display: none; }
  .tabs { display: flex; gap: var(--size-2); flex: none; }
  .pill { position: relative; display: inline-flex; align-items: center; gap: var(--size-2); height: var(--size-10); padding: 0 var(--size-4); border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); background: var(--bg-app); color: var(--fg); font: inherit; white-space: nowrap; cursor: pointer; flex: none; }
  .pill::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: currentColor; opacity: 0; pointer-events: none; }
  @media (hover: hover) { .pill:hover { border-color: var(--fg); } .pill:hover::after { opacity: var(--layer-hover); } }
  .pill:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; box-shadow: 0 0 0 6px var(--ring-contrast); }
  .pill[aria-selected="true"] { background: var(--fg); border-color: var(--fg); color: var(--bg-app); }
  .pill[aria-selected="true"] .n { color: var(--bg-app); opacity: 0.72; }
  .pill:disabled { cursor: progress; opacity: 0.6; }
  .lname { font-weight: 500; }
  .n { color: var(--fg-muted); }
  .mark { display: inline-flex; }
  .ghost { color: var(--fg-muted); border-style: dashed; }
  @media (hover: hover) { .ghost:hover { color: var(--fg); border-style: solid; } }
  .new-field { display: inline-flex; flex: none; }
  .inp { width: 200px; height: var(--size-10); padding: 0 2px; border: 0; border-bottom: 2px solid var(--fg); background: transparent; color: var(--fg); font: inherit; outline: none; border-radius: 0; }
  .inp::placeholder { color: var(--fg-muted); }
  @media (prefers-reduced-motion: no-preference) {
    .pill::after { transition: opacity var(--motion-fast) var(--ease-in-place); }
    .pill:active { scale: 0.97; transition: scale var(--motion-fast) var(--ease-enter); }
  }
  @media (width < 1024px) { .pill, .inp { height: var(--row-touch); } }
</style>
