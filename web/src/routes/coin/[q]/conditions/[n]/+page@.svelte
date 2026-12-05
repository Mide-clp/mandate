<!-- One condition of the latest note on a coin, by its number: /coin/{id}/conditions/{n}. The coin page gives the
     condition's id (GET /api/coins/{q}, condition_ids), then the condition's own screen reads it. -->
<script lang="ts">
  import { page } from '$app/state';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import { ApiError } from '$lib/api';
  import { getCoin } from '$lib/coin';
  import ConditionScreen from '$lib/coinpage/ConditionScreen.svelte';

  const q = $derived((page.params.q ?? '').trim());
  const n = $derived(page.params.n ?? '');
  let cid = $state<string | null>(null);
  let err = $state('');
  $effect(() => {
    const want = q + '/' + n;
    cid = null;
    err = '';
    getCoin(q).then(
      (p) => { if (want === q + '/' + n) cid = String(p.condition_ids?.[n] ?? 0); },
      (e) => { if (want === q + '/' + n) err = e instanceof ApiError && e.sentence ? e.sentence : 'Try again in a minute.'; }
    );
  });
</script>

{#if cid !== null}
  {#key cid}<ConditionScreen {q} {cid} />{/key}
{:else}
  <PublicFrame title="{q.toUpperCase()} · Mandate">
    <Screen title={q.toUpperCase()} verdict={err ? 'Mandate could not open this condition just now.' : 'Opening this condition.'} sub={err}>
      {#if !err}<section class="sheet" aria-busy="true"><div style="display:grid;gap:10px;padding:18px"><span class="skel" style="width:40%;height:20px"></span><span class="skel" style="height:80px"></span></div></section>{/if}
    </Screen>
  </PublicFrame>
{/if}
