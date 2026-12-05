<!--
  ThemeCategories: the CoinGecko categories a crypto theme reads its coins from, each with how it was matched (a seed
  coin's own category, the theme's name, the draft's advice, the detector, or added by you), how many coins the mandate
  holds for it and its value. Remove takes a category off (the mapping never adds it back, and the coins only it
  brought leave on the next read); a category you removed is listed under the rule with Add back. The add box takes a
  category's name or id; options, when given, fill its suggestion list. A refusal from the core prints under the box in
  its own words.
  Props: categories, options ({ category_id, name }[] for the suggestion list), pending (the category being changed),
  onadd(category) and onremove(category) returning promises, query (bindable: the add box's text), readonly.
  Hooks: [data-component="ThemeCategories"], [data-category=<id>][data-how=<how>], [data-remove-category=<id>],
  [data-add-back=<id>], [data-add-category] (the form), [data-form-error].
-->
<script lang="ts">
  import Button from '../Button.svelte';
  import { compactUsd } from '#lib/table/types';
  import type { ThemeCategory } from '#lib/screens/themes/api';
  let { categories, options = [], pending = null, onadd, onremove, query = $bindable(''), readonly = false }: {
    categories: ThemeCategory[]; options?: { category_id: string; name: string }[]; pending?: string | null;
    onadd?: (category: string) => Promise<unknown>; onremove?: (category: string) => Promise<unknown>; query?: string; readonly?: boolean;
  } = $props();
  const uid = $props.id();
  const live = $derived(categories.filter((c) => !c.removed));
  const removed = $derived(categories.filter((c) => c.removed));
  let error = $state<string | null>(null);
  async function run(fn: (() => Promise<unknown>) | undefined) {
    if (!fn) return;
    error = null;
    try { await fn(); } catch (e) { error = (e as Error).message; }
  }
  function add() {
    const v = query.trim();
    if (!v) { error = 'Type a CoinGecko category, for example Perpetuals.'; return; }
    const hit = options.find((o) => o.name.toLowerCase() === v.toLowerCase() || o.category_id === v.toLowerCase());
    void run(() => onadd!(hit?.category_id ?? v).then(() => { query = ''; }));
  }
</script>

<div class="tc" data-component="ThemeCategories">
  {#if live.length}
    <ul class="list">
      {#each live as c (c.category_id)}
        <li data-category={c.category_id} data-how={c.how}>
          <div class="top">
            <span class="nm">{c.name}</span>
            {#if !readonly && onremove}
              <Button variant="ghost" size="sm" pending={pending === c.category_id} pendingLabel="Removing..." data-remove-category={c.category_id}
                aria-label={`Remove ${c.name}`} onclick={() => void run(() => onremove!(c.category_id))}>Remove</Button>
            {/if}
          </div>
          <span class="t-caption muted">{c.how_word}{c.coins ? ` · ${c.coins} coins read` : ''}{c.market_cap ? ` · ${compactUsd(c.market_cap)}` : ''}</span>
        </li>
      {/each}
    </ul>
  {:else}
    <p class="t-secondary muted none">No CoinGecko category yet. Find related coins looks for one, or add one here.</p>
  {/if}
  {#if removed.length}
    <p class="t-caption muted gone">Removed by you:
      {#each removed as c, i (c.category_id)}{i ? ', ' : ' '}<span>{c.name}</span>{#if !readonly && onadd}<button type="button" class="back" data-add-back={c.category_id}
        onclick={() => void run(() => onadd!(c.category_id))}>add back</button>{/if}{/each}
    </p>
  {/if}
  {#if !readonly && onadd}
    <form class="add" data-add-category onsubmit={(e) => { e.preventDefault(); add(); }} novalidate>
      <label class="t-label lab" for={`${uid}-q`}>Add a category</label>
      <div class="row">
        <input id={`${uid}-q`} class="in" list={`${uid}-l`} placeholder="for example Perpetuals" autocomplete="off" bind:value={query}
          aria-invalid={!!error} aria-describedby={error ? `${uid}-e` : undefined} />
        <Button type="submit" variant="neutral" size="sm" glyph="plus" pending={pending === '__add'} pendingLabel="Adding...">Add</Button>
      </div>
      <datalist id={`${uid}-l`}>{#each options as o (o.category_id)}<option value={o.name}>{o.category_id}</option>{/each}</datalist>
    </form>
  {/if}
  {#if error}<p class="t-secondary err" id={`${uid}-e`} role="alert" data-form-error>{error}</p>{/if}
</div>

<style>
  .tc { display: grid; gap: var(--size-3); }
  .list { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--size-3); }
  .list li { display: grid; gap: 2px; padding-left: var(--size-3); border-left: 2px solid var(--fg); }
  .list li[data-how="operator"] { border-left-style: dashed; }
  .top { display: flex; align-items: baseline; justify-content: space-between; gap: var(--size-2); }
  .nm { font-weight: 500; }
  .muted { color: var(--fg-muted); }
  .none, .gone { margin: 0; }
  .back { margin-left: 0.5ch; padding: 0; border: 0; background: none; color: var(--fg); font: inherit; text-decoration: underline; text-underline-offset: 2px; cursor: pointer; }
  .back:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .add { display: grid; gap: var(--size-1); }
  .lab { color: var(--fg-muted); }
  .row { display: flex; align-items: center; gap: var(--size-2); }
  .in { flex: 1; min-width: 0; padding: var(--size-2) 0; border: 0; border-bottom: 2px solid var(--fg); border-radius: 0; background: transparent; color: var(--fg); font: inherit; outline: none; }
  .in::placeholder { color: var(--fg-muted); }
  .in[aria-invalid="true"] { border-bottom-color: var(--fg-danger); }
  .in:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .err { margin: 0; color: var(--fg-danger-strong); }
</style>
