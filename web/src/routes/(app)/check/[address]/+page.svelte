<!-- A Squads address opens its Overview, for every visitor. An address that is a wallet, or a vault whose team is not
     found, opens the check-up page, which says what the address is and the way on. -->
<script lang="ts">
  import { page } from '$app/state';
  import { whatIs } from '$lib/lookup';
  import { looksLikeAddress } from '$lib/checkup';
  import Checkup from '$lib/squads/Checkup.svelte';
  import Overview from '$lib/squads/Overview.svelte';

  const address = $derived((page.params.address ?? '').trim());
  let found = $state<{ address: string; squads: boolean } | null>(null);
  $effect(() => {
    const a = address;
    found = null;
    if (!looksLikeAddress(a)) return void (found = { address: a, squads: false });
    // a vault's address waits for the layout to move the link to its Squads' address
    whatIs(a).then(
      (r) => a === address && !(r?.kind === 'squads' && r.id && r.id !== a) && (found = { address: a, squads: r?.kind === 'squads' || !r }),
      () => a === address && (found = { address: a, squads: true })
    );
  });
</script>

{#if !found || found.address !== address}
  <p class="wait">Opening this Squads…</p>
{:else if found.squads}
  <Overview {address} />
{:else}
  <Checkup {address} />
{/if}
