<!-- One change that Mandate suggested for a kept team. It shows the change, the reason, the exact values and the steps in Squads.
     The reason gives the rule and the number from Solana. A link opens the team in Squads.
     Mandate builds no transaction and signs nothing. A member proposes the change in Squads from their own wallet.
     A member can dismiss an open suggestion. -->
<script lang="ts">
  import { page } from '$app/state';
  import { ApiError } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { short } from '$lib/format';
  import { ddt } from '$lib/desk';
  import { FIXED, dismissSuggestion, getSuggestion, teamAt, teamTitle, withdrawn, type Suggestion, type TeamAt } from '$lib/squads/team';
  import Icon from '$lib/kit/Icon.svelte';
  import Foot from '$lib/kit/Foot.svelte';
  import MembersOnly from '$lib/squads/MembersOnly.svelte';

  const address = $derived((page.params.address ?? '').trim());
  const id = $derived(page.params.id ?? '');
  const back = $derived(`/check/${encodeURIComponent(address)}`);

  let team = $state<TeamAt | null | undefined>(undefined);
  let s = $state<Suggestion | null>(null);
  let err = $state('');
  let said = $state('');
  let busy = $state(false);
  let copied = $state(-1);
  $effect(() => {
    const a = address, n = id;
    void app.wallet;
    void app.me?.teams?.length;
    team = undefined;
    s = null;
    err = '';
    said = '';
    teamAt(a).then(async (t) => {
      if (a !== address || n !== id) return;
      team = t;
      if (!t) return;
      try {
        s = /^\d+$/.test(n) ? await getSuggestion(t.id, n) : null;
        if (!s) err = 'This team has no suggestion with this number.';
      } catch (e) {
        err = e instanceof ApiError && e.status === 404 ? 'This team has no suggestion with this number.' : e instanceof ApiError && e.sentence ? e.sentence : 'Mandate could not open this suggestion just now. Try again in a minute.';
      }
    }, () => a === address && (team = null));
  });

  // A reading and an after that are figures ("1 of 3", "2 of 3"), not sentences, print as Now → After.
  const sentence = (x: string | undefined) => !!x && /[.!?]$/.test(x.trim());
  // Use the core's short figures (why.now, why.target) when it sends them. Else use a reading and an after that are figures.
  const fig = $derived.by<{ now: string; target: string | null } | null>(() => {
    if (!s) return null;
    if (s.why.now) return { now: s.why.now, target: s.why.target ?? null };
    if (s.why.reading && s.why.after && !sentence(s.why.reading) && !sentence(s.why.after)) return { now: s.why.reading, target: s.why.after };
    return null;
  });
  const figures = $derived(!!fig);
  // A reading that the Why paragraph already says does not print a second time.
  const repeats = $derived(!!s && [s.why.reading, s.why.after].filter(Boolean).every((x) => s!.why.sentence.includes(x!.trim().replace(/\.$/, ''))));
  async function copy(i: number, text: string) {
    await navigator.clipboard?.writeText(text).catch(() => {});
    copied = i;
    setTimeout(() => copied === i && (copied = -1), 2000);
  }
  async function dismiss() {
    if (!team || !s || busy) return;
    busy = true;
    said = '';
    try {
      s = await dismissSuggestion(team.id, s.id);
    } catch (e) {
      said = e instanceof ApiError && e.sentence ? e.sentence : 'Mandate could not dismiss it just now. Try again in a minute.';
    } finally {
      busy = false;
    }
  }
</script>

<svelte:head><title>{s ? s.title : 'A suggestion'} · Mandate</title><meta name="robots" content="noindex, nofollow" /></svelte:head>

