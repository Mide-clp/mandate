<!--
  ShortcutsSwitch: the "Single-key shortcuts" setting (headers skill, WCAG 2.1.4). Bits UI Switch (button
  role="switch" with aria-checked) labelled by a <label for>. Mirrored to localStorage mandate_shortcuts for first
  paint; mod+K and mod+B stay on because they carry a modifier. Used in the shortcut sheet and on Tune.
-->
<script lang="ts">
  import { Switch } from 'bits-ui';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';
  const id = $props.id();
</script>

<div class="row">
  <label class="t-body" for={id}>Single-key shortcuts</label>
  <Switch.Root {id} class="shortcuts-switch" checked={shortcuts.enabled} onCheckedChange={(v) => shortcuts.setEnabled(v)}>
    <Switch.Thumb class="shortcuts-thumb" />
  </Switch.Root>
</div>

<style>
  .row { display: flex; align-items: center; justify-content: space-between; gap: var(--size-3); }
  :global(.shortcuts-switch) { position: relative; display: inline-flex; align-items: center; width: 40px; height: var(--size-6); padding: 2px; border-radius: var(--radius-md); border: 1px solid var(--border); background: var(--bg-subtle); cursor: pointer; }
  :global(.shortcuts-switch[data-state="checked"]) { background: var(--fg); border-color: var(--fg); }
  :global(.shortcuts-thumb) { display: block; width: var(--size-4); height: var(--size-4); border-radius: var(--radius-md); background: var(--fg-muted); transition: transform var(--motion-fast) var(--ease-in-place); }
  :global(.shortcuts-thumb[data-state="checked"]) { transform: translateX(16px); background: var(--bg-app); }
</style>
