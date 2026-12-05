<!--
  LeadSwitch: the lead's own on and off switch, its daily cost against its budget, and when it reads the day
  (core/internal/lead; migration 0060 ships it off). The operator decides spending, so turning it on opens a confirm
  that states the daily cost first ("up to $0.15 a day"); the core refuses a switch sent without that figure. Turning
  it off needs no confirm and stops its next reading; chains you already accepted keep their place and wait. Read the
  day now asks for one reading at once (the same budget, the same cap of chains a day).
  Props: header (GET /api/lead; undefined while loading), switching, running, onswitch (on, the cost confirmed),
  onrun.
  Hooks: [data-component="LeadSwitch"][data-on], [data-lead-cost], [data-lead-verb="on"|"off"|"run"], [data-lead-last].
-->
<script lang="ts">
  import Button from '../Button.svelte';
  import ConfirmDialog from '../ConfirmDialog.svelte';
  import Skeleton from '../Skeleton.svelte';
  import { usd, type Header } from '#lib/screens/lead/api';

  let { header, switching = false, running = false, onswitch, onrun }: {
    header: Header | undefined; switching?: boolean; running?: boolean;
    onswitch?: (on: boolean, cost?: number) => Promise<unknown>; onrun?: () => void;
  } = $props();

  let ask = $state(false);
  const c = $derived(header?.config);
  const on = $derived(!!c?.enabled);
  const last = $derived.by(() => {
    const r = header?.last_run;
    if (!r) return 'It has not read the day yet.';
    const cost = r.cost_usd === null ? 'no AI call' : usd(r.cost_usd);
    return `Last read ${r.day}: ${r.status === 'planning' ? 'reading now' : `${r.chains} ${r.chains === 1 ? 'chain' : 'chains'}${r.refused ? `, ${r.refused} refused in code` : ''}`}, ${cost}.`;
  });
</script>

<section class="sw" data-component="LeadSwitch" data-on={on ? 'true' : 'false'} aria-labelledby="lead-sw-h">
  <h3 class="t-label h" id="lead-sw-h">The lead</h3>
  {#if !header || !c}
    <Skeleton lines={3} />
  {:else}
    <p class="state"><span class="dot" aria-hidden="true"></span>{on ? 'On: it reads the day and proposes' : 'Off: it reads nothing and proposes nothing'}</p>
    <dl class="figs">
      <div><dt class="t-caption">Its AI today</dt><dd class="t-data" data-lead-cost>{usd(c.spent_usd)} of {usd(c.budget_usd)}</dd></div>
      <div><dt class="t-caption">Reads the day</dt><dd class="t-data">{header.next_run}</dd></div>
      <div><dt class="t-caption">Chains today</dt><dd class="t-data">{header.chains_today} of {c.max_chains}</dd></div>
      <div><dt class="t-caption">Expire after</dt><dd class="t-data">{c.expiry_hours} hours</dd></div>
    </dl>
    <p class="t-secondary last" data-lead-last>{last}</p>
    <p class="t-caption note">One AI call a day on the reasoning model, paid from the Lead budget. What it proposes is paid from the other budgets, and only after you accept.</p>
    <span class="verbs">
      {#if on}
        <Button size="sm" variant="neutral" glyph="pause" data-lead-verb="off" pending={switching} pendingLabel="Switching off..." onclick={() => { void onswitch?.(false); }}>Turn off</Button>
        <Button size="sm" variant="ghost" glyph="play" data-lead-verb="run" pending={running} pendingLabel="Reading..." unavailable={header.halted ? 'Everything is stopped or paused.' : undefined} onclick={() => onrun?.()}>Read the day now</Button>
      {:else}
        <Button size="sm" variant="primary" glyph="play" data-lead-verb="on" pending={switching} pendingLabel="Switching on..." onclick={() => (ask = true)}>Turn on</Button>
      {/if}
    </span>
  {/if}
</section>

{#if c}
  <ConfirmDialog bind:open={ask} key="lead-on" kind="TURN ON THE LEAD" title={`Turn on the lead for up to ${usd(c.budget_usd)} a day?`}
    body={`It reads the day at ${header?.next_run ?? 'its time'} and makes one AI call, paid from the Lead budget: up to ${usd(c.budget_usd)} a day, about ${usd(c.budget_usd * 30)} a month at most. It proposes at most ${c.max_chains} chains a day and runs nothing until you accept; accepted steps pay from their own budgets.`}
    rows={[{ label: 'Daily cost', value: `up to ${usd(c.budget_usd)}` }, { label: 'Spent today', value: usd(c.spent_usd) }, { label: 'Chains a day', value: `at most ${c.max_chains}` }, { label: 'Proposals expire', value: `after ${c.expiry_hours} hours` }]}
    backOut="Keep it off" confirm={`Turn on for up to ${usd(c.budget_usd)} a day`} variant="primary" pendingLabel="Switching on..."
    onconfirm={() => onswitch?.(true, c.budget_usd) ?? Promise.resolve()} />
{/if}

<style>
  .sw { display: grid; gap: var(--size-3); padding: var(--size-4); border: 1px solid var(--fg); border-radius: var(--radius-md); background: var(--bg-app); }
  .h { margin: 0; }
  .state { display: flex; align-items: center; gap: var(--size-2); margin: 0; font-weight: 500; }
  .dot { width: 10px; height: 10px; border-radius: var(--radius-pill); box-shadow: inset 0 0 0 1px var(--fg); }
  .sw[data-on="true"] .dot { background: var(--fg); }
  .figs { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--size-2) var(--size-4); margin: 0; }
  .figs div { display: grid; gap: 1px; }
  .figs dt { color: var(--fg-muted); }
  .figs dd { margin: 0; }
  .last, .note { margin: 0; }
  .note { color: var(--fg-muted); }
  .verbs { display: flex; flex-wrap: wrap; gap: var(--size-2); }
</style>
