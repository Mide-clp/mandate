<!--
  BudgetsPanel: every budget beside the daily one (Settings plan section 4). The month's total, the most one AI
  session and one research case may spend, the tier gates in plain words, what happens at the cap, and the warning
  points. Amounts move money, so they save through one rung 2 dialog that names each change; the cap behaviour and
  the warning points save at once with Undo. The month's spend shows as a bar that fills in as it scrolls into view.
  Each stage's own daily budget (migration 0033) is set in Controls beside its switch; this panel lists the same
  numbers from GET /api/controls and links there.
  Props: budgets (Budgets), spend (Spend).
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import { reveal } from '#lib/motion/reveal';
  import { formatUsd } from '#lib/money';
  import Segmented from '../controls/Segmented.svelte';
  import { useSettingsWrite } from '../write';
  import { putBudgets, type Budgets, type BudgetsInput, type Spend } from '#lib/api/settings';
  import { useControls } from '#lib/screens/controls/query';
  import { money as usd } from '#lib/screens/controls/api';

  let { budgets, spend }: { budgets: Budgets; spend: Spend } = $props();
  const w = useSettingsWrite();
  const controls = useControls();
  const stageBudgets = $derived((controls.data?.stages ?? []).filter((s) => s.ai && s.budget_usd !== null && s.budget_usd !== undefined));

  type F = 'monthly' | 'session' | 'bundle' | 'deep' | 'standard';
  let edits = $state<Partial<Record<F, string>>>({});
  const pct = (s: string) => String(Math.round(Number(s) * 100));
  const base = $derived<Record<F, string>>({
    monthly: budgets.monthly_usd ? Number(budgets.monthly_usd).toFixed(2) : '',
    session: Number(budgets.per_session_usd).toFixed(2), bundle: Number(budgets.per_bundle_usd).toFixed(2),
    deep: pct(budgets.tier_deep_share), standard: pct(budgets.tier_standard_share),
  });
  const val = (f: F) => edits[f] ?? base[f];
  const changed = $derived((Object.keys(edits) as F[]).filter((f) => edits[f] !== base[f]));
  let error = $state('');
  let open = $state(false);

  const money = (t: string) => /^\d+(\.\d{1,2})?$/.test(t.trim().replace(/^\$/, ''));
  const LABEL: Record<F, string> = { monthly: 'Monthly budget', session: 'Most per AI session', bundle: 'Most per research case', deep: 'Expensive tier needs', standard: 'Standard tier needs' };
  const words = (f: F, v: string) => (f === 'deep' || f === 'standard' ? `${v}% of today left` : v ? formatUsd(v) : 'no monthly cap');
  const rows = $derived(changed.map((f) => ({ label: LABEL[f], value: `${words(f, base[f])} to ${words(f, val(f))}` })));

  function check(): BudgetsInput | null {
    error = '';
    for (const f of ['session', 'bundle'] as F[]) if (!money(val(f)) || Number(val(f)) <= 0) { error = `${LABEL[f]} must be more than $0, with up to two decimals.`; return null; }
    if (val('monthly') && !money(val('monthly'))) { error = 'The monthly budget is USD with up to two decimals, or empty for none.'; return null; }
    for (const f of ['deep', 'standard'] as F[]) { const n = Number(val(f)); if (!/^\d+$/.test(val(f)) || n < 0 || n > 100) { error = `${LABEL[f]} is a whole percentage from 0 to 100.`; return null; } }
    const b: BudgetsInput = {};
    if (changed.includes('monthly')) { if (val('monthly')) b.monthly_usd = val('monthly').replace(/^\$/, ''); else b.clear_monthly = true; }
    if (changed.includes('session')) b.per_session_usd = val('session').replace(/^\$/, '');
    if (changed.includes('bundle')) b.per_bundle_usd = val('bundle').replace(/^\$/, '');
    if (changed.includes('deep')) b.tier_deep_share = String(Number(val('deep')) / 100);
    if (changed.includes('standard')) b.tier_standard_share = String(Number(val('standard')) / 100);
    return b;
  }
  function ask() { if (check()) open = true; }
  async function confirm() {
    const b = check();
    if (!b) throw new Error(error);
    const r = await w.run(() => putBudgets(b), `Budgets saved: ${rows.map((x) => `${x.label} ${x.value.split(' to ')[1]}`).join('; ')}.`, 'Undone. The budgets are as they were.');
    if (!r.ok) { error = r.error; throw new Error(r.error); }
    edits = {};
  }
  async function setAtCap(v: 'wait' | 'stop') {
    const r = await w.run(() => putBudgets({ at_cap: v }), v === 'stop' ? 'At the cap Mandate now stops everything and tells you.' : 'At the cap new AI work now waits for the budget to reset.');
    if (!r.ok) error = r.error;
  }
  const POINTS = [25, 50, 80, 90, 100];
  async function togglePoint(p: number) {
    const cur = budgets.warn_percents ?? [];
    const next = cur.includes(p) ? cur.filter((x) => x !== p) : [...cur, p].sort((a, b) => a - b);
    const r = await w.run(() => putBudgets({ warn_percents: next }), next.length ? `Warnings at ${next.map((x) => `${x}%`).join(', ')} of the budget.` : 'No budget warnings.');
    if (!r.ok) error = r.error;
  }
  const monthShare = $derived(budgets.monthly_usd && Number(budgets.monthly_usd) > 0 ? Math.min(1, Number(spend.month) / Number(budgets.monthly_usd)) : null);
  const resetWord = $derived(spend.budget_day === 'local' ? `midnight ${spend.time_zone}` : '00:00 UTC');
