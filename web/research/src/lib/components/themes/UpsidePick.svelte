<!--
  UpsidePick: "Best upside now" on an adopted theme's page (migration 0059; operator, 22 Oct 2026: "there should be an
  agent in themes that select or show best asset with the best future upscale as recommendation for buy"). Once a day
  after the theme review the core ranks the theme's members in code (catch-up room, the trend of relative strength,
  participation, the analogues base rate, the valuation gap of a report, liquidity floors and the gate's screen) and
  one cheap AI call writes the reasoning for the best one or two. Each pick shows its rank, its score out of 100 and
  what each signal added to it, its figures (always with the base rate's n), then the case: the bull case, the
  catalyst with its date (or "not dated" when the stored facts hold none), the horizon, the risks and what would drop
  it. The actions are the operator's, passed in by the page (Research this, Add to watchlist, Add to paper book where
  you choose the quantity and the price); nothing is bought from here. Below, every member as ranked, with why a member
  was not eligible. Every sentence that is not a label is the core's or the worker's.
  Props: upside (ThemeUpside; undefined while loading), bench ('BTC' or 'SPY'), actions (a snippet given one pick).
  Hooks: [data-component="UpsidePick"][data-state], [data-upside-pick={coin}], [data-upside-figs], [data-upside-case],
  [data-upside-ranked].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Skeleton from '../Skeleton.svelte';
  import type { ThemeUpside, UpsideEntry, UpsideReason } from '#lib/screens/themes/api';

  let { upside, bench = 'BTC', actions }: { upside: ThemeUpside | undefined; bench?: string; actions?: Snippet<[UpsideEntry]> } = $props();

  const row = $derived(upside?.pick ?? null);
  const picks = $derived(row?.picks ?? []);
  const ranked = $derived(row?.ranked ?? []);
  const reasonOf = (cg: string): UpsideReason | null => row?.reasoning?.find((r) => r.coingecko_id === cg) ?? null;
  const state = $derived(!upside ? 'loading' : !row ? 'none' : !picks.length ? 'no-pick' : row.status);

  const WEIGHTS: Record<string, [string, number]> = {
    base_rate: ['base rate', 0.3], trend: ['trend', 0.2], catch_up: ['catch-up', 0.15], valuation: ['valuation', 0.15],
    participation: ['participation', 0.1], liquidity: ['liquidity', 0.1],
  };
  const parts = (e: UpsideEntry) => Object.entries(WEIGHTS).map(([k, [label, w]]) => ({ k, label, pts: Math.round(100 * w * (e.signals[k] ?? 0) * 10) / 10, max: w * 100 }));
  const pts = (v: number | null) => (v === null ? 'n/a' : `${v >= 0 ? '+' : ''}${v.toFixed(1)} pts`);
  const pct = (v: number | null | undefined) => (v === null || v === undefined ? 'n/a' : `${v >= 0 ? '+' : ''}${v.toFixed(1)}%`);
  const usd = (v: number | null) => (v === null ? 'n/a' : v >= 1e9 ? `$${(v / 1e9).toFixed(2)}B` : v >= 1e6 ? `$${(v / 1e6).toFixed(1)}M` : `$${Math.round(v / 1e3)}K`);
  const day = (iso: string | null) => (iso ? new Date(`${iso.slice(0, 10)}T12:00:00Z`).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' }) : '');
  const when = (r: UpsideReason) => (r.catalyst.dated && /^\d{4}-\d{2}-\d{2}$/.test(r.catalyst.when) ? day(r.catalyst.when) : r.catalyst.when);
  const baseLine = (e: UpsideEntry) => e.figures.base_median_30d === null
    ? `too few comparable setups (n=${e.figures.base_n})`
    : `${pct(e.figures.base_median_30d)} median over 30 days, ${Math.round((e.figures.base_above_15 ?? 0) * 100)}% above +15% (n=${e.figures.base_n})`;
  const gapLine = (e: UpsideEntry) => e.figures.value_gap_pct === null ? 'no report values it yet'
    : `${pct(e.figures.value_gap_pct)}${e.figures.value_word ? `, ${e.figures.value_word}` : ''}${e.figures.report_day ? ` (report of ${day(e.figures.report_day)})` : ''}`;
  const why = (e: UpsideEntry) => (e.eligible ? '' : !e.liquid ? 'below the liquidity floor' : e.safety);
  const cost = $derived(row?.cost_usd === null || row?.cost_usd === undefined ? null : row.cost_usd < 0.01 ? `$${row.cost_usd.toFixed(4)}` : `$${row.cost_usd.toFixed(2)}`);
  const foot = $derived(!row ? '' : `Ranked in code on ${day(row.day)} after the theme review. `
    + (row.status === 'reasoned' ? `The reasoning is one call to ${row.model ?? 'the classify tier'}${cost ? `, ${cost} from the Themes budget` : ''}. ` : 'The reasoning is not written yet. ')
    + 'Nothing is bought here: every action is yours.');
</script>

<div class="upside" data-component="UpsidePick" data-state={state}>
  {#if state === 'loading'}<Skeleton lines={5} />
  {:else if state === 'none'}
    <p class="t-secondary quiet">{upside?.line ?? 'No upside pick yet.'}</p>
  {:else if state === 'no-pick'}
    <p class="t-body">No member clears the liquidity floors and the safety screen today, so nothing is picked.</p>
  {:else}
    <ol class="picks">
      {#each picks as e, i (e.coingecko_id)}
        {@const r = reasonOf(e.coingecko_id)}
        <li class="pick" data-upside-pick={e.coingecko_id}>
          <div class="head">
            <span class="rank t-data" aria-hidden="true">{i + 1}</span>
            <div class="who">
              <h3 class="t-heading nm">{#if e.subject_id}<a class="lnk" href={`/research/assets/${encodeURIComponent(e.subject_id)}`}>{e.symbol || e.coingecko_id}</a>{:else}{e.symbol || e.coingecko_id}{/if}</h3>
              <p class="t-caption meta">{e.name ?? e.coingecko_id} · {e.role.replace('_', ' ')} · {e.safety}</p>
            </div>
            <p class="score"><span class="t-tile">{e.score.toFixed(1)}</span><span class="t-caption meta">score of 100, in code{i === 0 ? ', first' : ', within 5 points'}</span></p>
          </div>
          <ul class="mix" aria-label={`What each signal added to ${e.symbol}'s score`}>
            {#each parts(e) as p (p.k)}
              <li class="t-caption"><span class="lab">{p.label}</span><span class="bar" aria-hidden="true"><span class="fill" style:inline-size={`${(p.pts / p.max) * 100}%`}></span></span><span class="t-data v">{p.pts} of {p.max}</span></li>
            {/each}
          </ul>
          <dl class="figs" data-upside-figs>
            <dt class="t-label">30 days</dt><dd class="t-data">{pts(e.figures.rel_30d)} against {bench} (theme median {pts(e.figures.theme_median_30d)})</dd>
            <dt class="t-label">Last 7 days</dt><dd class="t-data">{pts(e.figures.rel_7d)}</dd>
            <dt class="t-label">Base rate</dt><dd class="t-data">{baseLine(e)}</dd>
            <dt class="t-label">Value gap</dt><dd class="t-data">{gapLine(e)}</dd>
            <dt class="t-label">Volume</dt><dd class="t-data">{e.figures.vol_ratio === null ? 'n/a' : `${e.figures.vol_ratio.toFixed(2)}x its month`}, {usd(e.figures.volume)} traded</dd>
            <dt class="t-label">Market cap</dt><dd class="t-data">{usd(e.figures.market_cap)}</dd>
          </dl>
          {#if r}
            <dl class="case" data-upside-case>
              <dt class="t-label">The case</dt><dd class="t-body">{r.bull_case}</dd>
              <dt class="t-label">Catalyst</dt><dd class="t-body">{r.catalyst.event} · <span class:undated={!r.catalyst.dated}>{when(r)}</span>{#if !r.catalyst.dated}<span class="t-caption tag">not dated</span>{/if}</dd>
              <dt class="t-label">Horizon</dt><dd class="t-body">{r.horizon_days} days</dd>
              {#if r.risks.length}<dt class="t-label">Risks</dt><dd><ul class="risks">{#each r.risks as k (k)}<li class="t-body">{k}</li>{/each}</ul></dd>{/if}
              <dt class="t-label">Drops it if</dt><dd class="t-body">{r.invalidation}</dd>
            </dl>
          {:else}
            <p class="t-secondary quiet">{row?.error ? `The reasoning failed its check: ${row.error}` : 'The reasoning for this pick is not written yet; the figures above are final for the day.'}</p>
          {/if}
          {#if actions}<div class="acts">{@render actions(e)}</div>{/if}
        </li>
      {/each}
    </ol>
  {/if}
  {#if ranked.length}
    <details class="all" data-upside-ranked>
      <summary class="t-secondary">Every member, ranked in code ({ranked.length})</summary>
      <table class="tbl">
        <thead><tr><th class="t-label" scope="col">Coin</th><th class="t-label num" scope="col">Score</th><th class="t-label num" scope="col">30 days</th><th class="t-label num" scope="col">Base n</th><th class="t-label" scope="col">Note</th></tr></thead>
        <tbody>
          {#each ranked as e (e.coingecko_id)}
            <tr><td class="t-body">{e.symbol || e.coingecko_id}</td><td class="t-data num">{e.score.toFixed(1)}</td><td class="t-data num">{pts(e.figures.rel_30d)}</td><td class="t-data num">{e.figures.base_n}</td><td class="t-caption">{why(e) || (picks.some((p) => p.coingecko_id === e.coingecko_id) ? 'picked' : '')}</td></tr>
          {/each}
        </tbody>
      </table>
    </details>
  {/if}
  {#if row}<p class="t-caption foot">{foot}</p>{/if}
</div>

<style>
  .upside { display: grid; gap: var(--size-3); min-width: 0; }
  p, h3, dl, dd, ol, ul { margin: 0; }
  .quiet, .meta, .foot { color: var(--fg-muted); }
  .picks { display: grid; gap: var(--size-4); padding: 0; list-style: none; }
  .pick { display: grid; gap: var(--size-3); padding: var(--size-4); border: 1px solid var(--fg); border-radius: var(--radius-md); box-shadow: 6px 6px 0 var(--card-shadow); background: var(--bg-app); min-width: 0; }
  .head { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: start; gap: var(--size-3); }
  .rank { display: grid; place-items: center; inline-size: var(--size-8); block-size: var(--size-8); border: 1px solid var(--fg); border-radius: var(--radius-pill); }
  .who { display: grid; gap: var(--size-1); min-width: 0; }
  .nm { overflow-wrap: anywhere; }
  .lnk { color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; }
  .lnk:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .score { display: grid; justify-items: end; gap: var(--size-1); text-align: end; }
  .mix { display: grid; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); gap: var(--size-1) var(--size-6); padding: 0; list-style: none; }
  .mix li { display: grid; grid-template-columns: 7em minmax(24px, 1fr) max-content; align-items: center; gap: var(--size-2); min-width: 0; }
  .mix .v { text-align: end; white-space: nowrap; }
  .lab { color: var(--fg-muted); white-space: nowrap; }
  .bar { display: block; block-size: var(--size-1); background: var(--border-subtle); border-radius: var(--radius-pill); overflow: hidden; }
  .fill { display: block; block-size: 100%; background: var(--fg); }
  .figs, .case { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--size-1) var(--size-4); padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); }
  .figs dt, .case dt { color: var(--fg-muted); }
  .figs dd, .case dd { min-width: 0; white-space: normal; overflow-wrap: anywhere; }
  .risks { display: grid; gap: var(--size-1); padding-left: var(--size-4); }
  .undated { color: var(--fg-muted); }
  .tag { margin-left: var(--size-1); padding: 0 var(--size-1); border: 1px solid var(--border); border-radius: var(--radius-pill); color: var(--fg-muted); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--size-2); padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); }
  .all summary { cursor: pointer; }
  .all summary:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .tbl { inline-size: 100%; margin-top: var(--size-2); border-collapse: collapse; }
  .tbl th, .tbl td { padding: var(--size-1) var(--size-2); border-bottom: 1px solid var(--border-subtle); text-align: start; }
  .tbl .num { text-align: end; }
  @media (width < 640px) {
    .pick { padding: var(--size-3); }
    .head { grid-template-columns: auto minmax(0, 1fr); }
    .score { grid-column: 1 / -1; justify-items: start; text-align: start; }
    .figs, .case { grid-template-columns: minmax(0, 1fr); }
    .tbl th:nth-child(4), .tbl td:nth-child(4) { display: none; }
  }
</style>
