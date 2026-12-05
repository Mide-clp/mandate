<!-- Past calls, /coin/{id}/calls: every version, oldest first, each with how sure, its result after 7 days and its
     fingerprint on Solana; a later version lists what changed from the one before. -->
<script lang="ts">
  import Icon from '$lib/ui/Icon.svelte';
  import { short } from '$lib/format';
  import { explorerTx } from '$lib/coin';
  import { dd, ddt } from '$lib/desk';
  import { getCoinView } from '$lib/coinpage/view.svelte';

  const v = getCoinView();
  const d = $derived(v.d!);
  const sym = $derived(d.symbol || short(d.mint));
  const call = $derived(d.note?.call ?? null);
</script>

<section class="sheet" aria-label="Mandate's calls on {sym}">
  <div class="bar"><span>Mandate's calls on {sym}</span><a href="/record" style="padding-right:10px">See every call on the Record</a></div>
  <table class="tbl past"><thead><tr><th>Version</th><th>Written</th><th>Call</th><th>How sure</th><th>Right after 7 days?</th><th>Fingerprint on Solana</th></tr></thead><tbody>
    {#each d.versions as x (x.note_id)}
      <tr class:cur={x.current}>
        <td class="v"><b>Version {x.version}</b>{#if x.current}<small>The note on this page</small>{/if}</td>
        <td class="w">{ddt(x.written_at)}{#if x.what_changed.length}<ul>{#each x.what_changed as w, i (i)}<li>{w}</li>{/each}</ul>{/if}</td>
        <td class="cl">{x.said_words}{#if x.current && call && !call.stands && call.off_since}<small>No longer stands since {dd(call.off_since)}</small>{/if}</td>
        <td class="su">{x.confidence} of 100{#if x.confidence_before != null}<small>{x.confidence_before} before the second pass</small>{/if}</td>
        <td class="r7">{#if x.result}<span class="stw {x.result.right ? 'holds' : 'broken'}"><Icon name={x.result.right ? 'check' : 'cross'} />{x.result.right ? 'Right' : 'Wrong'}</span><small>{x.result.words}</small>{:else}Checked on {dd(x.due_at)}{/if}</td>
        <td class="fp">{#if x.tx}<a class="mono" href={explorerTx(x.tx)} target="_blank" rel="noopener noreferrer">{short(x.tx)}</a>{:else if x.fingerprint}Not on Solana yet{:else}None{/if}</td>
      </tr>
    {/each}
  </tbody></table>
  <p class="note3">{d.versions.length === 1 ? `This is Mandate's first note on ${sym}. ` : ''}Mandate never rewrites a note. A new version gets its own fingerprint on Solana the moment it is written, before anyone knows how the call ends. A call is checked 7 days after it is written, right or wrong, even when a condition has broken.</p>
</section>
<div class="below"><section class="sheet" aria-label="When Mandate writes a new version"><div class="pad"><b>When Mandate writes a new version.</b> <span class="muted">At most once a day for a coin, and only when its facts have moved enough to matter. Small price moves do not count.</span></div></section></div>
