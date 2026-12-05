<!-- An entered wallet's coins. The signed-in wallet's own page is the first place, /. -->
<script lang="ts">
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { app } from '$lib/state/app.svelte';
  import WalletPage from '$lib/kit/WalletPage.svelte';
  const address = $derived(page.params.address ?? '');
  $effect(() => {
    if (app.wallet && app.wallet === address) goto('/', { replaceState: true });
  });
</script>

{#if app.wallet !== address}<WalletPage {address} />{/if}
