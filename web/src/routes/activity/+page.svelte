<!-- S22 Activity.
     Public. What Mandate did on the coins it has notes on, newest first, grouped by day: each daily check and what
     changed in it, each note written with its version and fingerprint, each day calls were checked after 7 days. Each
     step its time, a glyph, what was done in words, a quiet line and a link to where it happened. Filters All, Notes,
     Daily checks, Results, with counts. The words are the core's (GET /api/activity); no wallet address is printed.
     States in the address: f=all|notes|checks|results, state=empty. -->
<script lang="ts">
  import { page } from '$app/state';
  import { replaceState } from '$app/navigation';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Help from '$lib/ui/Help.svelte';
  import { short, hhmm, longDay } from '$lib/format';
  import { ApiError } from '$lib/api';
  import { explorerTx } from '$lib/coin';
  import { dd } from '$lib/desk';
  import { getActivity, getGuide, hourUTC, ACTIVITY_FILTERS, type ActivityOut, type ActivityStep, type ActivityFilter } from '$lib/activity';

  const q0 = page.url.searchParams;
  const forceEmpty = q0.get('state') === 'empty';
  let a = $state<ActivityOut | null>(null);
  let err = $state<{ line: string; sub: string } | null>(null);
  let f = $state<ActivityFilter>(ACTIVITY_FILTERS.map(([k]) => k).find((k) => k === q0.get('f')) ?? 'all');
  let shown = $state(60);
  let checkHour = $state<number | null>(null);

  getActivity().then(
    (x) => (a = x),
    (e) => (err = { line: 'Mandate could not list what it did just now.', sub: e instanceof ApiError && e.sentence ? e.sentence : 'Try again in a minute.' })
  );
  getGuide().then((g) => (checkHour = g.daily_check_hour), () => {});

  const empty = $derived(forceEmpty || !!a?.empty);
  const firstAt = $derived(a?.first_notes_at && new Date(a.first_notes_at) > new Date() ? a.first_notes_at : null);
  // the day after the first notes, when the first daily check runs
  const firstCheck = $derived(firstAt ? new Date(new Date(firstAt).getTime() + 86400000).toISOString() : null);
  // the core sends every kind; the filter is applied here so switching needs no new request
  const list = $derived((a?.steps ?? []).filter((s) => f === 'all' || s.kind === f));

  // group by UTC day, newest first
  const groups = $derived.by(() => {
    const out: { day: string; steps: ActivityStep[] }[] = [];
    for (const s of list.slice(0, shown)) {
      const d = longDay(s.at);
      if (out.length && out[out.length - 1].day === d) out[out.length - 1].steps.push(s);
      else out.push({ day: d, steps: [s] });
    }
    return out;
  });

  function choose(x: ActivityFilter) {
    f = x;
    shown = 60;
    const u = new URL(page.url);
    if (x === 'all') u.searchParams.delete('f');
    else u.searchParams.set('f', x);
    replaceState(u, {});
  }
  const label = (k: ActivityFilter) => ACTIVITY_FILTERS.find(([x]) => x === k)?.[1] ?? '';
  const verdict = $derived(err ? err.line : a ? (empty && !a.empty ? 'Nothing yet.' : a.sentence) : 'Opening Activity.');
</script>

<svelte:head><meta name="robots" content="noindex" /></svelte:head>

