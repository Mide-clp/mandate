<!-- Past calls, /coin/{id}/calls: every call Mandate has written on this coin, newest first, how it turned out after
     7 days (from GET /api/record once the call is a week old) and its fingerprint on Solana. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { short, day, hhmm } from '$lib/format';
  import { explorerTx } from '$lib/coin';
  import { getRecord, type RecordRow } from '$lib/record';
  import { getCoinView } from '$lib/coinpage/view.svelte';

  const v = getCoinView();
  const p = $derived(v.p!);
  const sym = $derived(p.symbol || short(p.mint));
  const note = $derived(p.note);
  let byId = $state<Map<number, RecordRow> | null>(null);
  onMount(() => {
    getRecord().then((r) => (byId = new Map(r.notes.map((n) => [n.id, n]))), () => (byId = new Map()));
  });
  type Row = { id: number; written_at: string | null; said: string; sha: string; sig: string; latest: boolean };
  const rows = $derived.by((): Row[] => {
    if (!note) return [];
    const self: Row = { id: note.id, written_at: note.written_at, said: note.call?.said_words ?? '', sha: note.sha256, sig: p.fingerprint_signature ?? '', latest: true };
    return [self, ...p.past.map((x) => ({ id: x.id, written_at: x.written_at, said: x.said_words, sha: x.sha256, sig: x.fingerprint_signature ?? '', latest: false }))];
  });
  const written = (iso: string | null) => (iso ? `${day(iso)}, ${hhmm(iso)} UTC` : '');
  const turned = (r: Row) => {
    const x = byId?.get(r.id);
    if (x?.after_7_days) return x.after_7_days.words;
    if (x?.checked_on) return `Checked on ${day(x.checked_on + (x.checked_on.length === 10 ? 'T00:00:00Z' : '')).replace(/ \d{4}$/, '')}`;
    return byId ? 'Checked 7 days after it was written' : '';
  };
</script>

{#if note}
  <section class="sheet" aria-label="Mandate's calls on {sym}">
    <div class="bar"><span>Mandate's calls on {sym}</span><span class="faint" style="font-weight:500">{rows.length} {rows.length === 1 ? 'call' : 'calls'}</span></div>
    <table class="tbl past"><thead><tr><th>Written</th><th>Call</th><th>How it turned out</th><th>Fingerprint</th></tr></thead><tbody>
      {#each rows as r (r.id)}
        <tr>
          <td>{written(r.written_at)}{#if r.latest && rows.length > 1}<small>The latest call</small>{/if}</td>
          <td>{r.said}</td>
          <td class="r7">{#if byId}{turned(r)}{:else}<span class="skel" style="width:120px;height:12px;display:inline-block"></span>{/if}</td>
          <td class="fp">{#if r.sig}<a class="mono" href={explorerTx(r.sig)} target="_blank" rel="noopener noreferrer">{short(r.sig)}</a>{:else if r.sha}Waiting to be put on Solana{:else}None{/if}</td>
        </tr>
      {/each}
    </tbody></table>
    <p class="foot">{rows.length === 1 ? `This is Mandate's first call on ${sym}. ` : ''}Every call is on the Record, right or wrong. <a class="link" href="/record">Open the Record</a></p>
  </section>
{:else}
  <section class="sheet" aria-label="Past calls"><div class="bar"><span>No call yet</span></div>
    <div class="pad"><p class="say">Mandate has written no call on {sym} yet. Each call it writes is listed here with how it turned out and its fingerprint on Solana.</p></div></section>
{/if}
