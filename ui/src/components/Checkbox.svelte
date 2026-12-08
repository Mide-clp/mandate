<!--
  Checkbox: one boolean choice, or the selection of a row with a mixed state (select all over some rows).
  It is a native input[type=checkbox]. Thus Space toggles it, a form submits it, and a screen reader reads it correctly.
  The box is drawn over the input.
  Box: a control.check square (16 px) with radius.sm on a filled surface with shadow.xs.
  It has the accent fill (solid) when checked or mixed.
  The row is at least 24 px tall, so the full label is the target.
  Colour is not the only mark: a tick or a bar is also drawn.
  The look comes only from tokens (control.check, radius.sm, solid, solid.contrast, bg.surface, border, fg.danger, ring).
  Props: checked (bindable), indeterminate (bindable; the mixed state, which the next click clears), label (or a
  children snippet), hint (a line below the label), error (a line below it, and aria-invalid), disabled, name, value,
  hideLabel (the label is for screen readers only, as in a table selection column), onchange(checked).
  Hooks: [data-component="Checkbox"], [data-state=checked|unchecked|mixed].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  let { checked = $bindable(false), indeterminate = $bindable(false), label, hint, error, disabled = false, name, value, hideLabel = false, onchange, children }: {
    checked?: boolean; indeterminate?: boolean; label?: string; hint?: string; error?: string; disabled?: boolean; name?: string; value?: string;
    hideLabel?: boolean; onchange?: (checked: boolean) => void; children?: Snippet;
  } = $props();
  const uid = $props.id();
  const st = $derived(indeterminate ? 'mixed' : checked ? 'checked' : 'unchecked');
  const described = $derived([hint ? `${uid}-hint` : '', error ? `${uid}-err` : ''].filter(Boolean).join(' ') || undefined);
</script>

<div class="check" data-component="Checkbox" data-state={st} data-disabled={disabled ? 'true' : undefined} data-invalid={error ? 'true' : undefined}>
  <label class="row" for="{uid}-box">
    <span class="mark">
      <input id="{uid}-box" type="checkbox" bind:checked bind:indeterminate {disabled} {name} {value}
        aria-invalid={error ? 'true' : undefined} aria-describedby={described} onchange={() => onchange?.(checked)} />
      <svg class="ink" viewBox="0 0 16 16" aria-hidden="true" focusable="false">
        {#if indeterminate}<path d="M4 8h8" />{:else}<path d="M3.5 8.5l3 3 6-7" />{/if}
      </svg>
    </span>
    <span class="text t-body" class:sr-only={hideLabel}>{#if children}{@render children()}{:else}{label}{/if}</span>
  </label>
  {#if hint}<p class="hint t-caption" id="{uid}-hint">{hint}</p>{/if}
  {#if error}<p class="err t-caption" id="{uid}-err">{error}</p>{/if}
</div>

<style>
  .check { display: grid; gap: 2px; }
  .row { display: inline-flex; align-items: center; gap: var(--size-2); min-height: var(--size-6); min-width: var(--size-6); color: var(--fg); cursor: pointer; }
  .mark { position: relative; display: grid; place-items: center; flex: none; width: var(--control-check); height: var(--control-check); }
  input {
    appearance: none; margin: 0; width: 100%; height: 100%; border: 1px solid var(--border); border-radius: var(--radius-sm);
    background: var(--bg-surface, var(--bg-app)); box-shadow: var(--shadow-xs); cursor: pointer;
  }
  input:checked, input:indeterminate { background: var(--solid); border-color: var(--solid); box-shadow: none; }
  input:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .ink { position: absolute; inset: 0; width: 100%; height: 100%; fill: none; stroke: var(--solid-contrast); stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; pointer-events: none; opacity: 0; }
  input:checked + .ink, input:indeterminate + .ink { opacity: 1; }
  @media (hover: hover) { .row:hover input:not(:checked):not(:indeterminate):not(:disabled) { border-color: var(--border-hover); } }
  .check[data-invalid="true"] input { border-color: var(--fg-danger); }
  .check[data-disabled="true"] .row { cursor: not-allowed; color: var(--fg-muted); }
  .check[data-disabled="true"] input { cursor: not-allowed; border-color: var(--border-subtle); background: var(--bg-subtle); }
  .check[data-disabled="true"] input:checked, .check[data-disabled="true"] input:indeterminate { background: var(--solid-neutral); border-color: var(--solid-neutral); }
  .hint, .err { margin: 0; padding-inline-start: calc(var(--control-check) + var(--size-2)); }
  .hint { color: var(--fg-muted); }
  .err { color: var(--fg-danger); }
</style>
