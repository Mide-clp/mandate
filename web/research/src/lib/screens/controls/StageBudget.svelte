<!--
  StageBudget: one stage's daily AI budget in its Controls row (migration 0033; the operator: "in the same control let's
  have budget for each level"). A small meter of today's spend against the budget, the core's own words beside it
  ("$0.01 of $0.10 today"), and Change, which edits the amount in place: a dollar field with Save and Cancel, then the
  designed confirm naming the old and new amount (and a warning when the stage budgets would add up to more than the
  daily cap, which wins). Signed out, Change asks for the sign-in first. A stage with no AI says "No AI, no cost".
  At its budget the meter is full in the info tone; while a budget holds one of its kinds without being reached (a
  deep dive needs more than is left) the core's sentence sits under the meter. While every AI service the stage's jobs
  may use is at its own cap or off, the core's line says so under the meter, in the warning tone ("Waiting: $0.69 left,
  but DeepSeek's own $2.00 daily cap is reached and Anthropic is off. ..."). While it runs on another service than its
  step's first because that one is at its cap or off, the core's move sits there in the info tone ("DeepSeek reached its
  cap; deep dives now run on Gemini 3.8 Flash.").
  Props: view (StageView), daily and sum (the daily cap and the stage budgets added up, for the warning).
  Hooks: [data-component="StageBudget"][data-budget-stage][data-at-budget], [data-act="budget-edit"], [data-budget-input].
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import Button from '#lib/components/Button.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import { session } from '#lib/api/session.svelte';
  import { money, type StageView } from './api';
  import { parseUsd, useBudgetWrite } from './budget';

  let { view, daily, sum }: { view: StageView; daily?: number; sum?: number } = $props();
  const write = useBudgetWrite();
  const uid = $props.id();

  let editing = $state(false);
  let text = $state('');
  let error = $state('');
  let open = $state(false);

  const budget = $derived(view.budget_usd ?? null);
  const spent = $derived(view.spent_usd ?? 0);
  const fill = $derived(budget && budget > 0 ? Math.min(1, spent / budget) : budget === 0 ? 1 : 0);
  const next = $derived(parseUsd(text));
  const nextSum = $derived(sum !== undefined && next !== null ? sum - (budget ?? 0) + next : undefined);
  const over = $derived(daily !== undefined && nextSum !== undefined && nextSum > daily + 1e-9);
  const body = $derived(
    `${view.edit ?? ''}${over ? ` The stage budgets would add up to ${money(nextSum)}, more than the daily cap of ${money(daily)}: the daily cap wins.` : ''}${next === 0 ? ` At $0.00 ${view.label} spends nothing more today.` : ''}`.trim(),
  );

  async function start() {
    if (session.known && !session.signedIn && !(await session.requestSignIn())) return;
    text = budget !== null ? budget.toFixed(2) : '';
    error = '';
    editing = true;
  }
  /** The field takes the focus with its amount selected when it opens. */
  const focusOnOpen = (el: HTMLInputElement) => { el.focus(); el.select(); };
  function cancel() {
    editing = false;
    error = '';
  }
  function ask() {
    if (next === null) { error = 'A dollar amount, like 0.20, with up to three decimals.'; return; }
    if (next > 10000) { error = 'A stage can be given at most $10,000 a day.'; return; }
    if (budget !== null && Math.abs(next - budget) < 1e-9) { cancel(); return; }
    error = '';
    open = true;
  }
  async function save() {
    if (next === null) throw new Error(error);
    const a = await write.mutateAsync({ key: view.key, usd: next });
    editing = false;
    toast(a.changed ? `${view.label}: ${money(next)} a day.${a.budget.warning ? ' The stage budgets now add up to more than the daily cap.' : ''}` : `${view.label} was already ${money(next)} a day.`);
  }
  function onkey(e: KeyboardEvent) {
    if (e.key === 'Enter') { e.preventDefault(); ask(); }
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); cancel(); }
  }
</script>

