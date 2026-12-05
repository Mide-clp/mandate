<!-- The older address of a condition, /coin/{id}/broken/{condition id}. A condition of the latest note moves to
     /coin/{id}/conditions/{n}, keeping ?sale= and ?w=; one from an earlier note is shown here as before. -->
<script lang="ts">
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import { getCoin } from '$lib/coin';
  import ConditionScreen from '$lib/coinpage/ConditionScreen.svelte';

  const q = $derived((page.params.q ?? '').trim());
  const cid = $derived(page.params.condition ?? '');
  let here = $state(false);
  $effect(() => {
    const id = Number(cid);
    here = false;
    getCoin(q).then(
      (p) => {
        const n = Object.entries(p.condition_ids ?? {}).find(([, v]) => v === id)?.[0];
        if (n != null) goto(`/coin/${encodeURIComponent(q)}/conditions/${n}${page.url.search}`, { replaceState: true });
        else here = true;
      },
      () => (here = true)
    );
  });
</script>

{#if here}
  {#key cid}<ConditionScreen {q} {cid} />{/key}
{:else}
  <PublicFrame title="{q.toUpperCase()} · Mandate">
    <Screen title={q.toUpperCase()} verdict="Opening this condition.">
      <section class="sheet" aria-busy="true"><div style="display:grid;gap:10px;padding:18px"><span class="skel" style="width:40%;height:20px"></span><span class="skel" style="height:80px"></span></div></section>
    </Screen>
  </PublicFrame>
{/if}
