<!-- S10 Track record. Each fix against doing nothing, graded at 7 and 30 days; practice runs on past markets; every
     decision the agent made. Each fix is titled by its rule and date. How a grade is made sits in a disclosure. -->
<script lang="ts">
  import { api } from '$lib/api';
  import { getTeam } from '$lib/state/team.svelte';
  import { Resource } from '$lib/state/resource.svelte';
  import { useScreen } from '$lib/ui/screen.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Stage from '$lib/ui/Stage.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import Help from '$lib/ui/Help.svelte';
  import type { Tool } from '$lib/ui/Rail.svelte';
  import { day, hhmm, pct, usd2 } from '$lib/format';
  import { plain, ruleName } from '$lib/words';
  import type { RunRow } from '$lib/types';
  import '$lib/styles/screens/record.css';

  useScreen('record');
  type Grade = { id: number; run_id: number; line_number: number; horizon_days: number; due_on: string; status: string; reading_then: number | null; inside_limit: boolean | null; token_change_pct: number | null; fact_ids: number[]; sentence: string; graded_at: string | null };
  type Record_ = { counts: { graded: number; held_up: number; due: number }; grades: Grade[]; sentence: string };
  type Cases = { cases: { id: number; title?: string; day?: string; outcome?: string }[]; runs: { id: number; status: string; passed?: number; of?: number; nothing?: number }[]; note: string };
  type Decision = { id: number; kind: string; sentence: string; at: string; run_id: number | null };
  const team = getTeam();
  const rec = new Resource(() => api<Record_>(team.path('record')));
  const cases = new Resource(() => api<Cases>(team.path('record/cases')));
  const decisions = new Resource(() => api<Decision[]>(team.path('decisions')));
  const runs = new Resource(() => api<(RunRow & { line_sentence?: string })[]>(team.path('runs')));

  let tab = $state('advice');
  let range = $state(7);
  const lineOf = (n: number) => team.policy?.lines.find((l) => l.number === n) ?? null;
  const fixes = $derived.by(() => {
    const byRun = new Map<number, Grade[]>();
    for (const g of rec.data?.grades ?? []) byRun.set(g.run_id, [...(byRun.get(g.run_id) ?? []), g]);
    return [...byRun.entries()].map(([runId, gs]) => {
      const r = runs.data?.find((x) => x.id === runId);
      const l = lineOf(gs[0].line_number);
      return { runId, gs, r, l, name: l ? ruleName(l) : 'This rule', when: r?.started_at ?? gs[0].due_on };
    });
  });
  const did = (r: RunRow | undefined) => {
    if (!r) return 'Looked into it';
    const p = team.proposals.find((x) => x.id === r.proposal_id);
    if (r.decision === 'decline') return 'Decided not to act';
    if (r.decision === 'escalate') return 'Asked the signers to decide';
    if (p?.status === 'executed') return 'Proposed a fix; it was carried out';
    if (p?.status === 'rejected') return 'Proposed a fix; the signers said no';
    if (p?.status === 'not_filed') return 'Chose a fix; not sent to Squads';
    return 'Proposed a fix';
  };
  function grade(g: Grade | undefined) {
    if (!g) return { text: 'n/a', kind: 'ink' as const };
    if (g.status === 'due') return { text: `Due ${day(g.due_on)}`, kind: 'ink' as const };
    if (g.inside_limit) return { text: 'Good', kind: 'ok' as const };
    if (g.inside_limit === false) return { text: 'Not yet inside', kind: 'warn' as const };
    return { text: 'Could not grade', kind: 'warn' as const };
  }
  const verdict = $derived(rec.loading ? ' ' : rec.error || (rec.data?.counts.graded ? `When the agent acted, your rules held ${rec.data.counts.held_up} times out of ${rec.data.counts.graded}.` : 'Nothing to grade yet.'));
  const sub = $derived(rec.data && !rec.data.counts.graded ? (rec.data.counts.due ? `The first grade is due ${day(rec.data.grades.find((g) => g.status === 'due')?.due_on)}. A week after the agent proposes a fix, you see here whether it helped.` : 'A week after the agent first proposes a fix, you will see here whether it helped.') : '');
  const tools = $derived<Tool[]>([
    { id: 'd7', show: tab === 'advice', seg: 'Graded after', label: 'After 7 days', key: '7', pressed: range === 7, onclick: () => (range = 7) },
    { id: 'd30', show: tab === 'advice', seg: 'Graded after', label: 'After 30 days', key: '3', pressed: range === 30, onclick: () => (range = 30) }
  ]);
  const KIND: Record<string, string> = { investigated: 'Looked into it', proposed: 'Proposed', declined: 'Declined', escalated: 'Asked the signers', held: 'Held', not_filed: 'Not sent', skipped: 'Skipped', approved_spend: 'Cost approved', waited_for_you: 'Waited for you' };
</script>