<PublicFrame title="Activity · Mandate">
  <Screen title="Activity" {verdict} sub={err ? err.sub : a ? (empty ? 'Activity lists each note Mandate writes, each daily check and what changed in it, and each call checked after 7 days.' : a.sub) : ''}>
    {#if !a && !err}
      <section class="sheet" aria-busy="true"><div class="sk"><span class="skel" style="width:40%;height:20px"></span><span class="skel" style="width:70%;height:14px"></span><span class="skel" style="height:40px"></span></div></section>
    {:else if a && empty}
      <section class="sheet"><div class="empty2">
        {#if firstAt}
          <h3>The first notes appear here at {hhmm(firstAt)} UTC on {dd(firstAt)}.</h3>
          <p class="muted">{#if checkHour !== null && firstCheck}The first daily check follows at {hourUTC(checkHour)} UTC on {dd(firstCheck)}.{:else}The first daily check follows the day after.{/if} You can look up any coin now.</p>
        {:else}
          <h3>Each note, daily check and result appears here as it happens.</h3>
          <p class="muted">You can look up any coin now.</p>
        {/if}
        <div class="row"><a class="btn" href="/">Look up a coin</a></div>
      </div></section>
    {:else if a}
      <div class="filt">
        <span class="seg" role="group" aria-label="Which steps">
          {#each ACTIVITY_FILTERS as [k, l] (k)}<button aria-pressed={f === k} onclick={() => choose(k)}>{l} ({a.counts[k] ?? 0})</button>{/each}
        </span>
        <span class="cnt">Times are UTC</span>
      </div>

      <section class="sheet" aria-label="What Mandate did">
        <div class="bar"><span>What Mandate did <Help label="What Mandate did" /></span></div>
        {#if !list.length}
          <div class="empty2"><h3>Nothing under "{label(f)}" yet.</h3>
            <p class="muted">{f === 'results' && a.steps.find((s) => s.kind === 'notes') ? `Each call is checked 7 days after its note.` : 'Mandate has not done this yet.'}</p>
            <button class="btn alt" onclick={() => choose('all')}>Show all {a.counts.all ?? 0} steps</button>
          </div>
        {:else}
          {#each groups as g (g.day)}
            <div class="day">{g.day}</div>
            {#each g.steps as s (s.id)}
              <div class="ev">
                <span class="t">{hhmm(s.at)}</span>
                <span class="g {s.tone ?? ''}"><Icon name={s.glyph} /></span>
                <span class="w">
                  <b>{s.lead}</b>{s.rest}
                  {#if s.signature || s.quiet}<small>{#if s.signature}Fingerprint on Solana: <a class="fp" href={explorerTx(s.signature)} target="_blank" rel="noopener noreferrer">{short(s.signature)}</a>{#if s.quiet} · {/if}{/if}{s.quiet ?? ''}</small>{/if}
                </span>
                {#if s.link}<a class="a link" href={s.link.href}>{s.link.label}</a>{/if}
              </div>
            {/each}
          {/each}
          {#if list.length > shown}<div class="more2"><button class="btn alt sm" onclick={() => (shown += 60)}>Show 60 more</button><span>{list.length - shown} more steps</span></div>{/if}
        {/if}
      </section>

      <section class="sheet team" aria-label="For a team's Squads">
        <p><b>For a team's Squads,</b> <span class="muted">the team's own pages list each problem the agent looked into and each fix it proposed in Squads, with who signed.</span></p>
        <a class="btn alt" href="/check">Check a Squads</a>
      </section>
      <p class="faint" style="font-size:13px;margin-top:var(--s4)">Times are UTC · {a.data_by}</p>
    {/if}
  </Screen>
</PublicFrame>

<style>
  /* S22, from the prototype's activity.html */
  .sk { display: grid; gap: 10px; padding: 18px; }
  .filt { display: flex; gap: 12px; align-items: center; flex-wrap: wrap; margin: 0 0 var(--s3); }
  .filt .seg button { min-height: 36px; }
  .filt .cnt { font-size: 13px; color: var(--ink-faint); }
  .bar { display: flex; justify-content: space-between; gap: 8px 16px; padding: 12px 18px; font-weight: 600; border-bottom: 1px solid var(--rule); }
  .bar span { display: inline-flex; align-items: center; gap: 6px; }
  .day { font-size: 12px; font-weight: 600; color: var(--ink-soft); padding: 10px 18px; background: var(--stock); border-top: 1px solid var(--rule); }
  .bar + .day { border-top: 0; }
  .ev { display: grid; grid-template-columns: 52px 24px minmax(0, 1fr) auto; gap: 4px 12px; align-items: start; padding: 12px 18px; border-top: 1px solid var(--rule); font-size: 14px; line-height: 1.5; }
  .ev .t { color: var(--ink-faint); font-size: 13px; padding-top: 1px; font-variant-numeric: tabular-nums; }
  .ev .g { color: var(--ink-soft); padding-top: 2px; }
  .ev .g :global(svg) { width: 16px; height: 16px; }
  .ev .g.broken { color: var(--stamp); }
  .ev .w b { font-weight: 600; }
  .ev .w small { display: block; font-size: 12px; color: var(--ink-faint); margin-top: 3px; }
  .ev .w .fp { font-family: var(--f-machine); color: var(--accent-ink); }
  .ev .a { white-space: nowrap; font-size: 13px; padding-top: 1px; }
  .more2 { padding: 12px 18px; border-top: 1px solid var(--rule); display: flex; gap: 12px; align-items: center; font-size: 14px; color: var(--ink-soft); }
  .team { margin-top: var(--s5); display: flex; gap: 16px; align-items: center; justify-content: space-between; flex-wrap: wrap; padding: 14px 18px; }
  .team p { margin: 0; flex: 1 1 320px; }
  .team b { display: inline-flex; align-items: center; gap: 6px; }
  .empty2 { padding: 28px 18px; display: grid; gap: 8px; justify-items: start; }
  .empty2 h3 { font: 550 20px/1.3 var(--f-hand); margin: 0; }
  .empty2 .row { display: flex; gap: 10px; flex-wrap: wrap; }
  @media (max-width: 1023px) {
    .ev { grid-template-columns: 24px minmax(0, 1fr); padding: 12px 14px; }
    .ev .t { grid-column: 2; grid-row: 1; }
    .ev .g { grid-row: 1 / 3; grid-column: 1; }
    .ev .w, .ev .a { grid-column: 2; }
    .day { padding: 8px 14px; }
    .filt .seg { max-width: 100%; overflow-x: auto; }
    .filt .seg button { flex: none; padding: 0 8px; font-size: 13px; white-space: nowrap; }
  }
</style>
