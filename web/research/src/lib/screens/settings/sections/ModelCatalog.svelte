<!--
  ModelCatalog: every model each AI service lists (Settings plan section 2), grouped by service. Each row: the name,
  its line, how much it can read at once, its price per million words of input and output, what it can do, and
  badges for new, deprecated or retiring on a date. A model with no price says "Add a price to use it" and opens a
  small form for the tiers the ledger needs (DeepSeek bills peak and off-peak); a price saves with Undo and is a new
  version, so past calls keep their price. "Mark as seen" clears the new badges. A search and a filter narrow the
  list. Props: catalog (Catalog).
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import { formatUsd } from '#lib/money';
  import { useSettingsWrite } from '../write';
  import { putPrice, markCatalogSeen, type Catalog, type CatalogModel, type PriceInput } from '#lib/api/settings';
  import { modelName } from '#lib/screens/money/words';

  let { catalog }: { catalog: Catalog } = $props();
  const w = useSettingsWrite();
  let q = $state('');
  let usableOnly = $state(true);
  let openPrice = $state<string | null>(null);
  let form = $state<Record<string, string>>({});
  let error = $state('');
  let busy = $state(false);

  const PROVIDERS = [['anthropic', 'Anthropic'], ['deepseek', 'DeepSeek'], ['google', 'Google']] as const;
  const keyOf = (m: CatalogModel) => `${m.provider}/${m.model}`;
  const nameOf = (m: CatalogModel) => (m.display_name && m.display_name !== m.model ? m.display_name : modelName(m.model));
  const match = (m: CatalogModel) => (!usableOnly || m.usable || m.why === 'add a price to use it' || m.new) && (!q.trim() || `${m.model} ${m.display_name ?? ''} ${m.line ?? ''}`.toLowerCase().includes(q.trim().toLowerCase()));
  const groups = $derived(PROVIDERS.map(([id, name]) => ({ id, name, all: catalog.models.filter((m) => m.provider === id), shown: catalog.models.filter((m) => m.provider === id && match(m)) })));
  const tokens = (n: number | null) => (n == null ? 'not known' : n >= 1_000_000 ? `${(n / 1_000_000).toFixed(n % 1_000_000 ? 1 : 0)}M` : `${Math.round(n / 1000)}k`);
  const CAPS: [string, string][] = [['tools', 'Tools'], ['web_search', 'Web search'], ['thinking', 'Thinking'], ['images', 'Images'], ['pdfs', 'PDFs']];
  const caps = (m: CatalogModel) => CAPS.filter(([k]) => m.capabilities[k] === true).map(([, l]) => l);
  const day = (iso: string | null) => (iso ? new Date(iso).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' }) : '');

  const tiersFor = (p: string) => (p === 'deepseek' ? ['peak', 'off_peak'] : p === 'google' ? ['le_200k'] : ['standard']);
  const TIER_WORD: Record<string, string> = { peak: 'Peak hours', off_peak: 'Off-peak', le_200k: 'Up to 200k words', standard: 'Standard' };
  function startPrice(m: CatalogModel) {
    openPrice = keyOf(m); error = ''; form = {};
    for (const t of tiersFor(m.provider)) {
      const r = m.price?.tiers?.[t];
      form[`${t}.in`] = r?.uncached_input ?? ''; form[`${t}.out`] = r?.output ?? ''; form[`${t}.cache`] = r?.cache_read ?? '';
    }
  }
  async function savePrice(m: CatalogModel) {
    error = '';
    const tiers: NonNullable<PriceInput['tiers']> = {};
    for (const t of tiersFor(m.provider)) {
      const vals = [form[`${t}.in`], form[`${t}.out`], form[`${t}.cache`]].map((v) => (v ?? '').trim().replace(/^\$/, ''));
      if (vals.some((v) => !/^\d+(\.\d{1,6})?$/.test(v))) { error = `Give every ${TIER_WORD[t].toLowerCase()} price in USD per million, for example 0.30.`; return; }
      tiers[t] = { uncached_input: vals[0], output: vals[1], cache_read: vals[2] };
    }
    busy = true;
    const r = await w.run(() => putPrice(m.provider, m.model, { tiers, note: 'set in Settings' }), `${nameOf(m)} now costs ${formatUsd(tiers[tiersFor(m.provider)[0]].uncached_input ?? '0')} in and ${formatUsd(tiers[tiersFor(m.provider)[0]].output ?? '0')} out per million. Past calls keep their price.`, 'Undone. The previous price is back.');
    busy = false;
    if (r.ok) openPrice = null; else error = r.error;
  }
  async function seen() { await markCatalogSeen(); await w.refresh(); }
</script>

<div class="cat" data-component="ModelCatalog">
  <div class="tools">
    <label class="search"><span class="sr-only">Find a model</span><input class="in" type="search" placeholder="Find a model" bind:value={q} /></label>
    <label class="check t-secondary"><input type="checkbox" bind:checked={usableOnly} /> Only models you can use or price</label>
    {#if catalog.new}<Button size="sm" variant="link" onclick={seen}>Mark {catalog.new} new as seen</Button>{/if}
  </div>
  {#each groups as g (g.id)}
    <section class="grp" aria-labelledby={`cat-${g.id}`} data-catalog={g.id}>
      <h3 class="t-body gname" id={`cat-${g.id}`}>{g.name} <span class="t-secondary muted">{g.shown.length} of {g.all.length} shown</span></h3>
      {#if g.shown.length}
        <ul class="models">
          {#each g.shown as m (keyOf(m))}
            <li class="model fx-row" data-model={m.model} data-usable={m.usable ? 'true' : 'false'}>
              <div class="who">
                <span class="mname">{nameOf(m)}</span>
                <span class="t-caption muted mono">{m.model}{m.line ? ` · ${m.line}` : ''} · reads {tokens(m.max_input_tokens)} at once</span>
                {#if m.in_policy.length}<span class="t-caption">Used for {m.in_policy.join(', ')}</span>{/if}
              </div>
              <div class="badges">
                {#if m.new}<span class="badge new">New</span>{/if}
                {#if m.lifecycle === 'deprecated' || m.retires_at}<span class="badge warn">{m.retires_at ? `Retires ${day(m.retires_at)}` : 'Deprecated'}</span>{/if}
                {#if m.source === 'api' && !m.listed}<span class="badge warn">No longer listed</span>{/if}
                {#if m.source === 'manual'}<span class="badge">Added by hand</span>{/if}
                {#each caps(m) as c (c)}<span class="badge cap">{c}</span>{/each}
              </div>
              <div class="price">
                {#if m.price}
                  <span class="t-data">{formatUsd(m.price.input_per_m ?? '0')} in · {formatUsd(m.price.output_per_m ?? '0')} out</span>
                  <Button size="sm" variant="link" onclick={() => startPrice(m)}>Change price</Button>
                {:else}
                  <Button size="sm" variant="neutral" onclick={() => startPrice(m)}>Add a price to use it</Button>
                {/if}
              </div>
              {#if openPrice === keyOf(m)}
                <div class="pform" role="group" aria-label={`Price for ${nameOf(m)}, USD per million`}>
                  {#each tiersFor(m.provider) as t (t)}
                    <fieldset class="tier">
                      <legend class="t-label">{TIER_WORD[t]}, USD per million</legend>
                      <label><span class="t-caption">Input</span><input class="in t-data" inputmode="decimal" bind:value={form[`${t}.in`]} /></label>
                      <label><span class="t-caption">Output</span><input class="in t-data" inputmode="decimal" bind:value={form[`${t}.out`]} /></label>
                      <label><span class="t-caption">Cache read</span><input class="in t-data" inputmode="decimal" bind:value={form[`${t}.cache`]} /></label>
                    </fieldset>
                  {/each}
                  {#if error}<p class="t-caption err" role="alert">{error}</p>{/if}
                  <div class="pacts">
                    <Button size="sm" pending={busy} pendingLabel="Saving..." onclick={() => savePrice(m)}>Save price</Button>
                    <Button size="sm" variant="link" onclick={() => (openPrice = null)}>Cancel</Button>
                  </div>
                </div>
              {/if}
            </li>
          {/each}
        </ul>
      {:else}
        <p class="t-secondary muted">{g.all.length ? 'No model matches.' : 'Not checked yet: use Check for new models on its card.'}</p>
      {/if}
    </section>
  {/each}
</div>

<style>
  .cat { display: grid; gap: var(--size-5); padding-top: var(--size-3); }
  .tools { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3); }
  .search { flex: 1 1 220px; max-width: 360px; }
  .check { display: inline-flex; align-items: center; gap: var(--size-2); cursor: pointer; }
  .check input { cursor: pointer; }
  .in { height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; width: 100%; min-width: 0; }
  .in:focus-visible { outline: 2px solid var(--ring); outline-offset: 1px; }
  @media (width < 1024px) { .in { height: var(--row-touch); } }
  .grp { display: grid; gap: var(--size-1); }
  .gname { margin: 0; font-weight: 500; }
  .muted { color: var(--fg-muted); }
  .models { margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .model { display: grid; grid-template-columns: minmax(0, 1.4fr) minmax(0, 1.2fr) auto; gap: var(--size-2) var(--size-4); align-items: center; padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  @media (width < 1024px) { .model { grid-template-columns: minmax(0, 1fr); } }
  .who { display: grid; min-width: 0; }
  .mname { font-weight: 500; }
  .mono { overflow-wrap: anywhere; }
  .model[data-usable="false"] .mname { color: var(--fg-muted); }
  .badges { display: flex; flex-wrap: wrap; gap: var(--size-1); }
  .badge { padding: 1px var(--size-2); border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); font-size: var(--text-label); color: var(--fg-muted); white-space: nowrap; }
  .badge.new { border-color: var(--fg); color: var(--fg); }
  .badge.warn { border-color: var(--fg-danger); color: var(--fg-danger); }
  .price { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--size-2); }
  @media (width < 1024px) { .price { justify-content: flex-start; } }
  .pform { grid-column: 1 / -1; display: grid; gap: var(--size-3); padding: var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); }
  .tier { margin: 0; padding: 0; border: 0; display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-2); }
  .tier legend { padding: 0; margin-bottom: var(--size-1); color: var(--fg-muted); }
  .tier label { display: grid; gap: 2px; min-width: 0; }
  .pacts { display: flex; gap: var(--size-3); align-items: center; }
  .err { margin: 0; color: var(--fg-danger); }
</style>
