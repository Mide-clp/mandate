<!-- The way in to the pages for running Mandate: the main app sends an admin wallet's address here as ?to=, and this
     page opens it. Only /research/admin and /research/platform are followed; one that names no page says so. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import Frame from '#lib/mandate/Frame.svelte';
  let missing = $state(false);
  onMount(() => {
    const to = new URLSearchParams(location.search).get('to') ?? '';
    // only the pages for running Mandate live in this build; every other address under /research is the main app's
    const ok = /^\/research\/(admin|platform)(\/|\?|#|$)/.test(to);
    if (!ok) return void location.replace('/research');
    goto(to, { replaceState: true }).catch(() => { missing = true; });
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
