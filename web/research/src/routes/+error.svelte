<!--
  No page at this address, or a page that failed to open: the same words as the front pages, inside Mandate's frame.
-->
<script lang="ts">
  import { page } from '$app/state';
  import Frame from '#lib/mandate/Frame.svelte';
  const missing = $derived(page.status === 404);
</script>

<svelte:head><title>{missing ? 'No page here' : 'Mandate could not open this page'} · Mandate</title></svelte:head>

<Frame>
  <main class="err" id="content" tabindex="-1" data-error={page.status}>
    <p class="t-label muted">{missing ? 'No page here' : 'Not opened'}</p>
    <h1 class="t-h1">{missing ? 'There is no page at this address.' : 'Mandate could not open this page just now.'}</h1>
    <p class="t-body muted">{missing ? 'Enter a wallet or a coin in the field above, or go back to the start.' : 'Nothing was changed. Try again in a minute.'}</p>
    <p><a class="go" href="/">Go to the start</a></p>
  </main>
</Frame>

<style>
  .err { display: grid; gap: var(--size-3); max-width: 640px; padding: var(--space-page) var(--space-gutter); outline: none; }
  @media (--bp-sm) { .err { padding: var(--space-page) var(--space-gutter-desk); } }
  .go { display: inline-flex; align-items: center; height: 44px; padding: 0 18px; border: 1px solid var(--border-strong); border-radius: var(--radius-md, 6px); color: var(--fg); font-weight: 600; text-decoration: none; }
</style>
