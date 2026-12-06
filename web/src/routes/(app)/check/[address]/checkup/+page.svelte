<!-- The check-up of a Squads a team keeps: the four graded parts, under the team bar. -->
<script lang="ts">
  import { page } from '$app/state';
  import Checkup from '$lib/squads/Checkup.svelte';
  const address = $derived((page.params.address ?? '').trim());
</script>

<Checkup {address} />
