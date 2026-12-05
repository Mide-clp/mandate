<!-- One condition in the panel: its sentence and state, its numbers against the limit, how it is checked, what a break
     would mean, and every check. -->
<script lang="ts">
  import Icon from '$lib/ui/Icon.svelte';
  import { dd, stateNote, STATE } from '$lib/desk';
  import { getCoinView } from './view.svelte';
  import StateWord from './StateWord.svelte';
  import CondChart from './CondChart.svelte';

  let { n }: { n: number } = $props();
  const v = getCoinView();
  const c = $derived(v.d?.conditions.find((x) => x.n === n) ?? null);
  const written = $derived(v.d?.note?.written_at ?? null);
  const hour = $derived(String(v.d?.check_hour ?? 11).padStart(2, '0') + ':00 UTC');
  const last = $derived(c?.checks[c.checks.length - 1] ?? null);
  const note = $derived(c ? stateNote(c) : '');
  const rows = $derived(c ? [...c.checks].reverse() : []);
</script>

{#if c}
  <div><div style="font:600 17px/1.35 var(--f-form)">{c.text}</div><div style="margin-top:8px"><StateWord s={c.state} />{#if note}<small class="u">{note}</small>{/if}</div></div>
  {#if c.kind === 'counted'}<div class="pchart"><CondChart {c} {written} limit={c.limit} /></div>{/if}
  <dl class="kv">
    <dt>When the note was written</dt><dd>{c.at_freeze || 'Not known'}</dd>
    <dt>At the last check</dt><dd>{last ? last.display : 'No check yet'}</dd>
    {#if c.limit_text}<dt>Limit</dt><dd>{c.limit_text}</dd>{/if}
    <dt>Last changed</dt><dd>{c.changed_at ? dd(c.changed_at) : `${dd(written)}, when written`}</dd>
  </dl>
  <div><div class="lab">How it is checked</div>
    {#if c.kind === 'event'}
      <p style="margin:4px 0 0;line-height:1.5">Each day AI reads the news for this and must name 2 sources. If it finds none, the state is "Could not check". It never guesses.</p>
      {#if c.sources.length}<p class="muted" style="margin:6px 0 0;font-size:13px">Sources at the last check: {#each c.sources as s, i (i)}{i ? ', ' : ''}<a href={s} target="_blank" rel="noopener noreferrer">{s.replace(/^https?:\/\//, '').split('/')[0]}</a>{/each}.</p>{/if}
    {:else if c.persistence > 1}
      <p style="margin:4px 0 0;line-height:1.5">Code gets the number once a day, from {hour}. It is broken after {c.persistence} checks in a row outside its limit, {c.limit_text}. One check outside the limit is not a break.</p>
    {:else}
      <p style="margin:4px 0 0;line-height:1.5">Code gets the number once a day, from {hour}. This note was written before Mandate waited for checks in a row: it is broken at the first check outside its limit, {c.limit_text}.</p>
    {/if}
  </div>
  {#if c.weight || c.breach_means}<div><div class="lab">If it breaks</div><p style="margin:4px 0 0;line-height:1.5">{#if c.weight}<b>{c.weight}.</b> {/if}{c.breach_means}</p></div>{/if}
  {#if rows.length}
    <div><div class="lab">Every check</div><table class="tbl ptab" style="margin-top:4px"><tbody>
      {#each rows as k, i (i)}<tr><td>{dd(k.at)}</td><td>{k.display}</td><td><StateWord s={k.state} text={k.state === 'out' ? `Outside, ${k.streak} of ${c.persistence}` : STATE[k.state]?.[0]} /></td></tr>{/each}
    </tbody></table></div>
  {/if}
  {#if c.fact}<button class="btn alt sm" onclick={() => (v.panel = { kind: 'fact', n: c.fact! })}><Icon name="look" />See the fact it rests on ({c.fact})</button>{/if}
{/if}
