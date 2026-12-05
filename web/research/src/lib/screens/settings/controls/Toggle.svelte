<!--
  Toggle: an on and off switch for one setting (Bits UI Switch: button role="switch" with aria-checked, named by its
  label). The thumb slides over motion.fast; the track fills with ink when on. The visible word beside it says On or
  Off, so the state is never colour alone. Props: label (the accessible and visible name), checked, onchange,
  unavailable (a reason; the switch is aria-disabled and says why), hideLabel (label read by assistive tech only).
-->
<script lang="ts">
  import { Switch } from 'bits-ui';
  let { label, checked, onchange, unavailable, hideLabel = false, words = ['On', 'Off'] }: {
    label: string; checked: boolean; onchange: (v: boolean) => void; unavailable?: string; hideLabel?: boolean; words?: [string, string];
  } = $props();
  const id = $props.id();
</script>

<div class="tg" data-component="Toggle" data-on={checked ? 'true' : 'false'}>
  <label class="t-body" class:sr-only={hideLabel} for={id}>{label}</label>
  <span class="t-label word" aria-hidden="true">{checked ? words[0] : words[1]}</span>
  <Switch.Root {id} class="tg-switch" {checked} aria-disabled={unavailable ? 'true' : undefined} title={unavailable}
    onCheckedChange={(v) => { if (!unavailable) onchange(v); }}>
    <Switch.Thumb class="tg-thumb" />
  </Switch.Root>
</div>

<style>
  .tg { display: inline-flex; align-items: center; gap: var(--size-2); }
  .word { min-width: 3ch; color: var(--fg-muted); text-align: right; }
  .tg[data-on="true"] .word { color: var(--fg); }
  :global(.tg-switch) { position: relative; display: inline-flex; align-items: center; width: 44px; height: var(--size-6); padding: 2px; border-radius: var(--radius-pill); border: 1px solid var(--border); background: var(--bg-subtle); cursor: pointer; }
  :global(.tg-switch[data-state="checked"]) { background: var(--fg); border-color: var(--fg); }
  :global(.tg-switch[aria-disabled="true"]) { opacity: 0.6; }
  :global(.tg-switch:focus-visible) { outline: 2px solid var(--ring); outline-offset: 2px; }
  :global(.tg-thumb) { display: block; width: var(--size-4); height: var(--size-4); border-radius: var(--radius-pill); background: var(--fg-muted); }
  :global(.tg-thumb[data-state="checked"]) { transform: translateX(20px); background: var(--bg-app); }
  @media (prefers-reduced-motion: no-preference) { :global(.tg-thumb) { transition: transform var(--motion-fast) var(--ease-in-place); } }
</style>
