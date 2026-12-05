<!-- /r/{token}: a shared check-up, as anyone with the link sees it. Figures from the day it was made, not updating. -->
<script lang="ts">
  import { page } from '$app/state';
  import CheckupPage from '$lib/checkup/CheckupPage.svelte';
</script>

<CheckupPage token={page.params.token} />
