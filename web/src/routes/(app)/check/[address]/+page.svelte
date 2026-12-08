<!-- A Squads address opens its Overview, for every visitor.
     A wallet, or a vault with no known team, opens the check-up page. That page says what the address is and the next step. -->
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
    // A vault address waits for the layout to change the link to its Squads address.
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
