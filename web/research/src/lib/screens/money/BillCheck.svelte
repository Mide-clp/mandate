<!--
  BillCheck: our count against the AI companies' bills, one row per AI service and UTC day (cost ledger
  reconciliation, plain language). Columns: Day (UTC) with the local span on hover, AI service, Our count, Bill,
  the status word with its glyph and hue (Matches the bill, Bill not in yet, Differs by $x, No bill available,
  No price yet), and how the bill is fetched. Money figures through CostTip, so the hover carries the eight digits.
  A "Differs by" row lists its likely causes inline. The newest day's sentence closes the block.
  Props: rows (ReconRow[] newest first), dayTotals (UTC day to our count for the day, from the server), stale
  (AI service to the time its automatic check last failed).
-->
<script lang="ts">
  import type { ReconRow } from '#lib/api';
  import CostTip from '#lib/components/tips/CostTip.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import { formatUsd } from '#lib/money';
  import { flashOnChange } from '#lib/motion/flash';
  import { billWord, methodWords, service } from './words';
  import { long, localSpan, hhmm } from './days';

  let { rows, dayTotals = {}, stale = {} }: { rows: ReconRow[]; dayTotals?: Record<string, string>; stale?: Record<string, string> } = $props();
  const money = (s: string) => formatUsd(s);
  const latest = $derived(rows[0]?.day_utc ?? null);
  const latestRows = $derived(rows.filter((r) => r.day_utc === latest));
  const sentence = $derived.by(() => {
    if (!latest) return '';
    const parts = latestRows.map((r) => {
      const w = billWord(r, money).word;
      return r.reported !== null && r.currency === 'USD' ? `${service(r.provider)} bill ${formatUsd(r.reported)} (${w.toLowerCase()})` : `${service(r.provider)}: ${w.toLowerCase()}`;
    });
    const ours = dayTotals[latest];
    return `${long(latest)}: our count ${ours ? formatUsd(ours) : formatUsd('0')}. ${parts.join('; ')}.`;
  });
  const staleLine = $derived(Object.entries(stale).map(([p, at]) => `${service(p)}'s automatic check last failed at ${hhmm(at)}; showing the last figures that arrived.`).join(' '));
</script>

<div class="bc" data-component="BillCheck">
  {#if !rows.length}
    <p class="t-secondary muted">No AI calls in this period, so there is nothing to check against the bills.</p>
  {:else}
    <div class="head t-label" aria-hidden="true">
      <span>Day (UTC)</span><span>AI service</span><span class="num">Our count</span><span class="num">Bill</span><span>Check</span><span class="how">How the bill arrives</span>
    </div>
    <ul class="rows" aria-label="Our count against the bills">
      {#each rows as r (`${r.provider}:${r.day_utc}`)}
        {@const w = billWord(r, money)}
        <li data-recon-row={`${r.provider}:${r.day_utc}`} data-tone={w.tone}>
          <span class="t-data day"><span class="sr-only">Day </span>{r.day_utc}{#if localSpan(r.day_utc)}<span class="sr-only">, your time {localSpan(r.day_utc)}</span>{/if}</span>
          <span class="svc">{service(r.provider)}<span class="t-caption muted calls">{r.calls} {r.calls === 1 ? 'call' : 'calls'}{r.unpriced_calls ? `, ${r.unpriced_calls} with no price yet` : ''}</span></span>
          <span class="num" data-col="metered" use:flashOnChange={r.metered}>
            <span class="sr-only">Our count </span><CostTip cost={{ cost_usd: r.metered, calls: r.calls, unpriced_calls: r.unpriced_calls, scope: `UTC day ${r.day_utc}` }} provider={r.provider} />
            {#if r.estimated && !w.word.startsWith('Matches') && !w.word.startsWith('Differs')}<span class="t-caption muted est">estimated</span>{/if}
          </span>
          <span class="num" data-col="reported" use:flashOnChange={r.reported}>
            <span class="sr-only">Bill </span>
            {#if r.reported === null}<span class="t-data muted">not known</span>
            {:else if r.currency && r.currency !== 'USD'}<span class="t-data muted">{r.reported} {r.currency}</span>
            {:else}<CostTip cost={r.reported} kind="reported" provider={r.provider} method={r.method_note} scope={`UTC day ${r.day_utc}`} />{/if}
          </span>
          <span class="word" data-tone={w.tone}><Glyph name={w.glyph} /><span>{w.word}</span></span>
          <span class="t-caption muted how">{methodWords(r.method, r.method_note)}</span>
          {#if w.word.startsWith('Differs') && r.causes.length}
            <span class="causes t-caption">Likely causes: {r.causes.join('; ')}.</span>
          {/if}
        </li>
      {/each}
    </ul>
    <p class="t-secondary foot" data-day-total={latest}>{sentence}</p>
    {#if staleLine}<p class="t-caption muted">{staleLine}</p>{/if}
  {/if}
</div>

<style>
  .bc { display: grid; padding-top: var(--size-2); }
  .muted { color: var(--fg-muted); }
  .head, li { display: grid; grid-template-columns: 92px minmax(0, 1fr) 88px 80px 160px minmax(0, 1fr); column-gap: var(--size-4); align-items: center; }
  .head { min-height: var(--size-8); color: var(--fg-muted); border-bottom: 1px solid var(--border-subtle); }
  .rows { margin: 0; padding: 0; list-style: none; }
  li { min-height: 48px; padding-block: var(--size-2); border-bottom: 1px solid var(--border-subtle); }
  .num { display: flex; flex-direction: column; align-items: flex-end; justify-self: end; text-align: right; }
  .svc { display: grid; font-weight: 500; min-width: 0; }
  .calls { font-weight: 400; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .est { line-height: 1; }
  .word { display: inline-flex; align-items: center; gap: 6px; font-size: var(--text-secondary); line-height: var(--text-secondary-lh); white-space: nowrap; }
  .word[data-tone="success"] { color: var(--fg-success); }
  .word[data-tone="warning"] { color: var(--fg-warning); }
  .word[data-tone="danger"] { color: var(--fg-danger); }
  .word[data-tone="muted"] { color: var(--fg-muted); }
  .how { min-width: 0; }
  .causes { grid-column: 2 / -1; color: var(--fg-warning); }
  .foot { margin: var(--size-3) 0 0; }
  @media (width < 1024px) {
    .head { display: none; }
    li { grid-template-columns: minmax(0, 1fr) auto; grid-template-areas: "svc ours" "day bill" "word word" "how how"; row-gap: 2px; padding-block: var(--size-3); }
    .svc { grid-area: svc; } .day { grid-area: day; color: var(--fg-muted); }
    li > [data-col="metered"] { grid-area: ours; } li > [data-col="reported"] { grid-area: bill; }
    .word { grid-area: word; margin-top: var(--size-1); } .how { grid-area: how; }
    .causes { grid-column: 1 / -1; }
  }
</style>
