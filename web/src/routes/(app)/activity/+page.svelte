<!-- Activity: one sentence for each event, by day, on the coins of the wallet in view.
     With no wallet, it asks for one. There is no feed of coins that the person did not bring. -->
<script lang="ts">
  import WhoseLine from '$lib/kit/WhoseLine.svelte';
  import { ApiError } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { view } from '$lib/state/view.svelte';
  import { hhmm } from '$lib/format';
  import { dd } from '$lib/desk';
  import { getActivity, type ActivityOut, type ActivityStep } from '$lib/activity';
  import Icon from '$lib/kit/Icon.svelte';
  import Mark from '$lib/kit/Mark.svelte';
  import Lookup from '$lib/kit/Lookup.svelte';
  import Foot from '$lib/kit/Foot.svelte';
  import type { IconName } from '$lib/kit/icons';

  let d = $state<ActivityOut | null>(null);
  let err = $state('');
  let f = $state('all');
  $effect(() => {
    const a = view.address;
    d = null;
    err = '';
    if (!a) return;
    getActivity(a).then((x) => view.address === a && (d = x), (e) => (err = e instanceof ApiError && e.sentence ? e.sentence : 'Try again in a minute.'));
  });

  const FILTERS: [string, string, (s: ActivityStep) => boolean][] = [
    ['all', 'All', () => true],
    ['changes', 'Changes of state', (s) => s.kind === 'checks' || s.kind === 'review'],
    ['notes', 'Notes', (s) => s.kind === 'notes'],
    ['research', 'Deep dives and questions', (s) => s.kind === 'research' || s.kind === 'question'],
    ['results', 'Results', (s) => s.kind === 'results'],
    ['yours', 'What you did', (s) => s.kind === 'yours']
  ];
  // The signed-in person's actions, by glyph: a question, research in depth, or Your list.
  const YOURS: Record<string, [IconName, string]> = { question: ['ask', 'Your question'], research: ['book', 'Your deep dive'], list: ['list', 'Your list'], pattern: ['wallet', 'Your pattern'], sale: ['wallet', 'Your sale'] };
  const HEAD: Record<string, [IconName, string]> = { notes: ['pen', 'Notes written'], checks: ['check', 'Daily check'], review: ['wallet', 'Daily review'], results: ['list', 'Results'], research: ['book', 'Deep dive'], question: ['ask', 'Question'] };
  const cur = $derived(FILTERS.find((x) => x[0] === f) ?? FILTERS[0]);
  const list = $derived(d ? d.steps.filter(cur[2]) : []);
  // The core's empty sentence counts only Mandate's actions. A list with the person's actions is not empty.
  const none = $derived(!!d && d.empty && !d.steps.length);
  const onlyYours = $derived(!!d && d.empty && d.steps.length > 0 && d.steps.every((x) => x.kind === 'yours'));
  // No Mandate actions yet, only the person's. The core's sub says what will also show here.
  const allYours = $derived(!!d && d.steps.length > 0 && d.steps.every((x) => x.kind === 'yours'));
  const days = $derived.by(() => {
    const m = new Map<string, ActivityStep[]>();
    for (const s of list) {
      const k = s.at.slice(0, 10);
      m.set(k, [...(m.get(k) ?? []), s]);
    }
    return [...m.entries()];
  });
  const ago = (day: string, latest: string) => {
    const n = Math.round((Date.parse(latest) - Date.parse(day)) / 86400000);
    return n === 0 ? 'The latest day' : `${n} ${n === 1 ? 'day' : 'days'} earlier`;
  };
  // A line opens its subject. A condition opens on its coin's page.
  const href = (h: string) => h.replace(/^(\/coin\/[^/?#]+)\/conditions\/(\d+)$/, '$1?k=$2').replace(/^(\/coin\/[^/?#]+)\/(facts|calls|conditions)$/, '$1');
</script>

<svelte:head><title>Activity · Mandate</title></svelte:head>
{#if !view.address}
  <header class="ph">
    <p class="eyebrow">Activity</p>
    <h1 class="h1">Activity is what Mandate did on your coins.</h1>
    <p class="lede">Sign in with your wallet, or enter a wallet address. You then see each daily check, each change of state and each result on its coins.</p>
    <div class="alook"><Lookup big /></div>
    <p class="asi"><button class="btn" onclick={() => app.openSignIn()}>Sign in with your wallet</button></p>
  </header>
  <Foot />
{:else if err}
  <WhoseLine before="Activity on the coins in" /><header class="ph"><h1 class="h1">Mandate could not open Activity just now.</h1><p class="lede">{err}</p></header><Foot />
{:else if !d}
  <p class="wait">Opening Activity…</p>
{:else}
  <WhoseLine before="Activity on the coins in" />
  <header class="ph">
    <h1 class="h1">{onlyYours ? `What you did on ${view.mine ? 'your' : 'these'} coins.` : d.empty && !none ? `Activity on ${view.mine ? 'your' : 'these'} coins.` : d.sentence}</h1>
    <p class="lede">{#if onlyYours}Mandate has nothing of its own on these coins yet. What you did is here, newest first.{:else if none || (allYours && d.sub)}{d.sub}{:else}What Mandate did on the coins it researches in {view.mine ? 'your' : 'this'} wallet, one sentence each, newest first.{/if}</p>
    {#if !none}
      <p class="seg" role="group" aria-label="Which activity">{#each FILTERS as [k, label, fn] (k)}{#if (k !== 'research' || d.steps.some(fn)) && (k !== 'yours' || d.counts.yours != null)}<button class="chip" aria-pressed={k === cur[0]} onclick={() => (f = k)}>{label}</button>{/if}{/each}</p>
    {/if}
  </header>
  {#if !none}
    {#each days as [day, steps] (day)}
      <section class="day">
        <h2>{dd(day)}<small>{ago(day, d.steps[0].at.slice(0, 10))}</small></h2>
        <div class="rows">
          {#each steps as s (s.id)}
            {#snippet line()}
              <span class="t">{hhmm(s.at)}</span>
              {#if s.tone === 'broken'}<Mark st="broken" word="A condition broke" />
              {:else}{@const hd = s.kind === 'yours' ? (YOURS[s.glyph] ?? YOURS.list) : (HEAD[s.kind] ?? HEAD.checks)}<span class="mk {s.kind === 'notes' ? 'holds' : 'unknown'}"><Icon name={hd[0]} />{hd[1]}</span>{/if}
              <span class="tx"><b>{s.lead}</b>{':;,.'.includes(s.rest[0] ?? 'x') ? '' : ' '}{s.rest}{#if s.quiet}{' '}<span class="faint">{s.quiet}</span>{/if}</span>
            {/snippet}
            {#if s.link?.href}<a href={href(s.link.href)}>{@render line()}</a>{:else}<div class="li">{@render line()}</div>{/if}
          {/each}
        </div>
      </section>
    {:else}
      <p class="lede nothing">Nothing of this kind yet.</p>
    {/each}
  {/if}
  <Foot />
{/if}

<style>
  .alook { max-width: 640px; margin-top: 24px; }
  .asi { margin-top: 14px; }
  .seg { margin-top: 20px; }
  .nothing { margin-top: 28px; }
  .day { display: grid; grid-template-columns: 150px minmax(0, 1fr); gap: 24px; border-top: 1px solid var(--ink); padding-top: 14px; margin-top: 36px; }
  .day h2 { font: 500 26px/1.1 var(--serif); }
  .day h2 small { display: block; font: 400 13px var(--sans); color: var(--ink-3); margin-top: 6px; }
  .day .rows > a, .day .rows > .li { display: grid; gap: 16px; align-items: baseline; grid-template-columns: 64px 170px 1fr; padding: 14px 0; border-bottom: 1px solid var(--rule); color: var(--ink); text-decoration: none; }
  .day .rows > :first-child { padding-top: 2px; }
  .t { color: var(--ink-3); font-size: 14px; }
  .tx { color: var(--ink-2); }
  .tx b { color: var(--ink); font-weight: 600; }
  @media (max-width: 860px) {
    .day { grid-template-columns: 1fr; gap: 8px; }
    .day .rows > a, .day .rows > .li { grid-template-columns: 56px 1fr; }
    .day .tx { grid-column: 1 / -1; }
  }
</style>
