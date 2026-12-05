<!-- The older address of a condition, /coin/{id}/broken/{condition id}: it moves to the condition on the coin page,
     /coin/{id}/conditions/{n}, or to Conditions when the condition is not in the latest note. -->
<script lang="ts">
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import { getDesk } from '$lib/desk';

  const q = $derived((page.params.q ?? '').trim());
  const cid = $derived(Number(page.params.condition ?? ''));
  $effect(() => {
    const base = `/coin/${encodeURIComponent(q)}/conditions`;
    getDesk(q).then(
      (d) => {
        const n = d.conditions.find((c) => c.id === cid)?.n;
        goto(n != null ? `${base}/${n}` : base, { replaceState: true });
      },
      () => goto(base, { replaceState: true })
    );
  });
</script>

<PublicFrame title="{q.toUpperCase()} · Mandate">
  <Screen title={q.toUpperCase()} verdict="Opening this condition.">
    <section class="sheet" aria-busy="true"><div style="display:grid;gap:10px;padding:18px"><span class="skel" style="width:40%;height:20px"></span><span class="skel" style="height:80px"></span></div></section>
  </Screen>
</PublicFrame>
