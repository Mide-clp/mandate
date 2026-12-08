<!-- A shared check-up (/r/{token}): read-only for anyone, with short addresses. -->
<script lang="ts">
  import { page } from '$app/state';
  import Checkup from '$lib/squads/Checkup.svelte';
  const token = $derived((page.params.token ?? '').trim());
</script>

{#key token}<Checkup {token} />{/key}
