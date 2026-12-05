<!--
  UsdField: the underline money input (component-text-input, kind usd). Micro-label, the control row with the USD
  unit suffix, a description and an error slot that exists from first render. Validates on blur first, then on
  every input once an error has shown; strips a leading $, commas and spaces; normalises to two decimals on blur when
  it parses and leaves an invalid value as typed. Never type="number".
  Props: label, value (bindable text), description, error (bindable message or ''), min (lowest allowed amount),
  onenter (Enter inside the field never submits; the caller may focus its Save).
-->
<script lang="ts">
  let { label, value = $bindable(''), description, error = $bindable(''), min = 0.01 }:
    { label: string; value?: string; description?: string; error?: string; min?: number } = $props();
  const id = $props.id();
  let touched = $state(false);
  function parse(s: string): number | null {
    const t = s.trim().replace(/^\$/, '').replace(/[,\s]/g, '');
    if (!/^\d+(\.\d{0,2})?$/.test(t)) return null;
    return Number(t);
  }
  function validate(): boolean {
    const n = parse(value);
    if (n === null) { error = 'Enter a figure in USD with up to two decimals.'; return false; }
    if (n < min) { error = min <= 0.01 ? "Enter an amount of at least $0.01." : `Enter an amount of at least $${min}.`; return false; }
    error = '';
    return true;
  }
  function blur() {
    touched = true;
    if (validate()) { const n = parse(value)!; const c = Math.round(n * 100); value = `${Math.trunc(c / 100)}.${String(c % 100).padStart(2, '0')}`; }
  }
</script>

<div class="field" data-component="FieldGroup" data-kind="usd" data-state={error ? 'error' : 'default'}>
  <label class="t-label lab" for={id}>{label}</label>
  <div class="row">
    <input {id} class="inp" type="text" inputmode="decimal" autocomplete="off" placeholder="0.00" bind:value
      aria-invalid={error ? 'true' : undefined} aria-describedby={`${id}-unit ${id}-desc ${id}-err`}
      onblur={blur} oninput={() => { if (touched && error) validate(); }} onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); blur(); } }} />
    <span class="t-data unit" id={`${id}-unit`}>USD</span>
  </div>
  {#if description}<p class="t-secondary desc" id={`${id}-desc`}>{description}</p>{/if}
  <p class="t-caption err" id={`${id}-err`} role="alert">{error}</p>
</div>

<style>
  .field { display: grid; gap: var(--size-2); }
  .lab { color: var(--fg-muted); }
  .row { display: inline-flex; align-items: center; gap: var(--size-2); justify-self: start; border-radius: var(--radius-md); }
  .row:has(.inp:focus-visible) { outline: 2px solid var(--ring); outline-offset: 2px; box-shadow: 0 0 0 6px var(--ring-contrast); }
  .inp { width: 120px; height: var(--size-8); padding: 0; border: 0; border-bottom: 1px solid var(--border); background: transparent; color: var(--fg); font-family: var(--font-mono); font-size: var(--text-secondary); text-align: end; outline: none; border-radius: 0; }
  @media (hover: hover) { .inp:hover { border-bottom-color: var(--border-hover); } }
  .inp:focus-visible { border-bottom: 2px solid var(--fg); }
  .inp[aria-invalid="true"] { border-bottom: 2px solid var(--solid-danger); }
  .unit, .desc { color: var(--fg-muted); }
  .desc, .err { margin: 0; }
  .err { color: var(--fg-danger); }
  .err:empty { margin-top: calc(-1 * var(--size-2)); }
  @media (width < 1024px) { .inp { height: var(--row-touch); } }
</style>
