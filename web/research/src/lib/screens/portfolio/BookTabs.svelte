<!--
  BookTabs: which paper book the screen reads (the old folder tabs, as Mainframe pills). One pill per tracked book with
  its open position count; the chosen one is filled ink. Arrows move between pills (roving tab stop, the APG toolbar
  pattern). "New book" swaps in an underline field: Enter creates it (rung 0, a name only, nothing moves), Escape
  puts the pill back. Deleting a book stays in Settings, in the Danger Zone.
  Props: books, value (bindable book id), oncreate(name) (returns a promise of the new id).
  Hooks: [data-book={id}].
-->
<script lang="ts">
  import { tick } from 'svelte';
  import type { Portfolio } from '#lib/api';
  import Glyph from '#lib/components/Glyph.svelte';
  let { books, value = $bindable(null), oncreate }: { books: Portfolio[]; value?: string | null; oncreate: (name: string) => Promise<string> } = $props();
  const els: HTMLButtonElement[] = [];
  function key(e: KeyboardEvent, i: number) {
    const n = books.length;
    const to = e.key === 'ArrowRight' ? (i + 1) % n : e.key === 'ArrowLeft' ? (i - 1 + n) % n : e.key === 'Home' ? 0 : e.key === 'End' ? n - 1 : -1;
    if (to < 0) return;
    e.preventDefault(); els[to]?.focus();
  }
  let adding = $state(false);
  let name = $state('');
  let busy = $state(false);
  let error = $state('');
  let input = $state<HTMLInputElement>();
  async function start() { adding = true; error = ''; await tick(); input?.focus(); }
  async function create() {
    const n = name.trim();
    if (!n) { adding = false; return; }
    busy = true; error = '';
    try { value = await oncreate(n); name = ''; adding = false; }
    catch (e) { error = `Could not create the book: ${(e as Error).message}.`; }
    finally { busy = false; }
  }
</script>

<div class="books" data-component="BookTabs">
  <div class="row" role="toolbar" aria-label="Paper books">
    {#each books as b, i (b.id)}
      <button bind:this={els[i]} type="button" class="pill" data-book={b.id} aria-pressed={value === b.id} tabindex={(value ?? books[0]?.id) === b.id ? 0 : -1}
        onclick={() => (value = b.id)} onkeydown={(e) => key(e, i)}>
        <span>{b.name}</span><span class="n t-data">{b.open_positions}<span class="sr-only"> open</span></span>
      </button>
    {/each}
    {#if adding}
      <span class="add-field">
        <label class="sr-only" for="pf-new-book">Name of the new paper book</label>
        <input id="pf-new-book" bind:this={input} class="inp" type="text" placeholder="Book name" maxlength="60" bind:value={name} readonly={busy}
          onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); create(); } else if (e.key === 'Escape') { adding = false; name = ''; } }} onblur={() => { if (!name.trim()) adding = false; }} />
      </span>
    {:else}
      <button type="button" class="pill ghost" onclick={start}><Glyph name="plus" />New book</button>
    {/if}
  </div>
  {#if error}<p class="t-caption err" role="alert">{error}</p>{/if}
</div>

<style>
  .books { display: grid; gap: var(--size-1); }
  .row { display: flex; flex-wrap: wrap; gap: var(--size-2); align-items: center; }
  .pill { position: relative; display: inline-flex; align-items: center; gap: var(--size-2); height: var(--size-8); padding: 0 var(--size-3) 0 var(--size-4); border: 1px solid var(--fg); border-radius: var(--radius-pill); background: var(--bg-app); color: var(--fg); font: inherit; font-size: var(--text-secondary); font-weight: 500; white-space: nowrap; cursor: pointer; }
  .pill::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: currentColor; opacity: 0; pointer-events: none; }
  @media (hover: hover) { .pill:hover::after { opacity: var(--layer-hover); } }
  .pill:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; box-shadow: 0 0 0 6px var(--ring-contrast); }
  .pill[aria-pressed="true"] { background: var(--fg); color: var(--bg-app); }
  .n { display: inline-grid; place-items: center; min-width: 20px; height: 20px; padding: 0 6px; border-radius: var(--radius-pill); background: var(--bg-subtle); color: var(--fg); font-size: var(--text-micro); }
  .pill[aria-pressed="true"] .n { background: var(--bg-app); color: var(--fg); }
  .ghost { border-style: dashed; padding-left: var(--size-3); color: var(--fg-muted); }
  .add-field { display: inline-flex; }
  .inp { width: 180px; height: var(--size-8); padding: 0; border: 0; border-bottom: 2px solid var(--fg); background: transparent; color: var(--fg); font: inherit; outline: none; border-radius: 0; }
  .inp:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .err { color: var(--fg-danger); margin: 0; }
  @media (prefers-reduced-motion: no-preference) { .pill:active { transform: scale(0.97); transition: transform var(--motion-fast) var(--ease-enter); } }
  @media (width < 1024px) { .pill, .inp { height: var(--row-touch); } }
</style>
