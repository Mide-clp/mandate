<!--
  MetaEdit: the moon target or the invalidation text, as a plain edit (M7; the operator signed off on 11 Oct). At rest
  the value in a sentence and an Edit control; editing, one field (a price for the target, a few lines for what would
  prove the thesis wrong) with Save and Cancel, saved through PUT /api/portfolio/assets/{subject}/meta. Every change
  is kept by the core; "Earlier versions" lists them, newest first. Clearing the field and saving removes the value
  (also kept in the history). Nothing here buys or sells.
  Props: subject, field (moon_target | invalidation_price), value (the current text), ticker.
  Hooks: [data-meta-edit={field}].
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import Skeleton from '#lib/components/Skeleton.svelte';
  import { useMeta, useMetaHistory } from './query';
  import { price, day } from './words';

  let { subject, field, value, ticker }: { subject: string; field: 'moon_target' | 'invalidation_price'; value: string; ticker: string } = $props();
  const id = $props.id();
  const save = useMeta();
  let histOpen = $state(false);
  const hist = useMetaHistory(() => subject, () => histOpen);
  const mine = $derived((hist.data ?? []).filter((e) => e.field === field));
  const isTarget = $derived(field === 'moon_target');

  let editing = $state(false);
  let draft = $state('');
  let err = $state('');
  const shown = (v: unknown) => {
    const t = v === null || v === undefined ? '' : String(v);
    if (!t) return 'nothing';
    return isTarget && /^\d*\.?\d+$/.test(t) ? price(Number(t)) : t;
  };
  function start() { draft = value; err = ''; editing = true; }
  async function submit() {
    const t = draft.trim();
    if (isTarget && t && !/^\d*\.?\d+$/.test(t.replace(/[$,\s]/g, ''))) { err = 'Type the target price as a number, for example 25 or 0.004.'; return; }
    const body = isTarget ? { moon_target: t.replace(/[$,\s]/g, '') } : { invalidation_price: t };
    err = '';
    try { await save.mutateAsync({ subject, body }); editing = false; }
    catch (e) { err = `Not saved: ${(e as Error).message}.`; }
  }
</script>

<div class="meta" data-meta-edit={field}>
  {#if editing}
    <form class="form" onsubmit={(e) => { e.preventDefault(); submit(); }} novalidate>
      <label class="t-label lab" for={`${id}-f`}>{isTarget ? `Target price for ${ticker}, in dollars` : `What would prove the ${ticker} thesis wrong`}</label>
      {#if isTarget}
        <input id={`${id}-f`} class="in t-data" inputmode="decimal" placeholder="for example 25" bind:value={draft} aria-invalid={!!err} aria-describedby={err ? `${id}-e` : undefined} />
      {:else}
        <textarea id={`${id}-f`} class="in ta t-body" rows="3" maxlength="1000" placeholder="For example: a weekly close under the last low, or the team selling" bind:value={draft} aria-invalid={!!err} aria-describedby={err ? `${id}-e` : undefined}></textarea>
      {/if}
      {#if err}<p id={`${id}-e`} class="t-caption err" role="alert">{err}</p>{/if}
      <div class="acts">
        <Button type="submit" variant="primary" size="sm" pending={save.isPending} pendingLabel="Saving...">{isTarget ? 'Save the target' : 'Save'}</Button>
        <Button variant="link" size="sm" onclick={() => (editing = false)}>Cancel</Button>
      </div>
    </form>
  {:else}
    {#if !isTarget}<p class="t-body" class:muted={!value}>{value || 'Nothing written down yet.'}</p>{/if}
    {#if isTarget && !value}<p class="t-secondary muted">No target set. A target shows how far the price has come toward it.</p>{/if}
    <div class="acts">
      <Button variant="neutral" size="sm" glyph="text" onclick={start}>{isTarget ? (value ? 'Change the target' : 'Set a target') : value ? 'Edit' : 'Write it down'}</Button>
    </div>
  {/if}
  <details class="disc" bind:open={histOpen}>
    <summary class="t-secondary">Earlier versions</summary>
    {#if hist.isPending}<Skeleton lines={2} />
    {:else if hist.isError}<p class="t-secondary muted">The history is not answering.</p>
    {:else if mine.length}
      <ol class="hist">
        {#each mine as e, i (i)}<li><span class="t-caption muted">{day(e.ts)}</span><span class="t-secondary">{shown(e.from)} to {shown(e.to)}</span></li>{/each}
      </ol>
    {:else}<p class="t-secondary muted">No earlier versions.</p>{/if}
  </details>
</div>

<style>
  .meta { display: grid; gap: var(--size-2); min-width: 0; }
  p { margin: 0; }
  .muted { color: var(--fg-muted); }
  .err { color: var(--fg-danger); }
  .form { display: grid; gap: var(--size-2); }
  .lab { color: var(--fg-muted); }
  .in { width: 100%; padding: var(--size-2) 0; border: 0; border-bottom: 2px solid var(--fg); border-radius: 0; background: transparent; color: var(--fg); font: inherit; outline: none; }
  .in[aria-invalid="true"] { border-bottom-color: var(--fg-danger); }
  .in:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .ta { min-height: 72px; resize: vertical; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--size-2); align-items: center; }
  .disc summary { cursor: pointer; color: var(--fg-muted); }
  .disc[open] summary { margin-bottom: var(--size-2); }
  .hist { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--size-2); }
  .hist li { display: grid; gap: 2px; }
</style>
