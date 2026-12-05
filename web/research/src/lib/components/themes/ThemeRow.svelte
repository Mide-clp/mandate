<!--
  ThemeRow: one theme on the Themes list. The name (a link to its page) with its status lozenge, "Stocks" for a stock
  theme and, for a theme you typed, "Yours"; the core's line; the figures (basket against its benchmark over 30 days,
  BTC for coins and SPY for stocks, breadth, a stock theme's ETF against SPY, days since it was found, finds waiting for
  your sign-off); the 90 day basket spark; the relay from the leader to the ones catching up; and, on a proposal, Adopt
  and Dismiss. Since the daily theme review (20 Oct 2026) the row also carries the review's stage stamp beside the
  status (Emerging, Building, Leading, Fading, Ended) and its "What changed today" line, with the cheap note under it
  when one was written and the rebuild it asked for (a proposal you accept or reject on the theme's page). Adopt is the primary verb; Dismiss asks first (the page owns the dialog). A verb that failed prints the
  core's own words under the verbs.
  Props: theme (the core's row), pending ('adopt' | 'dismiss' | null), error, onadopt, ondismiss.
  Hooks: [data-component="ThemeRow"][data-theme=<slug>][data-status][data-market][data-stage], [data-market-tag], [data-verb="adopt"|"dismiss"],
  [data-fig=<name>], [data-changed][data-today], [data-review-note], [data-rebuild].
-->
<script lang="ts">
  import Button from '../Button.svelte';
  import ThemeStatus from './ThemeStatus.svelte';
  import StageStamp from './StageStamp.svelte';
  import BasketSpark from './BasketSpark.svelte';
  import ThemeRelay from './ThemeRelay.svelte';
  import { pct, toneOf, marketOf, benchOf, unitOf, basketOf, type ThemeRow } from '#lib/screens/themes/api';
  let { theme, pending = null, error, onadopt, ondismiss }: {
    theme: ThemeRow; pending?: 'adopt' | 'dismiss' | null; error?: string; onadopt?: () => void; ondismiss?: () => void;
  } = $props();
  const proposal = $derived(theme.status === 'proposed' || theme.status === 'candidate');
  const live = $derived(['proposed', 'active', 'candidate'].includes(theme.status));
  const days = $derived(theme.days_since_detected === 0 ? 'today' : theme.days_since_detected === 1 ? '1 day ago' : `${theme.days_since_detected} days ago`);
  const stocks = $derived(marketOf(theme) === 'stocks');
  const bench = $derived(benchOf(theme));
  const leader = $derived(theme.leader ? { ...theme.leader, rel_btc_30d: theme.leader.rel_30d ?? theme.leader.rel_btc_30d } : null);
  const rv = $derived(theme.review ?? null);
  const reviewDay = (d: string) => new Date(`${d}T00:00:00Z`).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' });
</script>

<li class="tr fx-row" data-component="ThemeRow" data-theme={theme.slug} data-status={theme.status} data-market={marketOf(theme)} data-stage={theme.stage}>
  <div class="head">
    <a class="name" href={`/research/themes/${theme.slug}`}>{theme.name}</a>
    <ThemeStatus status={theme.status} word={theme.status_word} id={theme.id} />
    {#if theme.stage}<StageStamp stage={theme.stage} word={theme.stage_word} id={theme.id} />{/if}
    {#if stocks}<span class="mk t-micro" data-market-tag>Stocks</span>{/if}
    {#if theme.operator_sourced}<span class="yours t-micro" data-yours>Yours</span>{/if}
  </div>
  <p class="t-secondary line">{theme.line}</p>
  {#if theme.claim}<p class="claim">{theme.claim}</p>{/if}
  {#if rv}
    <div class="changed" data-changed data-today={rv.today ? 'true' : 'false'}>
      <span class="t-label cl">{rv.today ? 'What changed today' : `Last review, ${reviewDay(rv.day)}`}</span>
      <p class="cline">{rv.line}</p>
      {#if rv.note}<p class="t-secondary note" data-review-note><span class="t-caption nl">Note</span> {rv.note}</p>{/if}
      {#if rv.rebuild}<p class="t-caption rb" data-rebuild>A fresh thesis was asked for, as a proposal: {rv.rebuild}.</p>{/if}
    </div>
  {/if}
  <div class="body">
    <dl class="figs">
      <div data-fig="basket"><dt class="t-caption">vs {bench}, 30 days</dt><dd class="t-data">{pct(basketOf(theme))}</dd></div>
      <div data-fig="breadth"><dt class="t-caption">{unitOf(theme)} beating {bench}</dt><dd class="t-data">{theme.breadth_30d === null ? 'n/a' : `${Math.round(theme.breadth_30d)}%`}</dd></div>
      {#if stocks && theme.etf}<div data-fig="etf"><dt class="t-caption">{theme.etf.ticker} vs SPY</dt><dd class="t-data">{pct(theme.etf.rel_spy_30d)}</dd></div>{/if}
      <div data-fig="found"><dt class="t-caption">found</dt><dd class="t-data">{days}</dd></div>
      <div data-fig="signoff"><dt class="t-caption">waiting for approval</dt><dd class="t-data">{theme.waiting_signoff}</dd></div>
    </dl>
    <div class="spark"><BasketSpark values={theme.spark} key={theme.id} tone={toneOf(theme.status)} {bench} /></div>
  </div>
  <div class="foot">
    <ThemeRelay {leader} catching={theme.catching_up} {live} compact />
    {#if proposal && (onadopt || ondismiss)}
      <span class="verbs">
        <Button size="sm" variant="primary" glyph="check" data-verb="adopt" pending={pending === 'adopt'} pendingLabel="Adopting..." onclick={() => onadopt?.()}>Adopt</Button>
        <Button size="sm" variant="neutral" glyph="x" data-verb="dismiss" pending={pending === 'dismiss'} pendingLabel="Dismissing..." onclick={() => ondismiss?.()}>Dismiss</Button>
      </span>
    {/if}
  </div>
  {#if error}<p class="t-secondary err" role="alert" data-row-error>{error}</p>{/if}
</li>

<style>
  .tr { display: grid; gap: var(--size-2); padding: var(--size-5) 0; border-bottom: 1px solid var(--border-subtle); list-style: none; }
  .head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); }
  .name { font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); font-weight: 500; color: var(--fg); text-decoration: none; }
  .name:hover, .name:focus-visible { text-decoration: underline 1px; text-underline-offset: 4px; }
  .mk { padding: 2px 6px; border-radius: var(--radius-pill); background: var(--fg); color: var(--bg-app); text-transform: uppercase; letter-spacing: var(--tracking-label); }
  .yours { padding: 2px 6px; border-radius: var(--radius-pill); box-shadow: inset 0 0 0 1px var(--border-strong); text-transform: uppercase; letter-spacing: var(--tracking-label); }
  .line { margin: 0; color: var(--fg-muted); max-width: 72ch; text-wrap: pretty; }
  .claim { margin: 0; max-width: 72ch; text-wrap: pretty; }
  .changed { display: grid; gap: 2px; max-width: 80ch; padding: var(--size-2) 0 var(--size-2) var(--size-3); border-left: 2px solid var(--fg); }
  .changed[data-today="false"] { border-left-color: var(--border-strong); }
  .cl { color: var(--fg-muted); }
  .cline, .note, .rb { margin: 0; text-wrap: pretty; }
  .nl { margin-right: 0.5ch; text-transform: uppercase; letter-spacing: var(--tracking-label); color: var(--fg); }
  .rb { color: var(--fg-muted); }
  .body { display: flex; flex-wrap: wrap; align-items: end; justify-content: space-between; gap: var(--size-3) var(--size-6); }
  .figs { display: flex; flex-wrap: wrap; gap: var(--size-2) var(--size-6); margin: 0; }
  .figs div { display: grid; gap: 2px; }
  .figs dt { color: var(--fg-muted); }
  .figs dd { margin: 0; font-size: var(--text-body); line-height: var(--text-body-lh); }
  .spark { flex: none; }
  .foot { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-3); }
  .verbs { display: inline-flex; gap: var(--size-2); }
  .err { margin: 0; color: var(--fg-danger-strong); }
</style>
