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
  import { day, hhmm, pct, usd2, NOT_KNOWN } from '$lib/format';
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
  // audit S9: Practice runs is a tab only once there is one
  const hasPractice = $derived(!!cases.data?.cases.length);
  const tabs = $derived([{ id: 'advice', label: 'Each fix' }, ...(hasPractice ? [{ id: 'replay', label: 'Practice runs' }] : []), { id: 'decisions', label: 'Every decision' }]);
  $effect(() => { if (tab === 'replay' && !hasPractice) tab = 'advice'; });
  let range = $state(7);
  const lineOf = (n: number) => team.policy?.lines.find((l) => l.number === n) ?? null;
  // bug 5: both rows count fixes the same way ("0 of 1"); the looks to come count looks, so say which
  const lookedAt = (h: number) => rec.data?.grades.filter((g) => g.horizon_days === h && g.status !== 'due').length ?? 0;
  const stillToCome = $derived.by(() => {
    const due = (h: number) => rec.data?.grades.filter((g) => g.horizon_days === h && g.status === 'due').length ?? 0;
    const parts = [7, 30].filter((h) => due(h) > 0).map((h) => `${due(h) === 1 ? 'one' : due(h)} at ${h} days`);
    const n = rec.data?.counts.due ?? 0;
    return parts.length > 1 ? `${n} (${parts.join(', ')})` : `${n}`;
  });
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
    if (r.decision === 'decline') return 'Proposed nothing';
    if (r.decision === 'escalate') return 'Left it to your signers';
    if (p?.status === 'executed') return 'The agent proposed a fix and your signers carried it out';
    if (p?.status === 'rejected') return 'Rejected';
    if (p?.status === 'not_filed') return 'Worked out a fix but did not propose it';
    return 'Proposed a fix';
  };
  function grade(g: Grade | undefined) {
    if (!g) return { text: NOT_KNOWN, kind: 'ink' as const };
    // product review 2, B3 and row 20: the made-up team carries no dates in the real calendar
    if (g.status === 'due') return { text: team.isDemo ? `Due ${g.horizon_days} days after the fix` : `Checked on ${day(g.due_on)}`, kind: 'ink' as const };
    // the core grades a fix by whether the rule is within its limit at 7 and 30 days (core/internal/record)
    if (g.inside_limit) return { text: 'Within its limit', kind: 'ok' as const };
    if (g.inside_limit === false) return { text: 'Still outside its limit', kind: 'warn' as const };
    return { text: 'Could not tell', kind: 'warn' as const };
  }
  const carriedN = $derived(fixes.filter((f) => team.proposals.find((x) => x.id === f.r?.proposal_id)?.status === 'executed').length);
  const fixWords = (n: number) => (n === 1 ? '1 fix' : `${n} fixes`);
  const tooSoon = $derived(`Your team has ${carriedN ? 'carried out ' + fixWords(carriedN) : fixWords(fixes.length)}. It is too soon to say how ${(carriedN || fixes.length) === 1 ? 'it' : 'they'} turned out.`);
  // the deck's judged headline counts fixes at 7 days only; the core's counts mix the 7 and 30 day looks
  const keptWords = (k: number, n: number) => (n === 1 ? `Your 1 fix ${k ? 'kept' : 'did not keep'} the rule within its limit 7 days later.` : `${k} of your ${n} fixes kept the rule within its limit 7 days later.`);
  const at7 = $derived(rec.data?.grades.filter((g) => g.horizon_days === 7 && g.status === 'graded') ?? []);
  const verdict = $derived(rec.loading ? ' ' : rec.error || (at7.length ? keptWords(at7.filter((g) => g.inside_limit).length, at7.length) : fixes.length ? tooSoon : 'Your team has had no fixes yet.'));
  const dueOn = (h: number) => rec.data?.grades.find((g) => g.status === 'due' && g.horizon_days === h)?.due_on;
  const sub = $derived(rec.data && !rec.data.counts.graded ? (rec.data.counts.due && team.isDemo ? 'Mandate looks again 7 days after the fix, and 30 days after. Each time it compares the fix with doing nothing.' : rec.data.counts.due ? `Mandate looks again on ${day(dueOn(7) ?? dueOn(30))}, 7 days after the fix${dueOn(30) ? `, and on ${day(dueOn(30))}, 30 days after` : ''}. Each time it compares the fix with doing nothing.` : 'When the agent proposes its first fix, this page shows how it turned out 7 and 30 days later.') : '');
  const tools = $derived<Tool[]>([
    { id: 'd7', show: tab === 'advice', seg: 'Judged after', label: 'After 7 days', key: '7', pressed: range === 7, onclick: () => (range = 7) },
    { id: 'd30', show: tab === 'advice', seg: 'Judged after', label: 'After 30 days', key: '3', pressed: range === 30, onclick: () => (range = 30) }
  ]);
  const KIND: Record<string, string> = { investigated: 'Looked into it', proposed: 'Proposed', declined: 'No fix proposed', escalated: 'Left to your signers', held: 'Stopped', not_filed: 'Not proposed', skipped: 'Skipped', approved_spend: 'Cost approved', waited_for_you: 'Waited for you' };
</script>

