<!--
  ChangeForm: log a change to the paper book, quantity first (the old book's signature: you say how much you hold,
  the server prices it). For a position on the book: bought more, sold some, or set a new total; for a new one: the
  ticker, its class, how much you hold and, for a new coin, its CoinGecko id. The price is optional: blank means the
  live price at the moment you confirm; a currency's rate is typed the way people say it (1,400 to the dollar) and
  sent as the dollar value of one unit. Nothing is sent from the form: "Review" opens the rung 2 dialog with the
  consequence rows, and only its confirm posts. With no live price the dialog says so and the form keeps the values,
  so a price can be typed and the change reviewed again.
  A position about to open asks the core first (GET /api/portfolio/entry-check) and the confirm carries its warning:
  the thesis the trade would lock says avoid ("The research thesis says avoid: ..."), or there is no thesis to lock.
  A warning only; the confirm still logs the change. Close position (a broken trade thesis) calls prefill: Sold some,
  the whole quantity, the price now, and the confirm opens; the operator chooses and confirms there, and can go back
  to the form to change it. Nothing closes on its own.
  Props: pid (the book), holding (the position, or null for a new one), holdings (the book, so a ticker already held
  adds to it instead of starting over), subject (a known asset, from the asset page's Add to the book: no ticker or
  kind to type, the change goes to that subject id), ondone(ticker). prefill({ act, amount, at }) (bind:this) fills
  the form and opens the confirm.
  Hooks: [data-change-form], [data-dialog="log-change"], [data-confirm-warning].
