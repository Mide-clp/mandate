<!-- Conditions, /coin/{id}/conditions: every condition of the latest call, its limit, its last check, its state and
     when it last changed; each opens its own page with its daily checks over time (/coin/{id}/conditions/{n}). -->
<script lang="ts">
  import Icon from '$lib/ui/Icon.svelte';
  import Fig from '$lib/ui/Fig.svelte';
  import Help from '$lib/ui/Help.svelte';
  import { short, day, hhmm } from '$lib/format';
  import { STATE, conditionHref } from '$lib/coin';
  import { getCoinView } from '$lib/coinpage/view.svelte';

  const v = getCoinView();
  const p = $derived(v.p!);
  const q = $derived(v.q);
  const sym = $derived(p.symbol || short(p.mint));
  const conds = $derived(p.note?.conditions ?? []);
  const written = (iso: string | null) => (iso ? `${day(iso)}, ${hhmm(iso)} UTC` : '');
  const changed = (iso: string | null) => (iso ? day(iso).replace(/ \d{4}$/, '') : '');
</script>

{#if p.note}
  <section class="sheet" aria-label="What would prove it wrong">
    <div class="bar"><span>What would prove it wrong <Help label="What would prove it wrong" /></span><span class="faint" style="font-weight:500">{conds.length} {conds.length === 1 ? 'condition' : 'conditions'}, checked once a day</span></div>
    <table class="tbl cond"><thead><tr><th>Condition</th><th>Limit</th><th>Last check <Help label="Last check" /></th><th>State <Help label="State" /></th><th>Last changed</th></tr></thead><tbody>
      {#each conds as c (c.n)}
        {@const w = STATE[c.state] ?? STATE.unknown}
        <tr class={c.state}>
          <td class="tx"><a class="link" href={conditionHref(q, c.n)}>{c.sentence}</a></td>
          <td class="lim">{c.limit.display}</td>
          <td class="rd">{#if c.last_read.fact_id}<Fig id={c.last_read.fact_id} text={c.last_read.display} />{:else}{c.last_read.display === 'not known' ? 'Not known' : c.last_read.display}{/if}{#if c.last_read.at}<small>{written(c.last_read.at)}</small>{/if}</td>
          <td class="st"><span class="stw {c.state}"><Icon name={w[1]} />{w[0]}</span>{#if c.state_why}<small>{c.state_why}</small>{/if}{#if c.state === 'broken'}<a class="link brk" href={conditionHref(q, c.n)}>See what changed</a>{/if}</td>
          <td class="ch">{changed(c.changed_at)}</td>
        </tr>
      {/each}
    </tbody></table>
    <p class="foot">Close means within a tenth of its limit. Select a condition to see its daily checks. If a condition breaks, Mandate looks into what changed and writes it down. Mandate only ever prepares; you sign in your own wallet.</p>
  </section>
{:else}
  <section class="sheet" aria-label="Conditions"><div class="bar"><span>No call yet</span></div>
    <div class="pad"><p class="say">{sym} has no conditions yet. Each call says what would prove it wrong, and Mandate checks those conditions once a day.</p></div></section>
{/if}
