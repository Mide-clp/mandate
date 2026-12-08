<!--
  UiProvider: what the shared components need above them. Mount it one time in the root layout of an app.
  It holds the one tooltip provider with the platform timing: 200 ms to open, 300 ms warm, 0 to close.
  Keyboard focus opens at once. Thus Tip and InfoPopover work in all apps.
  Props: children.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { Tooltip } from 'bits-ui';
  import { MediaQuery } from 'svelte/reactivity';
  let { children }: { children: Snippet } = $props();
  // Touch screens get no hover tooltips. The InfoPopover still opens on tap.
  const touch = new MediaQuery('(hover: none) and (pointer: coarse)');
</script>

<Tooltip.Provider delayDuration={200} skipDelayDuration={300} disabled={touch.current}>
  {@render children()}
</Tooltip.Provider>