<Screen title="Track record" {verdict} {sub}>
  <Stage tabs={[{ id: 'advice', label: 'Each fix' }, { id: 'replay', label: 'Practice runs' }, { id: 'decisions', label: 'Every decision' }]} bind:tab {tools} label="Track record" foot="Times are UTC · Data by CoinGecko API">
    {#if rec.loading || runs.loading}<Loading rows={4} label="Reading the record" />
    {:else if tab === 'advice'}
      {#if !rec.data?.counts.graded}
        <div class="empty" style="padding:8px 0;max-width:62ch"><div class="lab">Each fix</div><h2>Nothing graded yet.</h2><p class="say muted">Each time the agent proposes a fix, Mandate keeps what the rule would have read had nobody acted, and a week later compares the two.</p><p class="muted">Practice runs, on the next tab, show how the agent chooses on past markets.</p></div>
      {/if}
      {#if fixes.length}
        <table class="tbl adv"><thead><tr><th>Rule<Help label="Rule" /></th><th class="c-when">Date<Help label="Date" /></th><th>What was done<Help label="What was done" /></th><th>After 7 days<Help label="After 7 days" /></th><th class="c-30">After 30 days<Help label="After 30 days" /></th></tr></thead><tbody>
          {#each fixes as f (f.runId)}
            {@const g7 = grade(f.gs.find((g) => g.horizon_days === 7))}
            {@const g30 = grade(f.gs.find((g) => g.horizon_days === 30))}
            <tr class:cur={(range === 7 ? g7 : g30).text !== 'n/a'}><td class="c-pr"><b><a href="/t/{team.id}/cases/{f.runId}">{f.name}</a></b></td><td class="c-when">{day(f.when)}</td><td class="did">{did(f.r)}</td><td><StatusPill text={g7.text} kind={g7.kind} help={false} /></td><td class="c-30"><StatusPill text={g30.text} kind={g30.kind} help={false} /></td></tr>
          {/each}
        </tbody></table>
        {#each fixes as f (f.runId)}{#each f.gs.filter((g) => g.horizon_days === range && g.status !== 'due') as g (g.id)}<p class="say" style="margin-top:12px"><b>{f.name}, {day(f.when)}.</b> {plain(g.sentence)}</p>{/each}{/each}
      {/if}
    {:else if tab === 'replay'}
      {#if cases.loading}<Loading rows={3} />
      {:else if !cases.data?.cases.length}
        <div class="empty" style="padding:8px 0;max-width:62ch"><div class="lab">Practice runs</div><h2>No practice runs built yet.</h2><p class="say muted">{plain(cases.data?.note)}</p></div>
      {:else}
        <table class="tbl"><thead><tr><th>Practice run<Help label="Practice run: *" key="Practice run: *" /></th><th>Outcome</th></tr></thead><tbody>
          {#each cases.data.cases as c (c.id)}<tr><td>{c.title ?? `Case ${c.id}`}{c.day ? `, ${day(c.day)}` : ''}</td><td>{c.outcome ?? 'Not run yet'}</td></tr>{/each}
        </tbody></table>
        <p class="note-s">{plain(cases.data.note)}</p>
      {/if}
    {:else}
      {#if decisions.loading}<Loading rows={3} />
      {:else if !decisions.data?.length}<p class="say muted">The agent has not decided anything yet.</p>
      {:else}
        <table class="tbl"><thead><tr><th>When<Help label="When" /></th><th>Decisions<Help label="Decisions" /></th><th>What was decided<Help label="What was decided" /></th></tr></thead><tbody>
          {#each decisions.data as d (d.id)}<tr><td style="white-space:nowrap">{day(d.at)}, {hhmm(d.at)}</td><td>{KIND[d.kind] ?? d.kind.replace(/_/g, ' ')}</td><td>{plain(d.sentence, team.policy?.lines ?? [])}</td></tr>{/each}
        </tbody></table>
      {/if}
    {/if}
  </Stage>

  {#if !rec.loading}
    <div class="below"><div class="two">
      <section class="sheet" aria-label="The record in numbers"><div class="bar"><span>In numbers<Help label="In numbers" /></span></div>
        <table class="tbl"><tbody>
          <tr><td>Fixes graded after 7 days ({rec.data?.grades.filter((g) => g.horizon_days === 7 && g.status !== 'due').length ?? 0})</td><td class="num">{rec.data?.counts.graded ? `${rec.data.counts.held_up} held` : 'None yet'}</td></tr>
          <tr><td>Fixes graded after 30 days</td><td class="num">{rec.data?.grades.filter((g) => g.horizon_days === 30 && g.status !== 'due').length ?? 0} of {fixes.length}</td></tr>
          <tr><td>Grades due</td><td class="num">{rec.data?.counts.due ?? 0}</td></tr>
          <tr><td>Practice runs</td><td class="num">{cases.data?.cases.length ? cases.data.cases.length : 'None built yet'}</td></tr>
          <tr><td>AI spent looking into problems</td><td class="num">{usd2((runs.data ?? []).reduce((a, r) => a + ((r as RunRow & { cost_usd?: number }).cost_usd ?? 0), 0))}</td></tr>
        </tbody></table></section>
      <section class="sheet" aria-label="How a grade is made"><details class="how-d"><summary class="bar" style="cursor:pointer"><span>How a grade is made<Help label="How a grade is made" /></span></summary><div class="how">
        <p>When the agent proposes a fix or decides to do nothing, code stores the rule's reading and that day's prices. Every day after, it reads the rule again and works out what doing nothing would have given.</p>
        <p>After 7 and 30 days the fix is graded against that. A grade not yet due shows its date. A fix the signers turned down is graded too, and the signers can be right.</p></div></details></section>
    </div></div>
  {/if}
</Screen>