{#if team === undefined || (team && !s && !err)}
  <p class="wait">Opening the suggestion…</p>
{:else if team === null}
  <MembersOnly {address} place="suggestions" />
{:else if !s}
  <header class="ph"><p class="eyebrow"><a href={`${back}/suggestions`}>Suggestions</a> · {teamTitle(team)}</p><h1 class="h1">{err}</h1><p class="lede">Nothing was changed.</p><p class="acts"><a class="btn go" href={`${back}/suggestions`}>Every suggestion</a></p></header>
  <Foot />
{:else}
  <header class="ph">
    <p class="eyebrow"><a href={`${back}/suggestions`}>Suggestions</a> · Suggestion {s.id} · suggested by Mandate {ddt(s.created_at)}</p>
    <h1 class="h1">{s.title.replace(/\.?$/, '.')}</h1>
    {#if figures}
      <p class="na"><span><small>Now</small><b>{fig?.now}</b></span>{#if fig?.target}<Icon name="right" /><span><small>After</small><b>{fig.target}</b></span>{/if}</p>
    {:else if s.why.reading && !repeats}
      <p class="lede">{s.why.reading}{s.why.after ? ` ${s.why.after}` : ''}</p>
    {/if}
    <p class="lede">{s.state === 'open' ? 'Mandate suggests it. A member proposes it in Squads from their own wallet; then your signers approve it.' : s.state_words}</p>
  </header>

  <div class="fcols">
    <div>
      <section class="sec lead">
        <header><h2 class="h2">What to enter in Squads</h2><span class="by">Copy each value as it is</span></header>
        <dl class="vals">
          {#each s.values as v, i (i)}
            <dt>{v.label}</dt>
            <dd><b class:mono={v.value.length > 30 && !/\s/.test(v.value)}>{v.value}</b>{#if v.copy}<button class="btn sm" onclick={() => copy(i, v.copy)}>{copied === i ? 'Copied' : 'Copy'}</button>{/if}</dd>
          {/each}
        </dl>
      </section>

      <section class="sec">
        <header><h2 class="h2">{s.why.investigation ? 'The rule' : 'Why'}</h2>{#if s.why.rule_number != null}<a class="more" href={`${back}/rules?r=${s.why.rule_number}`}>Open the rule</a>{/if}</header>
        <p class="prose para">{s.why.sentence}</p>
      </section>

      {#if s.why.investigation}
        {@const iv = s.why.investigation}
        <section class="sec">
          <header><h2 class="h2">{iv.heading}</h2><span class="by">{iv.at_words}</span></header>
          <p class="prose para">{iv.text}</p>
          {#if iv.sources.length}<ul class="srcs">{#each iv.sources as x, i (i)}<li>{x.words}</li>{/each}</ul>{/if}
        </section>
      {/if}

      <section class="sec">
        <header><h2 class="h2">The steps in Squads</h2><span class="by">From a member's own wallet</span></header>
        <ol class="steps">{#each s.steps as x, i (i)}<li>{x}</li>{/each}</ol>
      </section>

      <section class="sec">
        <header><h2 class="h2">If nobody proposes it</h2></header>
        <p class="prose para">Nothing moves. Mandate holds no key: it cannot propose, sign or send anything. Every step is signed by your team, in their own wallets.</p>
      </section>
    </div>

    <aside class="side" aria-label="Where it stands">
      <h2>{s.state === 'open' ? 'Not in Squads yet' : s.state === 'done' ? 'Done' : withdrawn(s) ? 'Withdrawn' : 'Dismissed'}</h2>
      <p class="n">{s.state === 'open' ? 'A member proposes it' : s.state === 'done' ? 'Solana shows the change' : withdrawn(s) ? 'Mandate suggests no change' : 'Dismissed by a member'}</p>
      {#if s.state !== 'open'}<p class="muted st">{s.state_words}</p>{/if}
      <a class="btn" class:go={s.state === 'open'} href={s.squads_url} target="_blank" rel="noopener noreferrer">Open this team in Squads<Icon name="out" /></a>
      {#if s.state === 'open'}
        <p class="note">Any member can propose it in Squads with the values on this page. Nothing moves until your signers approve it there.</p>
        <button class="btn" disabled={busy} onclick={dismiss}>{busy ? 'Dismissing…' : 'Dismiss this suggestion'}</button>
        {#if said}<p class="err" role="alert">{said}</p>{/if}
      {/if}
      <p class="fixed-line fl">{s.line || FIXED}</p>
    </aside>
  </div>
  <Foot />
{/if}

<style>
  .ph .lede + .lede { margin-top: 10px; }
  .na { display: flex; gap: 18px; align-items: center; flex-wrap: wrap; margin: 16px 0 6px; }
  .na span { display: flex; flex-direction: column; }
  .na small { font-size: 12px; letter-spacing: 0.08em; text-transform: uppercase; color: var(--ink-3); }
  .na b { font: 500 28px/1.15 var(--serif); }
  .na > :global(.ic) { width: 22px; height: 22px; color: var(--ink-3); }
  .acts { margin-top: 22px; display: flex; gap: 8px; flex-wrap: wrap; }
  .fcols { display: grid; grid-template-columns: minmax(0, 1fr) 380px; gap: 56px; align-items: start; margin-top: 8px; }
  .fcols > div { min-width: 0; }
  .sec.lead { margin-top: 20px; }
  .para { padding: 16px 0 4px; font-size: 17px; }
  .more { display: inline-flex; gap: 6px; align-items: center; white-space: nowrap; }
  .vals { display: grid; grid-template-columns: 170px minmax(0, 1fr); margin: 0; }
  .vals dt, .vals dd { padding: 14px 0; border-bottom: 1px solid var(--rule); margin: 0; }
  .vals dt { color: var(--ink-3); font-size: 14px; }
  .vals dd { display: flex; gap: 12px; align-items: center; justify-content: space-between; min-width: 0; }
  .vals dd b { font: 500 19px/1.35 var(--serif); overflow-wrap: anywhere; min-width: 0; }
  .vals dd b.mono { font: 500 14px/1.4 var(--mono); }
  .steps { margin: 0; padding: 12px 0 4px 22px; font: 400 17px/1.5 var(--serif); }
  .steps li { padding: 6px 0; }
  .srcs { margin: 4px 0 0; padding: 0 0 0 18px; color: var(--ink-2); font-size: 14px; }
  .srcs li { padding: 2px 0; }
  .side { border: 1.5px solid var(--ink); border-radius: var(--r-lg); background: var(--sheet); padding: 22px 24px; position: sticky; top: 84px; display: flex; flex-direction: column; gap: 12px; }
  .side h2 { font: 600 12px var(--sans); letter-spacing: 0.08em; text-transform: uppercase; color: var(--ink-3); margin: 0; }
  .side .n { font: 500 28px/1.15 var(--serif); margin: 0; }
  .side .st { margin: 0; font-size: 14.5px; }
  .side .btn { width: 100%; justify-content: center; }
  .side .note { margin: 0; }
  .side .fl { margin: 4px 0 0; }
  @media (max-width: 1000px) {
    .fcols { grid-template-columns: 1fr; gap: 28px; }
    .side { position: static; order: -1; }
  }
  @media (max-width: 860px) {
    .vals { grid-template-columns: 1fr; }
    .vals dt { border-bottom: 0; padding-bottom: 0; }
    .vals dd { flex-wrap: wrap; }
  }
</style>
