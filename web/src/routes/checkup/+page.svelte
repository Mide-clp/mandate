<!-- /checkup?a={address}: starts a check-up of the address from the front door, then moves to its own link. -->
<script lang="ts">
  import { page } from '$app/state';
  import CheckupPage from '$lib/checkup/CheckupPage.svelte';
</script>

{#key page.url.searchParams.get('a')}<CheckupPage address={(page.url.searchParams.get('a') ?? '').trim()} />{/key}
