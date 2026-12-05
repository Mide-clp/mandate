<!--
  NoteEdit: a note you click to write (rung 0 in the forms skill: saved as typed, no dialog, no toast). At rest the
  note, or "Add a note" in muted ink, as a quiet text button; a click swaps in an underline input with the old text
  selected. Enter or leaving the field saves; Escape puts the old note back. While saving the input is read only; a
  failure keeps the typed text and prints "Could not save. Retry" under it.
  Props: value (the saved note), label (accessible name, names what the note is on), placeholder, onsave (returns a
  promise).
  Hooks: [data-note-edit].
-->
<script lang="ts">
  import { tick } from 'svelte';
  let { value, label, placeholder = 'Add a note', onsave }: { value: string; label: string; placeholder?: string; onsave: (note: string) => Promise<unknown> } = $props();
  let editing = $state(false);
  let draft = $state('');
  let saving = $state(false);
  let failed = $state(false);
  let input = $state<HTMLInputElement>();
  let btn = $state<HTMLButtonElement>();

  async function open() {
    draft = value; editing = true; failed = false;
    await tick();
    input?.focus(); input?.select();
  }
  async function commit() {
    if (!editing || saving) return;
    const next = draft.trim();
    if (next === value.trim()) { editing = false; return; }
    saving = true; failed = false;
    try { await onsave(next); editing = false; await tick(); btn?.focus({ preventScroll: true }); }
    catch { failed = true; }
    finally { saving = false; }
  }
  async function cancel() { editing = false; failed = false; await tick(); btn?.focus({ preventScroll: true }); }
</script>

<span class="ne" data-note-edit>
  {#if editing}
    <input bind:this={input} class="inp t-secondary" type="text" bind:value={draft} aria-label={label} readonly={saving} aria-busy={saving} maxlength="400"
      onkeydown={(e) => { e.stopPropagation(); if (e.key === 'Enter') { e.preventDefault(); commit(); } else if (e.key === 'Escape') { e.preventDefault(); cancel(); } }}
      onblur={() => { if (!failed) commit(); }} />
    {#if saving}<span class="t-caption muted" role="status">Saving...</span>{/if}
    {#if failed}<span class="t-caption err" role="alert">Could not save. <button type="button" class="retry" onclick={commit}>Retry</button></span>{/if}
  {:else}
    <button bind:this={btn} type="button" class="show t-secondary" class:empty={!value} aria-label={value ? `${label}: ${value}. Edit` : label} onclick={open}>{value || placeholder}</button>
  {/if}
</span>

<style>
  .ne { display: inline-grid; gap: 2px; min-width: 0; max-width: 100%; }
  .show { max-width: 100%; padding: 0; border: 0; background: none; color: var(--fg); font: inherit; text-align: left; cursor: pointer; text-decoration: underline dotted 1px; text-decoration-color: var(--fg-muted); text-underline-offset: 3px; overflow-wrap: anywhere; }
  .show.empty { color: var(--fg-muted); }
  @media (hover: hover) { .show:hover { text-decoration-color: var(--fg); } }
  .show:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; border-radius: var(--radius-md); }
  .inp { width: min(100%, 420px); height: var(--size-8); padding: 0; border: 0; border-bottom: 2px solid var(--fg); background: transparent; color: var(--fg); font: inherit; outline: none; border-radius: 0; }
  .muted { color: var(--fg-muted); }
  .err { color: var(--fg-danger); }
  .retry { padding: 0; border: 0; background: none; color: inherit; font: inherit; text-decoration: underline; text-underline-offset: 2px; cursor: pointer; }
  @media (width < 1024px) { .inp { height: var(--row-touch); } }
</style>
