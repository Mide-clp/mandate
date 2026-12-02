<!--
  UiProvider: what the shared components need above them, mounted once in a console's root layout (platform/ui,
  decision D23). The one tooltip provider with the platform's timing (200 ms to open, 300 ms warm, 0 to close;
  keyboard focus opens at once), so Tip and InfoPopover work in any console.
  Props: children.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { Tooltip } from 'bits-ui';
  import { MediaQuery } from 'svelte/reactivity';
  let { children }: { children: Snippet } = $props();
  // Touch screens get no hover tooltips (the InfoPopover still opens on tap).
  const touch = new MediaQuery('(hover: none) and (pointer: coarse)');
</script>

<Tooltip.Provider delayDuration={200} skipDelayDuration={300} disabled={touch.current}>
  {@render children()}
</Tooltip.Provider>
