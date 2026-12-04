<!-- A sentence the agent wrote, with each {fact:N} token shown as its stored figure (a Fig: it opens where the number
     comes from). The agent never retypes a number; this is where its figures come back in. Treasury, not vault. -->
<script lang="ts">
  import Fig from './Fig.svelte';
  import { plain } from '$lib/words';
  import type { FactLite } from '$lib/types';
  let { text, facts }: { text: string; facts: Record<string, FactLite> } = $props();
  const parts = $derived(plain(text).split(/(\{fact:\d+\})/g).filter(Boolean));
</script>

{#each parts as p, i (i)}{@const m = p.match(/^\{fact:(\d+)\}$/)}{#if m}<span class="nw"><Fig id={+m[1]} text={facts[m[1]]?.display ?? 'a number Mandate kept'} /></span>{:else}{p}{/if}{/each}