<div class="sb" data-component="StageBudget" data-budget-stage={view.key} data-at-budget={view.at_budget ? 'true' : 'false'}>
  {#if !view.ai}
    <p class="t-secondary noai">No AI, no cost</p>
  {:else if editing}
    <div class="edit">
      <label class="t-secondary field" for={`${uid}-usd`}>Daily budget</label>
      <span class="in-wrap">
        <span class="t-data cur" aria-hidden="true">$</span>
        <input id={`${uid}-usd`} {@attach focusOnOpen} class="in t-data" inputmode="decimal" autocomplete="off" bind:value={text} onkeydown={onkey}
          aria-invalid={error ? 'true' : undefined} aria-describedby={error ? `${uid}-err` : undefined} data-budget-input={view.key} />
      </span>
      <span class="t-secondary per">a day</span>
      <span class="acts">
        <Button size="sm" variant="primary" onclick={ask} data-act="budget-save">Save</Button>
        <Button size="sm" variant="ghost" onclick={cancel} data-act="budget-cancel">Cancel</Button>
      </span>
    </div>
    {#if error}<p class="t-caption err" id={`${uid}-err`} role="alert">{error}</p>{/if}
  {:else}
    <div class="line">
      <span class="meter" aria-hidden="true"><i style:width={`${fill * 100}%`}></i></span>
      <span class="t-secondary fig" data-spent>{view.spent ?? `${money(spent)} today`}</span>
      <Button size="sm" variant="link" onclick={start} data-act="budget-edit" aria-label={`Change ${view.label}'s daily budget`}>Change</Button>
    </div>
    {#if view.waiting && !view.at_budget}<p class="t-secondary wait">{view.waiting}</p>{/if}
    {#if view.service && !view.paused}<p class="t-secondary svc" data-service-wait>{view.service.waiting}</p>{/if}
    {#if view.moved && !view.service && !view.paused}<p class="t-secondary moved" data-service-moved={view.moved.to}>{view.moved.sentence}</p>{/if}
  {/if}
</div>

{#if view.ai}
  <ConfirmDialog bind:open key={`budget-${view.key}`} kind="BUDGET" title={`Set ${view.label} to ${money(next)} a day?`} {body}
    rows={[{ label: `${view.label}, a day`, value: `${budget === null ? 'no budget of its own' : money(budget)} to ${money(next)}` }]}
    backOut={budget === null ? 'Keep as it is' : `Keep ${money(budget)}`} confirm={`Set ${money(next)} a day`} variant="primary" pendingLabel="Saving..." onconfirm={save} />
{/if}

<style>
  .sb { display: grid; gap: var(--size-1); margin-top: var(--size-1); min-width: 0; }
  .sb p { margin: 0; }
  .noai { color: var(--fg-muted); }
  .line { display: flex; flex-wrap: wrap; align-items: center; column-gap: var(--size-3); row-gap: var(--size-1); min-width: 0; }
  .meter { position: relative; flex: none; width: 72px; height: 4px; border-radius: var(--radius-pill); background: var(--border-subtle); overflow: hidden; }
  .meter i { position: absolute; inset: 0 auto 0 0; border-radius: inherit; background: var(--fg); }
  .sb[data-at-budget="true"] .meter i { background: var(--fg-info); }
  .fig { color: var(--fg-muted); font-variant-numeric: tabular-nums; }
  .sb[data-at-budget="true"] .fig { color: var(--fg); }
  .wait { color: var(--fg-info); text-wrap: pretty; }
  .svc { color: var(--fg-warning-strong); text-wrap: pretty; }
  .moved { color: var(--fg-info); text-wrap: pretty; }
  .edit { display: flex; flex-wrap: wrap; align-items: center; column-gap: var(--size-2); row-gap: var(--size-2); }
  .field, .per { color: var(--fg-muted); }
  .in-wrap { display: inline-flex; align-items: center; height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); }
  .in-wrap:focus-within { outline: 2px solid var(--ring); outline-offset: 1px; }
  .cur { color: var(--fg-muted); margin-inline-end: 2px; }
  .in { width: 7ch; border: 0; padding: 0; background: none; color: var(--fg); font: inherit; outline: none; }
  .acts { display: inline-flex; align-items: center; gap: var(--size-1); }
  .err { color: var(--fg-danger); }
  @media (width < 1024px) { .in-wrap { height: var(--row-touch); } }
</style>
