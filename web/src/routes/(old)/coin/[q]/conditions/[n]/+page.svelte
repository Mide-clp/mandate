<!-- One condition, /coin/{id}/conditions/{n}: Conditions over time with that condition open in the panel. -->
<script lang="ts">
  import { page } from '$app/state';
  import CondsTab from '$lib/coinpage/CondsTab.svelte';
  import { getCoinView } from '$lib/coinpage/view.svelte';

  const v = getCoinView();
  $effect(() => {
    const n = Number(page.params.n);
    if (v.d && Number.isInteger(n) && v.d.conditions.some((c) => c.n === n)) v.panel = { kind: 'cond', n };
  });
</script>

<CondsTab />
