<!--
  ChoiceGroup: a choice of one from many. It has two looks over the same native radio group.
  The group is a fieldset, a legend and input[type=radio] with one name.
  Thus Tab enters at the selected option, the arrow keys move and select, and a form submits the value.
    segmented  two to five short choices that apply at once (a view or a filter).
               A filled track (bg.element, 4 px padding, radius.control).
               The selected segment is raised on bg.surface with shadow.xs, 14/20 medium. The other segments are muted.
               control.md tall (control.lg on touch).
    radio      two to five saved options, one on each line. Each has a round mark and an optional hint line.
               The selected mark has the accent fill and a light dot.
  Colour is not the only mark: the selected segment is raised and bold, and the selected radio has a filled dot.
  The look comes only from tokens (control.*, radius.*, bg.element, bg.surface, solid, border, fg, fg.muted, fg.danger).
  Props: options ({ value, label, hint?, disabled? }[]), value (bindable), label (the group name; required),
  hideLabel (the legend is for screen readers only), variant (segmented | radio), name, error, disabled,
  onchange(value). Hooks: [data-component="ChoiceGroup"][data-variant], [data-choice={value}][data-checked].
-->
<script lang="ts" module>
  export type Choice = { value: string; label: string; hint?: string; disabled?: boolean };
</script>
<script lang="ts">
  let { options, value = $bindable(''), label, hideLabel = false, variant = 'segmented', name, error, disabled = false, onchange }: {
    options: Choice[]; value?: string; label: string; hideLabel?: boolean; variant?: 'segmented' | 'radio'; name?: string; error?: string;
    disabled?: boolean; onchange?: (value: string) => void;
  } = $props();
  const uid = $props.id();
  const group = $derived(name ?? `choice-${uid}`);
</script>

<fieldset class="choice" data-component="ChoiceGroup" data-variant={variant} {disabled} aria-describedby={error ? `${uid}-err` : undefined} data-invalid={error ? "true" : undefined}>
  <legend class="legend t-label" class:sr-only={hideLabel}>{label}</legend>
  <div class="opts">
    {#each options as o (o.value)}
      <label class="opt" data-choice={o.value} data-checked={value === o.value ? 'true' : undefined} data-disabled={o.disabled || disabled ? 'true' : undefined}>
        <input type="radio" name={group} value={o.value} bind:group={value} disabled={o.disabled}
          aria-describedby={o.hint && variant === 'radio' ? `${uid}-${o.value}-hint` : undefined} onchange={() => onchange?.(o.value)} />
        {#if variant === 'radio'}<span class="dot" aria-hidden="true"></span>{/if}
        <span class="words">
          <span class="lbl t-body">{o.label}</span>
          {#if o.hint && variant === 'radio'}<span class="hint t-caption" id="{uid}-{o.value}-hint">{o.hint}</span>{/if}
        </span>
      </label>
    {/each}
  </div>
  {#if error}<p class="err t-caption" id="{uid}-err">{error}</p>{/if}
</fieldset>

<style>
  .choice { min-width: 0; margin: 0; padding: 0; border: 0; display: grid; gap: var(--size-2); }
  .legend { padding: 0; margin: 0 0 var(--size-1); color: var(--fg); font-size: var(--text-body); line-height: var(--text-body-lh); }
  .err { margin: 0; color: var(--fg-danger); }

  /* Segmented: a track with the selected segment raised. The input is invisible, but it keeps focus and the arrow keys. */
  .choice[data-variant="segmented"] .opts { display: inline-flex; width: fit-content; max-width: 100%; gap: 2px; padding: 3px; border-radius: var(--radius-control, var(--radius-md)); background: var(--bg-element); }
  .choice[data-variant="segmented"] .opt { position: relative; display: inline-flex; align-items: center; justify-content: center; min-width: 0; height: calc(var(--control-md) - 6px); padding: 0 10px; border: 1px solid transparent; border-radius: calc(var(--radius-control, var(--radius-md)) - 2px); color: var(--fg-muted); cursor: pointer; white-space: nowrap; }
  .choice[data-variant="segmented"] input { position: absolute; inset: 0; margin: 0; opacity: 0; cursor: pointer; }
  .choice[data-variant="segmented"] .opt[data-checked="true"] { background: var(--bg-surface, var(--bg-app)); border-color: var(--border-subtle); color: var(--fg); box-shadow: var(--shadow-xs); }
  .choice[data-variant="segmented"] .opt[data-checked="true"] .lbl { font-weight: 500; }
  .choice[data-variant="segmented"] .opt:has(input:focus-visible) { outline: 2px solid var(--ring); outline-offset: 1px; }
  @media (hover: hover) { .choice[data-variant="segmented"] .opt:not([data-checked="true"]):not([data-disabled="true"]):hover { color: var(--fg); } }
  @media (pointer: coarse) { .choice[data-variant="segmented"] .opt { height: calc(var(--control-lg) - 6px); } }

  /* Radio: one option on each line. The selected option has a round mark with an ink dot. */
  .choice[data-variant="radio"] .opts { display: grid; gap: var(--size-1); }
  .choice[data-variant="radio"] .opt { position: relative; display: grid; grid-template-columns: var(--control-check) minmax(0, 1fr); align-items: start; column-gap: var(--size-2); min-height: var(--size-6); padding-block: 2px; color: var(--fg); cursor: pointer; }
  .choice[data-variant="radio"] input { position: absolute; left: 0; top: 4px; width: var(--control-check); height: var(--control-check); margin: 0; opacity: 0; cursor: pointer; }
  .dot { box-sizing: border-box; width: var(--control-check); height: var(--control-check); margin-top: 2px; border: 1px solid var(--border); border-radius: var(--radius-pill); background: var(--bg-surface, var(--bg-app)); box-shadow: var(--shadow-xs); display: grid; place-items: center; pointer-events: none; }
  .dot::after { content: ""; width: 6px; height: 6px; border-radius: var(--radius-pill); background: var(--solid-contrast); opacity: 0; }
  .opt[data-checked="true"] .dot { background: var(--solid); border-color: var(--solid); box-shadow: none; }
  .opt[data-checked="true"] .dot::after { opacity: 1; }
  .choice[data-variant="radio"] .opt:has(input:focus-visible) .dot { outline: 2px solid var(--ring); outline-offset: 2px; }
  @media (hover: hover) { .choice[data-variant="radio"] .opt:not([data-checked="true"]):not([data-disabled="true"]):hover .dot { border-color: var(--border-hover); } }
  .words { display: grid; gap: 2px; min-width: 0; }
  .hint { color: var(--fg-muted); }
  .choice[data-invalid="true"] .dot { border-color: var(--fg-danger); }

  .opt[data-disabled="true"] { color: var(--fg-muted); cursor: not-allowed; }
  .opt[data-disabled="true"] input { cursor: not-allowed; }
  .opt[data-disabled="true"] .dot { border-color: var(--border-subtle); background: var(--bg-subtle); }
</style>