<Screen title="Track record" {verdict} {sub}>
  <Stage {tabs} bind:tab {tools} label="Track record" foot="Results update every day at 00:05 UTC · Times are UTC · Data by CoinGecko API">
    {#if rec.loading || runs.loading}<Loading rows={4} label="Loading the track record" />
    {:else if tab === 'advice'}
      {#if !rec.data?.counts.graded}
        <div class="empty" style="padding:8px 0;max-width:62ch"><div class="lab">Each fix</div><h2>{fixes.length ? tooSoon : 'Your team has had no fixes yet.'}</h2><p class="say muted">For every fix, Mandate also works out where the rule would be if nobody had acted. After 7 and 30 days it compares the two.</p>{#if hasPractice}<p class="muted">The Practice runs tab shows what the agent would have chosen in past markets.</p>{/if}</div>
      {/if}
      {#if fixes.length}
        <table class="tbl adv" class:r30={range === 30}><thead><tr><th>Rule<Help label="Rule" /></th><th class="c-when">Date<Help label="Date" /></th><th>What happened</th><th>7 days later<Help label="After 7 days" /></th><th class="c-30">30 days later<Help label="After 30 days" /></th></tr></thead><tbody>
          {#each fixes as f (f.runId)}
            {@const g7 = grade(f.gs.find((g) => g.horizon_days === 7))}
            {@const g30 = grade(f.gs.find((g) => g.horizon_days === 30))}
            <tr class:cur={(range === 7 ? g7 : g30).text !== NOT_KNOWN}><td class="c-pr"><b><a href="/t/{team.id}/cases/{f.runId}">{f.name}</a></b></td><td class="c-when">{day(f.when)}</td><td class="did">{did(f.r)}</td><td class="c-7"><StatusPill text={g7.text} kind={g7.kind} help={false} /></td><td class="c-30"><StatusPill text={g30.text} kind={g30.kind} help={false} /></td></tr>
          {/each}
        </tbody></table>
        {#each fixes as f (f.runId)}{#each f.gs.filter((g) => g.horizon_days === range && g.status !== 'due') as g (g.id)}<p class="say" style="margin-top:12px"><b>{f.name}, {day(f.when)}.</b> {plain(g.sentence)}</p>{/each}{/each}
      {/if}
    {:else if tab === 'replay'}
      {#if cases.loading}<Loading rows={3} />
      {:else if !cases.data?.cases.length}
        <div class="empty" style="padding:8px 0;max-width:62ch"><div class="lab">Practice runs</div><h2>There are no practice runs yet.</h2><p class="say muted">{plain(cases.data?.note)}</p></div>
      {:else}
        <table class="tbl"><thead><tr><th>Practice run<Help label="Practice run: *" key="Practice run: *" /></th><th>Outcome</th></tr></thead><tbody>
          {#each cases.data.cases as c (c.id)}<tr><td>{c.title ?? `Case ${c.id}`}{c.day ? `, ${day(c.day)}` : ''}</td><td>{c.outcome ?? 'Not run yet'}</td></tr>{/each}
        </tbody></table>
        <p class="note-s">{plain(cases.data.note)}</p>
      {/if}
    {:else}
      {#if decisions.loading}<Loading rows={3} />
      {:else if !decisions.data?.length}<p class="say muted">The agent has made no decisions yet. It makes one each time a rule breaks.</p>
      {:else}
        <table class="tbl"><thead><tr><th>When</th><th>Decisions</th><th>What was decided<Help label="What was decided" /></th></tr></thead><tbody>
          {#each decisions.data as d (d.id)}<tr><td style="white-space:nowrap">{day(d.at)}, {hhmm(d.at)}</td><td>{KIND[d.kind] ?? d.kind.replace(/_/g, ' ')}</td><td>{plain(d.sentence, team.policy?.lines ?? [])}</td></tr>{/each}
        </tbody></table>
      {/if}
    {/if}
  </Stage>

  {#if !rec.loading}
    <div class="below"><div class="two">
      <section class="sheet" aria-label="The record in numbers"><div class="bar"><span>In numbers</span></div>
        <table class="tbl"><tbody>
          <!-- row 21: none looked at yet reads None yet, not 0 of 1 -->
          <tr><td>Fixes looked at again after 7 days</td><td class="num">{lookedAt(7) ? `${lookedAt(7)} of ${fixes.length}` : 'None yet'}</td></tr>
          <tr><td>Fixes looked at again after 30 days</td><td class="num">{lookedAt(30) ? `${lookedAt(30)} of ${fixes.length}` : 'None yet'}</td></tr>
          <tr><td>Looks still to come</td><td class="num">{stillToCome}</td></tr>
          {#if hasPractice}<tr><td>Practice runs</td><td class="num">{cases.data?.cases.length}</td></tr>{/if}
          <tr><td>AI fees for looking into problems</td><td class="num">{usd2((runs.data ?? []).reduce((a, r) => a + ((r as RunRow & { cost_usd?: number }).cost_usd ?? 0), 0))}</td></tr>
        </tbody></table></section>
      <section class="sheet" aria-label="How Mandate decides if a fix was good"><details class="how-d"><summary class="bar" style="cursor:pointer"><span>How Mandate decides if a fix was good<Help label="How Mandate decides if a fix was good" /></span></summary><div class="how">
        <p>When the agent proposes a fix, or decides to do nothing, Mandate saves the rule's number and that day's prices. Every day after, it works out where the rule would be if nobody had acted.</p>
        <p>After 7 and 30 days Mandate compares the two. A fix that is too new shows the date it will be looked at. A fix your signers rejected is compared too. Sometimes the signers were right.</p></div></details></section>
    </div></div>
  {/if}
</Screen>
