<!-- What would prove it wrong, as a table: each condition with its weight, how it is checked, the number at the last
     check, its limit, its state and when it last changed. A row opens the condition in the panel. -->
<script lang="ts">
  import { dd, how, stateNote } from '$lib/desk';
  import { getCoinView } from './view.svelte';
  import StateWord from './StateWord.svelte';

  const v = getCoinView();
  const d = $derived(v.d!);
  const open = (n: number) => (v.panel = { kind: 'cond', n });
  const key = (e: KeyboardEvent, n: number) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); open(n); } };
</script>

<table class="tbl cond"><thead><tr><th>Condition</th><th>How it is checked</th><th>At the last check</th><th>Limit</th><th>State</th><th>Last changed</th></tr></thead><tbody>
  {#each d.conditions as c (c.n)}
    {@const note = stateNote(c)}
    <tr class={c.state} tabindex="0" aria-selected={v.panel?.kind === 'cond' && v.panel.n === c.n} onclick={() => open(c.n)} onkeydown={(e) => key(e, c.n)}>
      <td class="tx">{c.text}{#if c.weight}<small>{c.weight}</small>{/if}</td>
      <td class="how">{how(c)}</td>
      <td class="rd">{c.checks.length ? c.now : 'No check yet'}{#if c.at_freeze}<small>{c.at_freeze} when written</small>{/if}</td>
      <td class="lim">{c.limit_text}</td>
      <td class="st"><StateWord s={c.state} />{#if note}<small>{note}</small>{/if}</td>
      <td class="ch">{#if c.changed_at}{dd(c.changed_at)}{:else}{dd(d.note?.written_at)}<small>when written</small>{/if}</td>
    </tr>
  {/each}
</tbody></table>
