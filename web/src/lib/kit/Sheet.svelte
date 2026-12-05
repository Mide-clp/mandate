<!-- The phone's bottom sheet: a fact or a condition opens in it. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';
  let { label, onclose, children }: { label: string; onclose: () => void; children: Snippet } = $props();
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && onclose()} />
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="scrim open" onclick={onclose}></div>
<div class="sheetp open" role="dialog" aria-modal="true" aria-label={label}>
  <div class="grab"></div>
  <button class="x" aria-label="Close" onclick={onclose}><Icon name="cross" /></button>
  {@render children()}
</div>
