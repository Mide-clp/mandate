<!-- A coin's numbers now, with no call yet: what Mandate looked at, each number opening its CoinGecko answer. -->
<script lang="ts">
  import Fig from '$lib/ui/Fig.svelte';
  import { day, hhmm } from '$lib/format';
  import type { CoinPage, CoinMeasure } from '$lib/coin';
  import { measureId } from './facts';
  let { p, sym }: { p: CoinPage; sym: string } = $props();
  const written = (iso: string | null) => (iso ? `${day(iso)}, ${hhmm(iso)} UTC` : '');
  const fig = (m: CoinMeasure, i: number) => (m.why || !m.response_hash ? null : measureId(i));
</script>

<section class="sheet" aria-label="{sym}'s numbers now">
  <div class="bar"><span>{sym}'s numbers now</span>{#if p.measures_at}<span class="faint" style="font-weight:500">Checked {written(p.measures_at)}</span>{/if}</div>
  {#if p.measures.length}
    <table class="tbl cond"><thead><tr><th>What Mandate looked at</th><th>Number</th></tr></thead><tbody>
      {#each p.measures as m, i (m.id)}
        {@const id = fig(m, i)}
        <tr><td class="tx">{m.label}</td><td class="rd">{#if id != null}<Fig {id} text={m.display} />{:else}{m.display}{/if}{#if m.why}<small>{m.why}</small>{/if}</td></tr>
      {/each}
    </tbody></table>
    <p class="foot">These are the only numbers a condition in a note may use. {p.measures_from === 'collected' ? "They are from Mandate's daily check of the coin." : 'Mandate took them from CoinGecko for this page and keeps them for 6 hours.'}</p>
  {:else}
    <div class="pad"><p class="say">Mandate could not get {sym}'s numbers from CoinGecko just now. Try again later.</p></div>
  {/if}
</section>
