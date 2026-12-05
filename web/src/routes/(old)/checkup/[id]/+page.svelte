<!-- /checkup/{id}: one check-up, followed until it is ready. The id is its link. -->
<script lang="ts">
  import { page } from '$app/state';
  import CheckupPage from '$lib/checkup/CheckupPage.svelte';
</script>

<CheckupPage id={page.params.id} />