</script>

<div class="budgets" data-component="BudgetsPanel">
  <div class="month" {@attach reveal(0)}>
    <p class="t-secondary">This month: <span class="t-data">{formatUsd(spend.month)}</span>{budgets.monthly_usd ? ` of ${formatUsd(budgets.monthly_usd)}` : ', no monthly cap'}. Budget days reset at {resetWord}.</p>
    {#if monthShare !== null}
      <div class="bar" role="img" aria-label={`${Math.round(monthShare * 100)}% of the monthly budget used`}><i style:--v={monthShare}></i></div>
    {/if}
  </div>

  {#if controls.data?.budget}
    {@const cb = controls.data.budget}
    <div class="stages" data-stage-budgets>
      <p class="t-secondary">Each stage also has its own daily budget, inside the daily cap of <span class="t-data">{usd(cb.daily_usd)}</span>. Change them in Controls, beside each stage's switch. <a class="u" href="/research/admin/controls">Open Controls</a></p>
      <ul class="t-secondary sl">
        {#each stageBudgets as s (s.key)}
          <li data-stage={s.key}><span>{s.label}</span><span class="t-data">{s.spent}</span></li>
        {/each}
        <li class="sum"><span>Stage budgets together</span><span class="t-data">{usd(cb.sum_usd)} of {usd(cb.daily_usd)}</span></li>
      </ul>
      {#if cb.warning}<p class="t-secondary warn">{cb.warning}</p>{/if}
    </div>
  {/if}

  <div class="grid">
    <label class="f"><span class="t-label">Monthly budget (USD)</span><input class="in t-data" inputmode="decimal" placeholder="No monthly cap" value={val('monthly')} oninput={(e) => (edits.monthly = e.currentTarget.value)} />
      <span class="t-caption muted">AI work waits once the month's spend reaches it.</span></label>
    <label class="f"><span class="t-label">Most per AI session (USD)</span><input class="in t-data" inputmode="decimal" value={val('session')} oninput={(e) => (edits.session = e.currentTarget.value)} />
      <span class="t-caption muted">One AI session stops before it would pass this, and writes its report from what it found. A researcher also stops at its share of the case budget, whichever is lower. Suggested: $0.50 or less (new installs start at $0.50; yours is unchanged until you save).</span></label>
    <label class="f"><span class="t-label">Most per research case (USD)</span><input class="in t-data" inputmode="decimal" value={val('bundle')} oninput={(e) => (edits.bundle = e.currentTarget.value)} />
      <span class="t-caption muted">Shared by the researchers on one coin, by their shares.</span></label>
    <label class="f"><span class="t-label">Expensive tier needs (% of today left)</span><input class="in t-data" inputmode="numeric" value={val('deep')} oninput={(e) => (edits.deep = e.currentTarget.value)} />
      <span class="t-caption muted">Only use the expensive tier while more than this share of today's budget is left; a stage with its own budget counts that budget.</span></label>
    <label class="f"><span class="t-label">Standard tier needs (% of today left)</span><input class="in t-data" inputmode="numeric" value={val('standard')} oninput={(e) => (edits.standard = e.currentTarget.value)} />
      <span class="t-caption muted">Cheap jobs always run while any budget is left.</span></label>
  </div>
  {#if error}<p class="t-caption err" role="alert">{error}</p>{/if}
  <div class="acts">
    <Button unavailable={changed.length ? undefined : 'Change an amount to save it.'} onclick={ask}>Save these budgets</Button>
    {#if changed.length}<Button variant="link" onclick={() => { edits = {}; error = ''; }}>Discard</Button>{/if}
  </div>

  <div class="line">
    <span class="t-label" id="atcap-l">At the cap</span>
    <Segmented label="At the cap" value={budgets.at_cap} options={[{ value: 'wait', label: 'Wait for the reset' }, { value: 'stop', label: 'Stop and tell me' }]} onchange={(v) => setAtCap(v as 'wait' | 'stop')} />
  </div>
  <div class="line">
    <span class="t-label" id="warn-l">Warn me at</span>
    <div class="chips" role="group" aria-labelledby="warn-l">
      {#each POINTS as p (p)}
        <button type="button" class="chip" aria-pressed={(budgets.warn_percents ?? []).includes(p)} onclick={() => togglePoint(p)}>{p}%</button>
      {/each}
    </div>
  </div>
</div>

<ConfirmDialog bind:open key="budgets" kind="BUDGET" title={changed.length === 1 ? `Change ${LABEL[changed[0]].toLowerCase()}?` : `Save ${changed.length} budget changes?`}
  body={`Applies from the next job. Spent today ${formatUsd(spend.today)}, this month ${formatUsd(spend.month)}.`} {rows}
  confirm="Save these budgets" variant="neutral" pendingLabel="Saving..." onconfirm={confirm} />

<style>
  .budgets { display: grid; gap: var(--size-4); padding-top: var(--size-3); }
  .month p { margin: 0; }
  .bar { position: relative; height: 6px; margin-top: var(--size-2); border-radius: var(--radius-pill); background: var(--border-subtle); overflow: hidden; }
  .bar i { position: absolute; inset: 0 auto 0 0; width: 100%; background: var(--fg); transform-origin: left; scale: var(--v) 1; }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: var(--size-4); }
  .f { display: grid; gap: var(--size-1); align-content: start; min-width: 0; }
  .muted { color: var(--fg-muted); }
  .in { height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; width: 100%; max-width: 200px; }
  .in:focus-visible { outline: 2px solid var(--ring); outline-offset: 1px; }
  @media (width < 1024px) { .in { height: var(--row-touch); } }
  .acts, .line { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3); }
  .line { padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); }
  .chips { display: flex; flex-wrap: wrap; gap: var(--size-1); }
  .chip { height: var(--size-8); min-width: 52px; padding: 0 var(--size-3); border: 1px solid var(--border); border-radius: var(--radius-pill); background: var(--bg-app); color: var(--fg-muted); font: inherit; font-size: var(--text-secondary); cursor: pointer; }
  .chip[aria-pressed="true"] { background: var(--fg); border-color: var(--fg); color: var(--bg-app); }
  .chip:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  @media (width < 1024px) { .chip { height: var(--row-touch); } }
  .err { margin: 0; color: var(--fg-danger); }
  .stages { display: grid; gap: var(--size-2); }
  .stages p { margin: 0; text-wrap: pretty; }
  .sl { margin: 0; padding: 0; list-style: none; display: grid; max-width: 420px; }
  .sl li { display: flex; justify-content: space-between; gap: var(--size-4); padding-block: 4px; border-bottom: 1px solid var(--border-subtle); }
  .sl .sum { color: var(--fg); }
  .warn { color: var(--fg-warning); }
  .u { color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; margin-left: var(--size-1); }
  @media (prefers-reduced-motion: no-preference) {
    .month:global([data-reveal="wait"]) .bar i { scale: 0 1; }
    .month:global([data-reveal="in"]) .bar i { animation: settings-fill 900ms 120ms var(--ease-studio) both; }
  }
  @keyframes -global-settings-fill { from { scale: 0 1; } }
</style>
