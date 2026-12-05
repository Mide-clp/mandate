<!--
  TradingForm: the paper trader's rules (Settings plan, part 2) and its halt. Halt stops new trades at once with Undo;
  lifting it asks first. Each rule is a number in plain words; saving makes a new rules version, kept in paper mode.
  Paper versus live is deliberately not here: real money needs its own, separately confirmed step.
  Props: trading (TradingBody).
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import Toggle from '../controls/Toggle.svelte';
  import { useSettingsWrite } from '../write';
  import { putTrading, type TradingBody } from '#lib/api/settings';

  let { trading }: { trading: TradingBody } = $props();
  const w = useSettingsWrite();
  const FIELDS: [string, string, string][] = [
    ['max_position_sol', 'Largest position', 'SOL'], ['min_position_sol', 'Smallest position', 'SOL'], ['max_exposure_sol', 'Most in the market at once', 'SOL'],
    ['daily_loss_sol', 'Most to lose in a day', 'SOL'], ['max_open_positions', 'Most open positions', 'positions'], ['min_score', 'Least score to buy', 'of 100'],
    ['min_confidence', 'Least confidence to buy', '0 to 1'], ['max_price_impact_pct', 'Price impact before halving the size', '%'],
    ['hard_price_impact_pct', 'Price impact that blocks a buy', '%'], ['slippage_bps', 'Slippage allowed', 'basis points'], ['wallet_reserve_sol', 'SOL always kept in reserve', 'SOL'],
    ['max_report_age_hours', 'Oldest report to act on', 'hours'],
  ];
  const params = $derived(trading.policy.params as Record<string, unknown>);
  let draft = $state<Record<string, string>>({});
  const cur = (k: string) => draft[k] ?? String(params[k] ?? '');
  const dirty = $derived(Object.keys(draft).some((k) => draft[k] !== String(params[k] ?? '')));
  let error = $state('');
  let busy = $state(false);
  let liftOpen = $state(false);
  const nonce = $props.id();

  async function setHalt(on: boolean) {
    error = '';
    if (!on) { liftOpen = true; return; }
    const r = await w.run(() => putTrading({ halt: true, reason: 'halted in Settings' }), 'Trading is halted: no new paper trades start.', 'Undone. Trading runs again.');
    if (!r.ok) error = r.error;
  }
  async function lift() {
    const r = await w.run(() => putTrading({ halt: false }), 'Trading runs again under its rules.', 'Undone. Trading is halted again.');
    if (!r.ok) { error = r.error; throw new Error(r.error); }
  }
  async function save() {
    error = '';
    const next: Record<string, number> = {};
    for (const [k, label] of FIELDS) {
      if (!(k in draft)) continue;
      const t = draft[k].trim();
      if (!/^\d+(\.\d+)?$/.test(t)) { error = `${label} must be a number.`; return; }
      next[k] = Number(t);
    }
    busy = true;
    const r = await w.run(() => putTrading({ params: next }), 'Trading rules saved as a new version, in paper mode.', 'Undone. The previous rules are back.');
    busy = false;
    if (r.ok) draft = {}; else error = r.error;
  }
</script>

<div class="trade" data-component="TradingForm">
  <div class="top">
    <Toggle label="Halt trading" checked={trading.halt} words={['Halted', 'Running']} onchange={setHalt} />
    <span class="t-caption muted">Rules {trading.policy.version}, {trading.policy.mode === 'live' ? 'live' : 'paper'} mode. {trading.mode_note}</span>
  </div>
  <div class="grid">
    {#each FIELDS as [k, label, unit] (k)}
      <label class="f" for={`${nonce}-${k}`}>
        <span class="t-secondary">{label}</span>
        <span class="inrow"><input id={`${nonce}-${k}`} class="in t-data" inputmode="decimal" value={cur(k)} oninput={(e) => (draft[k] = e.currentTarget.value)} /><span class="t-caption muted">{unit}</span></span>
      </label>
    {/each}
  </div>
  {#if error}<p class="t-caption err" role="alert">{error}</p>{/if}
  <div class="acts">
    <Button pending={busy} pendingLabel="Saving..." unavailable={dirty ? undefined : 'Change a rule to save it.'} onclick={save}>Save the rules</Button>
    {#if dirty}<Button variant="link" onclick={() => (draft = {})}>Discard</Button>{/if}
  </div>
</div>

<ConfirmDialog bind:open={liftOpen} key="trading-lift" kind="TRADING" title="Let paper trading run again?"
  body="New paper trades can start from the next scored report that passes the rules. No real money moves." confirm="Let it run" variant="primary" pendingLabel="Starting..." onconfirm={lift} />

<style>
  .trade { display: grid; gap: var(--size-4); padding-top: var(--size-3); }
  .top, .acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3); }
  .muted { color: var(--fg-muted); }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: var(--size-3) var(--size-5); }
  .f { display: grid; gap: var(--size-1); min-width: 0; }
  .inrow { display: flex; align-items: center; gap: var(--size-2); }
  .in { height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; width: 100%; max-width: 140px; min-width: 0; }
  .in:focus-visible { outline: 2px solid var(--ring); outline-offset: 1px; }
  @media (width < 1024px) { .in { height: var(--row-touch); } }
  .err { margin: 0; color: var(--fg-danger); }
</style>
