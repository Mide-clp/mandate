<!-- A figure that opens where it comes from: a value with a dotted green underline. With no fact id it prints
     plain (a figure code worked out with nothing stored behind it). -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { getEvidence } from '$lib/state/evidence.svelte';
  let { id, text = '', children }: { id: number | null | undefined; text?: string; children?: Snippet } = $props();
  const ev = getEvidence();
  const on = $derived(!!ev && id != null && ev.current === id);
</script>

{#if id != null && ev}<button class="fig" aria-pressed={on ? 'true' : undefined} title="Where this figure comes from" onclick={(e) => { e.stopPropagation(); ev.show(id); }} onkeydown={(e) => e.stopPropagation()}>{#if children}{@render children()}{:else}{text}{/if}</button>{:else if children}{@render children()}{:else}{text}{/if}
