<!-- S06 The agent's rounds. A few times a day the agent takes a closer look over the whole treasury, on top of the
     hourly checks, and writes down for each token what it decided. Today's rounds as a list, newest first; choosing
     one opens it in the panel (closed until then) with one line per token and the agent's note, every number opening
     its fact. With no round yet the screen says when the first one is due. -->
<script lang="ts">
  import { api } from '$lib/api';
  import { getTeam } from '$lib/state/team.svelte';
  import { Resource } from '$lib/state/resource.svelte';
  import { useScreen } from '$lib/ui/screen.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Stage from '$lib/ui/Stage.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import FactText from '$lib/ui/FactText.svelte';
  import Help from '$lib/ui/Help.svelte';
  import type { Tool } from '$lib/ui/Rail.svelte';
  import { day, hhmm, plural, usd2 } from '$lib/format';
  import { plain } from '$lib/words';
  import type { FactLite } from '$lib/types';
  import '$lib/styles/screens/reviews.css';

  useScreen('reviews');
  type Item = { mint: string; symbol: string; instruction: string; note: string; fact_ids: number[]; refused: string | null; breach_id: number | null };
  type Review = { id: number; trigger: string; status: string; started_at: string | null; finished_at: string | null; created_at: string; cost_usd: number; summary: string | null; items: Item[]; facts: Record<string, FactLite>; error: string | null };
  const team = getTeam();
  const res = new Resource(() => api<Review[]>(team.path('reviews')));
  // When the next scheduled closer look is due (GET /api/reviews/next); none on sample data or when none is scheduled.
  let nextDue = $state('');
  $effect(() => { api<{ due_words: string }>(team.path('reviews/next')).then((n) => (nextDue = n.due_words || ''), () => (nextDue = '')); });
  const emptyLine = $derived(nextDue ? `No closer looks yet. The next one is at ${nextDue}.` : 'No closer looks yet. They run a few times a day.');
  const all = $derived((res.data ?? []).slice().sort((a, b) => (a.created_at < b.created_at ? 1 : -1)));
  let tab = $state('today');
  let only = $state(false);
  let sel = $state<number | null>(null);
  const at = (r: Review) => r.started_at ?? r.created_at;
  const lastDay = $derived(all[0] ? at(all[0]).slice(0, 10) : null);
  const shown = $derived(all.filter((r) => (tab === 'today' ? at(r).slice(0, 10) === lastDay : true) && (!only || r.items.some((i) => i.instruction !== 'nothing'))));
  const selR = $derived(all.find((r) => r.id === sel) ?? null);
  const found = (r: Review) => r.items.filter((i) => i.instruction && i.instruction !== 'nothing').length;
  // the closed set of instructions (core: nothing, watch, look_closer, propose, escalate), in the design's words
  const INSTR: Record<string, string> = { nothing: 'Nothing to do', watch: 'Keep watching', look_closer: 'Look closer', propose: 'Propose a fix', escalate: 'Tell the team' };
  const MEANS: Record<string, string> = {
    nothing: 'Nothing moved enough to matter.',
    watch: 'Something moved. The next closer look checks again.',
    look_closer: 'The agent reads more about this token now: its trading, how easily it can be sold and the token itself.',
    propose: 'A rule is outside its limit. The agent looks into it and may propose a fix for you to sign.',
    escalate: 'Something needs a person now. Every member gets a message.'
  };
  const TRIG: Record<string, string> = { scheduled: 'Regular', schedule: 'Regular', wake: 'Ran early', manual: 'Asked for by a member', boot: 'Regular' };
  const verdict = $derived.by(() => {
    if (res.loading) return ' ';
    if (res.error) return 'The rounds could not be read.';
    if (!all.length) return emptyLine;
    const t = all.filter((r) => at(r).slice(0, 10) === lastDay);
    const n = t.filter((r) => found(r) > 0).length;
    return `${t.length === 1 ? 'One closer look' : plural(t.length, 'closer look', 'closer looks')} on ${day(lastDay)}${n ? `, ${n} found something new` : ', nothing new found'}.`;
  });
  const tools = $derived<Tool[]>(all.length ? [{ id: 'only', label: 'Only the ones that found something', key: 'F', icon: 'eye', show: true, pressed: only, onclick: () => (only = !only) }] : []);
  function onkey(e: KeyboardEvent) {
    if ((e.key === 'j' || e.key === 'k') && shown.length) {
      const i = shown.findIndex((r) => r.id === sel);
      sel = shown[Math.max(0, Math.min(shown.length - 1, i < 0 ? 0 : i + (e.key === 'j' ? 1 : -1)))].id;
      return true;
    }
  }
