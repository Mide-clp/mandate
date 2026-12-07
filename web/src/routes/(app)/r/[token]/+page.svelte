<!-- A shared check-up: the link a maker shared (/r/{token}), read-only for anyone, addresses shortened. -->
<script lang="ts">
  import { page } from '$app/state';
  import Checkup from '$lib/squads/Checkup.svelte';
  const token = $derived((page.params.token ?? '').trim());
</script>

{#key token}<Checkup {token} />{/key}
