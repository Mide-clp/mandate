<!-- The way in when the service did not hand an address under /research to this build itself: the front pages send
     the address here as ?to=, and this page opens it. Only addresses under /research are followed; one that names
     no page says so, in the same words as every other wrong address. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import Frame from '#lib/mandate/Frame.svelte';
  let missing = $state(false);
  onMount(() => {
    const to = new URLSearchParams(location.search).get('to') ?? '';
    const ok = to === '/research' || to.startsWith('/research/') || to.startsWith('/research?') || to.startsWith('/research#');
    goto(ok && !to.startsWith('/research/200.html') ? to : '/research', { replaceState: true }).catch(() => { missing = true; });
  });
</script>

{#if missing}
  <Frame>
    <main class="err" id="content" tabindex="-1">
      <p class="t-label muted">No page here</p>
      <h1 class="t-h1">There is no page at this address.</h1>
      <p class="t-body muted">Enter a wallet or a coin in the field above, or go back to the start.</p>
      <p><a class="go" href="/">Go to the start</a></p>
    </main>
  </Frame>
{/if}

<style>
  .err { display: grid; gap: var(--size-3); max-width: 640px; padding: var(--space-page) var(--space-gutter); outline: none; }
  @media (--bp-sm) { .err { padding: var(--space-page) var(--space-gutter-desk); } }
  .go { display: inline-flex; align-items: center; height: 44px; padding: 0 18px; border: 1px solid var(--border-strong); border-radius: var(--radius-md, 6px); color: var(--fg); font-weight: 600; text-decoration: none; }
</style>
