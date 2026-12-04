<!-- Page not found, and any other page that fails to open, inside the app's frame (product review 1, finding 14). -->
<script lang="ts">
  import { page } from '$app/state';
  import { app } from '$lib/state/app.svelte';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  // Home is the team the visitor or member was in, else the first of theirs, else the example team, else the front door.
  const inTeam = $derived(page.url.pathname.match(/^\/t\/(\d+)/)?.[1] ?? null);
  const mine = $derived((app.me?.teams ?? []).find((t) => !t.is_demo)?.id ?? null);
  const home = $derived(inTeam ? `/t/${inTeam}` : mine ? `/t/${mine}` : app.demoId ? `/t/${app.demoId}` : '/');
  const missing = $derived(page.status === 404);
</script>

<PublicFrame title={missing ? 'No page here · Mandate' : 'Mandate could not open this page · Mandate'}>
  <Screen title={missing ? 'No page here' : 'Mandate could not open this page'} verdict={missing ? 'There is no page at this address.' : 'Mandate could not open this page just now.'} sub={missing ? '' : 'Nothing was changed. Try again in a moment.'}>
    {#snippet acts()}<a class="btn" href={home}>Go to Home</a>{/snippet}
  </Screen>
</PublicFrame>