</script>

<Screen title="The agent's rounds" {verdict} sub="These are its closer looks, a few times a day, beyond the hourly checks." panelKey={selR ? String(selR.id) : null} panelTitle={selR ? `Closer look at ${hhmm(at(selR))}` : ''} panel={selR ? panelBody : undefined} onclose={() => (sel = null)}>
  <Stage tabs={all.length ? [{ id: 'today', label: 'Latest day' }, { id: 'all', label: `Every closer look (${all.length})` }] : []} bind:tab {tools} {onkey} label="Closer looks" foot="Times are UTC · Data by CoinGecko API">
    {#if res.loading}<Loading rows={4} label="Reading the closer looks" />
    {:else if !all.length}
      <div class="empty" style="padding:8px 0;max-width:62ch"><div class="lab">Closer looks<Help label="Rounds" /></div><h2>{emptyLine}</h2><p class="say muted">A closer look goes over every token in the treasury and says for each one whether to leave it, keep watching it or propose a fix. The hourly checks run either way.</p></div>
    {:else if !shown.length}<p class="say muted">None of these found something new.</p><button class="btn alt" onclick={() => (only = false)}>Show every closer look</button>
    {:else}
      <table class="tbl"><thead><tr><th>Started<Help label="Started" /></th><th>Why it ran<Help label="Rounds" /></th><th>Found something<Help label="Found something" /></th><th class="num">AI cost<Help label="Cost of this round" /></th></tr></thead><tbody>
        {#each shown as r (r.id)}
          <tr class="pick" tabindex="0" aria-selected={sel === r.id} onclick={() => (sel = r.id)} onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (sel = r.id, e.preventDefault())}>
            <td style="white-space:nowrap">{tab === 'all' ? `${day(at(r))}, ` : ''}{hhmm(at(r))}</td>
            <td>{#if r.trigger === 'wake'}<StatusPill text="Ran early" kind="warn" help={false} />{:else}{TRIG[r.trigger] ?? 'Regular'}{/if}{r.status === 'failed' ? ' · did not finish' : ''}</td>
            <td>{found(r) ? plural(found(r), 'token', 'tokens') : 'Nothing new'}</td>
            <td class="num">{usd2(r.cost_usd)}</td>
          </tr>
        {/each}
      </tbody></table>
    {/if}
  </Stage>
  <div class="below"><div class="two">
    <section class="sheet" aria-label="What the agent can decide"><div class="bar"><span>What the agent can decide, for each token<Help label="What the agent can decide, for each token" /></span></div>
      <table class="tbl"><tbody>{#each Object.entries(INSTR) as [k, v] (k)}<tr><td><b>{v}</b><br /><span class="muted" style="font-size:13px">{MEANS[k]}</span></td></tr>{/each}</tbody></table>
      <p class="muted pad" style="font-size:13px">A closer look never signs and never moves money. A fix it proposes goes through the same safety checks and signatures as any other.</p></section>
    <section class="sheet" aria-label="In short"><div class="bar"><span>In short</span></div><div class="pad">
      <p class="say">{all.length ? `${plural(all.length, 'closer look', 'closer looks')} so far, ${usd2(all.reduce((a, r) => a + r.cost_usd, 0))} of AI time in all.` : 'No closer looks yet, so nothing has been spent on them.'}</p></div></section>
  </div></div>
</Screen>

{#snippet panelBody()}
  {#if selR}
    <dl class="kv"><dt>Started<Help label="Started" /></dt><dd>{day(at(selR))}, {hhmm(at(selR))}</dd><dt>Why it ran</dt><dd>{TRIG[selR.trigger] ?? 'Regular'}</dd><dt>AI cost<Help label="Cost of this round" /></dt><dd>{usd2(selR.cost_usd)}</dd></dl>
    {#if selR.summary}<p class="say"><FactText text={selR.summary} facts={selR.facts} /></p>{/if}
    {#if selR.error}<p class="muted">{plain(selR.error)}</p>{/if}
    <table class="tbl"><thead><tr><th>Token</th><th>Decided<Help label="Decided" /></th></tr></thead><tbody>
      {#each selR.items as it (it.mint)}<tr><td><b>{it.symbol}</b></td><td>{INSTR[it.instruction] ?? it.instruction}{#if it.note}<br /><span class="muted" style="font-size:13px"><FactText text={it.note} facts={selR.facts} /></span>{/if}{#if it.refused}<br /><span class="faint" style="font-size:13px">{plain(it.refused)}</span>{/if}</td></tr>{/each}
    </tbody></table>
  {/if}
{/snippet}
