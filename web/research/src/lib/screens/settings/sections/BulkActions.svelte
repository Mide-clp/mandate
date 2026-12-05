<!--
  BulkActions: change many jobs at once, previewed before anything loads (Settings plan section 3). Switch every job
  from one model to another (for example when a model retires), put the cheapest usable model first everywhere, or
  start from a preset (Thrifty, Balanced, Best quality). Each shows, per job, what would run and roughly what it costs,
  and any problem in plain words; "Load into the list" puts the proposal into the editor above as unsaved changes,
  where the usual save bar and dialog apply. Nothing here saves. Props: catalog (CatalogModel[]), inUse ({provider,
  model}[] from the current policy), onload(policy).
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import { ApiError } from '#lib/api';
  import { bulkPolicy, type Bulk, type CatalogModel, type Preview, type PolicyJob } from '#lib/api/settings';
  import { modelName, service } from '#lib/screens/money/words';

  let { catalog, inUse, onload }: { catalog: CatalogModel[]; inUse: { provider: string; model: string }[]; onload: (p: PolicyJob[]) => void } = $props();
  let from = $state('');
  let to = $state('');
  let preview = $state<Preview | null>(null);
  let error = $state('');
  let busy = $state('');
  const key = (p: string, m: string) => `${p}/${m}`;
  const usable = $derived(catalog.filter((m) => m.usable));
  const nameOf = (p: string, m: string) => { const c = catalog.find((x) => x.provider === p && x.model === m); return `${c?.display_name && c.display_name !== m ? c.display_name : modelName(m)} (${service(p)})`; };

  async function run(b: Bulk, what: string) {
    error = ''; busy = what;
    try { preview = await bulkPolicy(b); } catch (e) { error = e instanceof ApiError ? e.message : 'Could not reach Mandate.'; preview = null; }
    busy = '';
  }
  function doSwitch() {
    if (!from || !to) { error = 'Pick the model to replace and the one to use instead.'; return; }
    const [fp, fm] = from.split('/'); const [tp, tm] = to.split('/');
    void run({ action: 'switch', from_provider: fp, from_model: fm, to_provider: tp, to_model: tm }, `Switch ${nameOf(fp, fm)} to ${nameOf(tp, tm)}`);
  }
</script>

<div class="bulk" data-component="BulkActions">
  <div class="row">
    <span class="t-label">Switch a model everywhere</span>
    <select class="sel" aria-label="Model to replace" bind:value={from}>
      <option value="">Model to replace</option>
      {#each inUse as m (key(m.provider, m.model))}<option value={key(m.provider, m.model)}>{nameOf(m.provider, m.model)}</option>{/each}
    </select>
    <select class="sel" aria-label="Model to use instead" bind:value={to}>
      <option value="">Use instead</option>
      {#each usable as m (key(m.provider, m.model))}<option value={key(m.provider, m.model)}>{nameOf(m.provider, m.model)}</option>{/each}
    </select>
    <Button size="sm" variant="neutral" pending={busy.startsWith('Switch')} pendingLabel="Previewing..." onclick={doSwitch}>Preview</Button>
  </div>
  <div class="row">
    <span class="t-label">Or start from</span>
    <Button size="sm" variant="neutral" pending={busy === 'cheapest'} onclick={() => run({ action: 'cheapest' }, 'cheapest')}>The cheapest usable model first</Button>
    {#each [['thrifty', 'Thrifty'], ['balanced', 'Balanced'], ['best', 'Best quality']] as [id, name] (id)}
      <Button size="sm" variant="neutral" pending={busy === id} onclick={() => run({ action: 'preset', preset: id }, id)}>{name}</Button>
    {/each}
  </div>
  {#if error}<p class="t-caption err" role="alert">{error}</p>{/if}
  {#if preview}
    <div class="prev" data-preview="policy" aria-live="polite">
      <p class="t-label">Preview, nothing saved</p>
      <ul>
        {#each preview.jobs as j (j.task)}<li class="t-secondary">{j.sentence}</li>{/each}
      </ul>
      {#if preview.problems.length}
        <p class="t-secondary err">{preview.problems.length === 1 ? 'One problem' : `${preview.problems.length} problems`} to fix before saving:</p>
        <ul>{#each preview.problems as p, i (i)}<li class="t-caption err">{p.message}</li>{/each}</ul>
      {/if}
      <div class="row">
        <Button size="sm" onclick={() => { onload(preview!.policy); preview = null; }}>Load into the list</Button>
        <Button size="sm" variant="link" onclick={() => (preview = null)}>Close</Button>
      </div>
    </div>
  {/if}
</div>

<style>
  .bulk { display: grid; gap: var(--size-3); padding-top: var(--size-3); }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); }
  .sel { height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; max-width: 100%; cursor: pointer; }
  .prev { display: grid; gap: var(--size-2); padding: var(--size-3) var(--size-4); border-left: 2px solid var(--fg); background: var(--bg-subtle); }
  .prev p, .prev ul { margin: 0; }
  .prev ul { padding-left: var(--size-4); display: grid; gap: 2px; }
  .err { margin: 0; color: var(--fg-danger); }
</style>
