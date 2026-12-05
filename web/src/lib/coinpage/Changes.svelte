<!-- Changed since yesterday: one row a change, worst first, each a state glyph, a bold head and the core's sentence,
     opening that condition on its coin's page. -->
<script lang="ts">
  import Icon from '$lib/ui/Icon.svelte';
  import { STATE, type Change } from '$lib/desk';
  import StateWord from './StateWord.svelte';
  let { rows, coin = true, onopen }: { rows: Change[]; coin?: boolean; onopen?: (c: Change) => void } = $props();
</script>

<ul class="chg">
  {#each rows as c, i (i)}
    <li>
      {#if c.state === 'fact'}<span class="dotm"><Icon name="dot" /></span>{:else}<StateWord s={c.state} text=" " />{/if}
      <span>{#if coin}<b class="sym">{c.coin}</b> {/if}<b style="font-weight:600">{c.head}</b> {c.text}</span>
      {#if onopen}<button class="link when" onclick={() => onopen(c)}>See it over time</button>{:else}<a class="link when" href={c.href} aria-label="{STATE[c.state]?.[0] ?? c.head} on {c.coin}">See {c.coin}</a>{/if}
    </li>
  {/each}
</ul>