-->
<script lang="ts">
  import type { PortfolioHolding, LogChange } from '#lib/api';
  import { ApiError } from '#lib/api';
  import Button from '#lib/components/Button.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import Segmented from '#lib/screens/settings/controls/Segmented.svelte';
  import { useQueryClient } from '@tanstack/svelte-query';
  import { useLogChange, fetchEntryCheck } from './query';
  import type { ChangePreset } from './trade';
  import { dollars, price, qty, KIND } from './words';

  type Known = { id: string; ticker: string; asset_type: 'crypto' | 'stock' | 'fx' };
  type Act = 'buy' | 'sell' | 'total';
  let { pid, holding = null, holdings = [], subject = null, ondone }:
    { pid: string; holding?: PortfolioHolding | null; holdings?: PortfolioHolding[]; subject?: Known | null; ondone?: (ticker: string) => void } = $props();
  const id = $props.id();
  const log = useLogChange();
  const qc = useQueryClient();

  let act = $state<Act>('buy');
  let kind = $state<'crypto' | 'stock' | 'fx'>('crypto');
  let ticker = $state('');
  let amount = $state('');
  let at = $state('');
  let cg = $state('');
  let note = $state('');
  let errs = $state<Record<string, string>>({});
  let open = $state(false);

  const tk = $derived(holding ? holding.ticker : subject ? subject.ticker : ticker.trim().toUpperCase());
  const held = $derived(holding ?? holdings.find((h) => (subject ? h.subject_id === subject.id : h.ticker === tk)) ?? null);
  const isFx = $derived((held?.asset_type ?? subject?.asset_type ?? kind) === 'fx');
  const num = (s: string) => { const t = s.trim().replace(/[$,\s]/g, ''); return /^\d*\.?\d+$/.test(t) ? Number(t) : null; };

  // What the dialog will say and what the POST will carry, from the same values.
  const plan = $derived.by(() => {
    const n = num(amount);
    if (n === null) return null;
    const cur = held?.qty ?? 0;
    const mode: Act = holding ? act : held ? 'buy' : 'total';
    const delta = mode === 'buy' ? n : mode === 'sell' ? -n : n - cur;
    const total = cur + delta;
    const p = num(at);
    const unit = p === null ? null : isFx ? 1 / p : p;
    const body: LogChange = { portfolio_id: pid, note: note.trim() || undefined };
    if (held) body.subject_id = held.subject_id; else if (subject) body.subject_id = subject.id; else { body.ticker = tk; body.asset_type = kind; if (kind === 'crypto' && cg.trim()) body.coingecko_id = cg.trim(); }
    if (mode === 'total' || !held) body.qty_total = total; else body.qty_delta = delta;
    if (unit !== null) body.price_override = unit;
    const mark = unit ?? held?.current_price ?? null;
    return { mode, n, delta, total, unit, body, worth: mark === null ? null : Math.abs(delta) * mark };
  });

  function validate(): boolean {
    const e: Record<string, string> = {};
    if (!holding && !subject && !/^[A-Z0-9.$_-]{1,20}$/.test(tk)) e.ticker = 'Type the ticker, for example SOL or AAPL.';
    const n = num(amount);
    if (n === null) e.amount = 'Type how many, as a number.';
    else if (plan && plan.mode !== 'total' && n <= 0) e.amount = 'Type a number above zero.';
    else if (plan && plan.mode === 'sell' && held && n > held.qty) e.amount = `You hold ${qty(held.qty)}; you cannot sell more than that.`;
    else if (plan && Math.abs(plan.delta) < 1e-12) e.amount = 'That is what you already hold, so there is nothing to log.';
    if (at.trim() && (num(at) === null || num(at) === 0)) e.at = isFx ? 'Type the rate as units per $1, for example 1400.' : 'Type the price as a number, or leave it blank for the live price.';
    errs = e;
    return !Object.keys(e).length;
  }
  // The warning at entry: asked for a position about to open, answered before the confirm shows.
  let warning = $state<string | undefined>(undefined);
  async function review() {
    if (!validate()) return;
    warning = undefined;
    if (!held) {
      const ref = subject?.id ?? tk;
      try { warning = (await fetchEntryCheck(qc, pid, ref, subject ? undefined : kind)).warning?.text; }
      catch { warning = undefined; }
    }
    open = true;
  }
  /** Close position: fill the form and open the confirm; the operator still confirms or goes back to the form. */
  export function prefill(p: ChangePreset) {
    act = p.act; amount = p.amount; at = p.at;
    void review();
  }

  const closing = $derived(!!plan && !!held && plan.total <= 1e-12 && plan.delta < 0);
  const verb = $derived(!plan ? '' : !held ? 'Open' : closing ? 'Close' : plan.mode === 'total' ? 'Set' : plan.delta >= 0 ? 'Add' : 'Sell');
  const title = $derived(!plan ? '' : !held ? `Open ${qty(plan.total)} ${tk} on paper?` : closing ? `Close ${tk}: log all ${qty(-plan.delta)} sold on paper?` : plan.mode === 'total' ? `Set ${tk} to ${qty(plan.total)} on paper?` : plan.delta >= 0 ? `Log ${qty(plan.delta)} ${tk} bought on paper?` : `Log ${qty(-plan.delta)} ${tk} sold on paper?`);
  const rows = $derived(!plan ? [] : [
    { label: 'Asset', value: held ? `${tk} · ${KIND[held.asset_type] ?? held.asset_type}` : `${tk} · ${KIND[subject?.asset_type ?? kind]}` },
    { label: 'Change', value: `${plan.delta >= 0 ? '+' : '-'}${qty(Math.abs(plan.delta))}, new total ${qty(plan.total)}` },
    { label: 'Price', value: plan.unit === null ? 'Live price when you confirm' : isFx ? `${at.trim()} per $1 (your rate)` : `${price(plan.unit)} each (your price)` },
    { label: 'About', value: plan.worth === null ? 'n/a until priced' : `${dollars(plan.worth)} at ${plan.unit === null ? 'the last price' : 'your price'}` },
  ]);

  async function confirm() {
    if (!plan) return;
    try {
      const r = await log.mutateAsync(plan.body);
      amount = ''; at = ''; note = ''; cg = ''; if (!holding && !subject) ticker = '';
      ondone?.(r.ticker);
    } catch (e) {
      if (e instanceof ApiError && e.status === 502) throw new Error(`no live price for ${tk} right now; type a price in the form and review it again`, { cause: e });
      throw e;
    }
  }
</script>

