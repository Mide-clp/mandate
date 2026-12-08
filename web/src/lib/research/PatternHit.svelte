<!-- On a coin's Yours block. When a coin you hold meets your pattern, or its condition breaks, it shows a sale.
     The sale follows your pattern, and you sign it in your own wallet. Otherwise nothing shows. -->
<script lang="ts">
  import { app } from '$lib/state/app.svelte';
  import { getPattern, type Hit, type Pattern } from '$lib/pattern';
  import SaleSheet from '$lib/kit/SaleSheet.svelte';

  let { mint }: { mint: string } = $props();
  let p = $state<Pattern | null>(null);
  let open = $state(false);
  $effect(() => {
    const w = app.wallet, on = app.signedIn;
    p = null;
    if (!w || !on) return;
    getPattern(w).then((x) => { if (w === app.wallet) p = x; }, () => {});
  });
  const hit = $derived<Hit | undefined>(p?.hits?.find((h) => h.mint === mint));
</script>

{#if p?.state === 'ready' && hit}
  <div class="pathit">
    <p class="lab">Your pattern</p>
    <p class="v">{hit.heading}</p>
    <p class="faint">{hit.line} {p.sentence}</p>
    <p class="acts"><button class="btn go" onclick={() => (open = true)}>Prepare the sale</button><a class="lk" href="/#pattern">See your pattern</a></p>
  </div>
  {#if open}<SaleSheet {mint} heading={hit.heading} onclose={() => (open = false)} />{/if}
{/if}

<style>
  .pathit { margin-top: 16px; padding: 14px 0; border-top: 1px solid var(--rule); border-bottom: 1px solid var(--rule); }
  .pathit .lab { font: 500 12.5px var(--sans); color: var(--ink-3); }
  .pathit .v { font-weight: 600; margin-top: 4px; }
  .pathit .faint { color: var(--ink-2); font-size: 14.5px; margin-top: 4px; max-width: 80ch; }
  .pathit .acts { display: flex; gap: 16px; align-items: center; flex-wrap: wrap; margin-top: 10px; }
  .pathit .lk { color: var(--ink-2); text-decoration: underline; text-underline-offset: 3px; }
</style>
