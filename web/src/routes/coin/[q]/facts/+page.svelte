<!-- Facts, /coin/{id}/facts: the facts behind the latest call, each with its source and the time it was read, each
     opening where it came from. With no call yet: the coin's numbers now. -->
<script lang="ts">
  import Fig from '$lib/ui/Fig.svelte';
  import { short, day, hhmm } from '$lib/format';
  import { getCoinView } from '$lib/coinpage/view.svelte';
  import Measures from '$lib/coinpage/Measures.svelte';

  const v = getCoinView();
  const p = $derived(v.p!);
  const sym = $derived(p.symbol || short(p.mint));
  const facts = $derived(p.note?.facts ?? []);
  const SOURCE: Record<string, string> = { coingecko: 'CoinGecko API', solana: 'Solana', rpc: 'Solana', jupiter: 'Jupiter' };
  const source = (s: string) => SOURCE[s?.toLowerCase()] ?? s;
  const at = (iso: string) => (iso ? `${day(iso)}, ${hhmm(iso)} UTC` : '');
</script>

{#if facts.length}
  <section class="sheet" aria-label="The facts behind the call">
    <div class="bar"><span>The facts behind the call</span><span class="faint" style="font-weight:500">{facts.length} {facts.length === 1 ? 'fact' : 'facts'}</span></div>
    <table class="tbl cond"><thead><tr><th>Fact</th><th>Number</th><th>Source</th><th>Read</th></tr></thead><tbody>
      {#each facts as f (f.id)}
        <tr><td class="tx">{f.label}</td><td class="rd"><Fig id={f.id} text={f.display} /></td><td>{source(f.source)}</td><td class="ch">{at(f.as_of)}</td></tr>
      {/each}
    </tbody></table>
    <p class="foot">Select a number to see where it came from and what the source said.</p>
  </section>
{:else}
  <Measures {p} {sym} />
{/if}
