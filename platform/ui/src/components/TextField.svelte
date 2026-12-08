<!--
  TextField: one text input with a label and a box.
  It has an optional unit suffix, a hint line and an error line in the place of the field.
  The label is always a real label. hideLabel keeps it for screen readers only, for example next to a search glyph.
  aria-describedby connects the hint and the error to the input. An error sets aria-invalid.
  The error shows when the app gives one. The app decides when to validate (for example, on blur, then live).
  This component does not guess.
  Size: control.field tall on desk (36 px), control.lg on touch (44 px). radius.control.
  A filled surface (bg.surface) with the 3:1 field hairline (border) and shadow.xs.
  The hairline becomes darker on hover, and the ring shows on focus.
  A 14/20 medium label is above, and a 12/16 hint is below.
  The look comes only from tokens (control.*, radius.control, border, fg, fg.muted, fg.danger, bg.surface, ring,
  font.ui, and the figure role for numeric fields).
  Props: value (bindable), label, hideLabel, type (text | search | email | url | number | password | tel), placeholder,
  hint, error, unit (a suffix such as "USD" or "%"), required, disabled, readonly, name, autocomplete, inputmode, mono
  (a figure field: the figure role, tabular; a brand can set font.figure to a mono font), oninput(value),
  onchange(value), onblur(), input (bindable element).
  Hooks: [data-component="TextField"], [data-invalid].
-->
<script lang="ts">
  import type { HTMLInputAttributes } from 'svelte/elements';
  let {
    value = $bindable(''), label, hideLabel = false, type = 'text', placeholder, hint, error, unit, required = false, disabled = false,
    readonly = false, name, autocomplete, inputmode, mono = false, oninput, onchange, onblur, input = $bindable(null),
  }: {
    value?: string; label: string; hideLabel?: boolean; type?: 'text' | 'search' | 'email' | 'url' | 'number' | 'password' | 'tel';
    placeholder?: string; hint?: string; error?: string; unit?: string; required?: boolean; disabled?: boolean; readonly?: boolean; name?: string;
    autocomplete?: HTMLInputAttributes['autocomplete']; inputmode?: HTMLInputAttributes['inputmode']; mono?: boolean;
    oninput?: (value: string) => void; onchange?: (value: string) => void; onblur?: () => void; input?: HTMLInputElement | null;
  } = $props();
  const uid = $props.id();
  const described = $derived([unit ? `${uid}-unit` : '', hint ? `${uid}-hint` : '', error ? `${uid}-err` : ''].filter(Boolean).join(' ') || undefined);
</script>

<div class="field" data-component="TextField" data-invalid={error ? 'true' : undefined} data-disabled={disabled ? 'true' : undefined}>
  <label class="lab t-body" class:sr-only={hideLabel} for="{uid}-in">{label}{#if required}<span class="req" aria-hidden="true"> *</span>{/if}</label>
  <div class="box">
    <input bind:this={input} bind:value id="{uid}-in" class:t-body={!mono} class:t-data={mono} {type} {placeholder} {required} {disabled} {readonly} {name} {autocomplete} {inputmode}
      aria-invalid={error ? 'true' : undefined} aria-describedby={described}
      oninput={() => oninput?.(value)} onchange={() => onchange?.(value)} onblur={() => onblur?.()} />
    {#if unit}<span class="unit t-data" id="{uid}-unit">{unit}</span>{/if}
  </div>
  {#if hint}<p class="hint t-caption" id="{uid}-hint">{hint}</p>{/if}
  {#if error}<p class="err t-caption" id="{uid}-err">{error}</p>{/if}
</div>

<style>
  .field { display: grid; gap: 6px; min-width: 0; }
  .lab { color: var(--fg); font-weight: 500; }
  .req { color: var(--fg-muted); }
  .box { display: flex; align-items: center; gap: var(--size-2); height: var(--control-field); padding: 0 10px; border: 1px solid var(--border); border-radius: var(--radius-control, var(--radius-md)); background: var(--bg-surface, var(--bg-app)); color: var(--fg); box-shadow: var(--shadow-xs); cursor: text; }
  @media (hover: hover) { .box:hover { border-color: var(--border-hover); } }
  .box:focus-within { border-color: var(--border-hover); outline: 2px solid var(--ring); outline-offset: 2px; }
  input { flex: 1; min-width: 0; height: 100%; padding: 0; border: 0; background: transparent; color: var(--fg); outline: none; white-space: normal; }
  input.t-data { font-variant-numeric: tabular-nums; }
  input::placeholder { color: var(--fg-muted); }
  .unit { flex: none; color: var(--fg-muted); }
  .hint { margin: 0; color: var(--fg-muted); }
  .err { margin: 0; color: var(--fg-danger); }
  .field[data-invalid="true"] .box { border-color: var(--border-danger); background: var(--bg-danger-subtle); }
  .field[data-disabled="true"] .box { background: var(--bg-subtle); border-color: var(--border-subtle); box-shadow: none; cursor: not-allowed; }
  .field[data-disabled="true"] input { color: var(--fg-muted); cursor: not-allowed; }
  @media (pointer: coarse) { .box { height: var(--control-lg); } }
</style>