<div class="form" data-change-form>
  {#if holding}
    <Segmented options={[{ value: 'buy', label: 'Bought more' }, { value: 'sell', label: 'Sold some' }, { value: 'total', label: 'Set new total' }]} bind:value={act} label={`What changed in ${tk}`} />
  {:else if subject}
    <p class="t-secondary muted">{held ? `You hold ${qty(held.qty)} ${held.ticker} in this book; this adds to it.` : `${subject.ticker} is not in this book yet; this opens it.`}</p>
  {:else}
    <Segmented options={[{ value: 'crypto', label: 'Crypto' }, { value: 'stock', label: 'Stock' }, { value: 'fx', label: 'Currency' }]} bind:value={kind} label="What kind of asset" />
  {/if}

  <div class="fields">
    {#if !holding && !subject}
      <div class="field">
        <label class="t-label lab" for={`${id}-tk`}>Ticker</label>
        <input id={`${id}-tk`} class="inp txt" type="text" autocomplete="off" spellcheck="false" placeholder={kind === 'fx' ? 'NGN' : 'SOL'} bind:value={ticker}
          aria-invalid={errs.ticker ? 'true' : undefined} aria-describedby={`${id}-tk-e ${id}-tk-d`} />
        <p class="t-caption desc" id={`${id}-tk-d`}>{held ? `You hold ${qty(held.qty)} ${held.ticker}; this adds to it.` : ' '}</p>
        <p class="t-caption err" id={`${id}-tk-e`} role="alert">{errs.ticker ?? ''}</p>
      </div>
    {/if}
    <div class="field">
      <label class="t-label lab" for={`${id}-n`}>{holding ? (act === 'total' ? 'New total' : act === 'sell' ? 'How many sold' : 'How many bought') : isFx ? 'Amount held' : held ? 'How many more' : 'How many you hold'}</label>
      <input id={`${id}-n`} class="inp num" type="text" inputmode="decimal" autocomplete="off" placeholder="0" bind:value={amount}
        aria-invalid={errs.amount ? 'true' : undefined} aria-describedby={`${id}-n-e`} onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); void review(); } }} />
      <p class="t-caption err" id={`${id}-n-e`} role="alert">{errs.amount ?? ''}</p>
    </div>
    <div class="field">
      <label class="t-label lab" for={`${id}-p`}>{isFx ? 'Rate per $1' : 'Price each'}</label>
      <input id={`${id}-p`} class="inp num" type="text" inputmode="decimal" autocomplete="off" placeholder="live" bind:value={at}
        aria-invalid={errs.at ? 'true' : undefined} aria-describedby={`${id}-p-d ${id}-p-e`} onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); void review(); } }} />
      <p class="t-caption desc" id={`${id}-p-d`}>Blank uses the live price.</p>
      <p class="t-caption err" id={`${id}-p-e`} role="alert">{errs.at ?? ''}</p>
    </div>
    {#if !holding && !subject && kind === 'crypto' && !held}
      <div class="field">
        <label class="t-label lab" for={`${id}-cg`}>CoinGecko id</label>
        <input id={`${id}-cg`} class="inp txt" type="text" autocomplete="off" spellcheck="false" placeholder="solana" bind:value={cg} aria-describedby={`${id}-cg-d`} />
        <p class="t-caption desc" id={`${id}-cg-d`}>Only for a coin the book has never seen.</p>
      </div>
    {/if}
    <div class="field wide">
      <label class="t-label lab" for={`${id}-note`}>Note</label>
      <input id={`${id}-note`} class="inp txt" type="text" autocomplete="off" placeholder="Why, in a few words" maxlength="400" bind:value={note} />
    </div>
  </div>

  <div class="go">
    <Button variant="primary" size="md" glyph="arrow-right" onclick={() => review()}>{holding ? 'Review the change' : held ? `Review adding to ${held.ticker}` : 'Review the new position'}</Button>
    <span class="t-caption muted">Paper only. No real money moves.</span>
  </div>
</div>

<ConfirmDialog bind:open key="log-change" kind="PAPER TRADE" {title} variant="primary" confirm={verb ? `${verb} on paper` : 'Log it'} pendingLabel="Logging..." backOut="Back to the form"
  body={closing ? "Paper only: no real money moves. The book logs the whole position sold, priced as shown; the trade's locked thesis is released and kept in its history." : "Paper only: no real money moves. The book adds one line to this position's log, priced as shown, and every figure on this page settles on the new numbers."}
  {rows} {warning} onconfirm={confirm} />

<style>
  .form { display: grid; gap: var(--size-3); min-width: 0; }
  .fields { display: grid; grid-template-columns: repeat(auto-fill, minmax(140px, 1fr)); gap: var(--size-2) var(--size-4); }
  .field { display: grid; gap: 4px; align-content: start; min-width: 0; }
  .field.wide { grid-column: 1 / -1; }
  .lab, .desc, .muted { color: var(--fg-muted); }
  .desc, .err { margin: 0; min-height: var(--text-label-lh); }
  .err { color: var(--fg-danger); }
  .err:empty { min-height: 0; }
  .inp { width: 100%; height: var(--size-8); padding: 0; border: 0; border-bottom: 1px solid var(--border); background: transparent; color: var(--fg); font: inherit; outline: none; border-radius: 0; }
  .num { font-family: var(--font-mono); font-size: var(--text-secondary); }
  @media (hover: hover) { .inp:hover { border-bottom-color: var(--border-hover); } }
  .inp:focus-visible { border-bottom: 2px solid var(--fg); }
  .field:has(.inp:focus-visible) { outline: 2px solid var(--ring); outline-offset: 4px; border-radius: var(--radius-md); }
  .inp[aria-invalid="true"] { border-bottom: 2px solid var(--solid-danger); }
  .go { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3); }
  @media (width < 1024px) { .inp { height: var(--row-touch); } }
</style>
