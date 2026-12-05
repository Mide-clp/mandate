<!--
  ReviewSettingsCard: the daily portfolio review's switch and what it costs (operator, 14 Oct 2026: "probably make it
  a daily job so as to ensure up to date"). The switch "Review my positions every day" (knob portfolio_review_enabled,
  off until you turn it on) never flips on a click: turning it on asks in a designed confirm that names the daily
  cost, turning it off asks too, the way the sign-off switch does. Then when it runs (after the fact packs and the
  thesis checks) and when next, the estimated daily cost with the open positions today against the Portfolio jobs
  budget, the deep dives apart (only on escalation, from Deep research), the rules it escalates and ranks by, and
  whether its alert leaves the console. Every figure and sentence is the core's (GET /api/portfolio/review/settings).
  The time and the rules are ordinary settings, changed in Settings; Run now (on the review page) asks first too.
  Props: settings (ReviewSettings; undefined while loading), compact (the Portfolio jobs stage's card: no rules list,
  a link to the review page), runnable (show Run now), onran(line).
  Hooks: [data-component="ReviewSettingsCard"][data-on], [data-review-estimate], [data-review-run].
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import { useQueryClient } from '@tanstack/svelte-query';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import Button from '#lib/components/Button.svelte';
  import Skeleton from '#lib/components/Skeleton.svelte';
  import Toggle from '#lib/screens/settings/controls/Toggle.svelte';
  import { putKnob } from '#lib/api/settings';
  import { keys } from '#lib/query/keys';
  import type { ReviewSettings } from './review-api';
  import { useRunReview } from './query';
  import { estimateLines, money } from './research';
  import { clock, longDay } from './words';

  let { settings, compact = false, runnable = false, onran }: { settings: ReviewSettings | undefined; compact?: boolean; runnable?: boolean; onran?: (line: string) => void } = $props();
  const qc = useQueryClient();
  const run = useRunReview();
  let open = $state(false);
  let runOpen = $state(false);

  const on = $derived(settings?.enabled ?? false);
  const daily = $derived(money(settings?.estimate.daily_usd) ?? 'not sized yet');
  const copy = $derived(on
    ? { title: 'Stop the daily portfolio review?', body: 'Positions get no daily note, no deep dive is asked for on their behalf and Portfolio ideas stops growing. What was reviewed stays; research you start yourself is unchanged.', confirm: 'Stop reviewing', back: 'Keep it on' }
    : { title: 'Review your positions every day?', body: `Every day at ${settings?.at_words ?? 'its time'}, each open position gets one cheap note (${daily} a day for ${settings?.estimate.positions ?? 0} positions, from the Portfolio jobs budget), a deep dive only when it needs one (at most ${settings?.knobs.daily_dives ?? 0} a day, within the Deep research budget), and similar assets go on Portfolio ideas. Nothing is ever added to the book.`, confirm: 'Review every day', back: 'Not now' });

  async function commit() {
    await putKnob('portfolio_review_enabled', !on);
    for (const k of [keys.portfolio.all(), keys.settings.all(), ['controls'], ['stages']]) qc.invalidateQueries({ queryKey: k });
    toast(on ? 'The daily portfolio review is off.' : `The daily portfolio review is on; it runs next at ${settings?.at ?? 'its time'}.`);
  }
  async function runNow() {
    const r = await run.mutateAsync(undefined);
    toast(r.line);
    onran?.(r.line);
  }
  const k = $derived(settings?.knobs);
  const capW = (v: number) => (v >= 1e9 ? `$${(v / 1e9).toFixed(v % 1e9 ? 1 : 0)}B` : `$${Math.round(v / 1e6)}M`);
</script>

<section class="card" data-component="ReviewSettingsCard" data-on={on ? 'true' : 'false'} aria-labelledby="rv-set-h">
  <header class="top">
    <div>
      <p class="t-label kick">Portfolio jobs · daily</p>
      <h2 id="rv-set-h" class="t-heading ttl">Daily portfolio review</h2>
    </div>
    {#if settings}<Toggle label="Review my positions every day" checked={on} onchange={() => (open = true)} />{/if}
  </header>
  {#if !settings}<Skeleton lines={3} />
  {:else}
    <p class="t-secondary line">{on ? `On: runs every day at ${settings.at_words}, next ${longDay(settings.next_run_at)} ${clock(settings.next_run_at)}.` : 'Off: nothing is reviewed until you turn it on.'} {settings.after}</p>
    {#if settings.paused}<p class="t-secondary warn">Portfolio jobs are paused or everything is stopped, so the review waits until you resume.</p>{/if}
    <div class="est" data-review-estimate>
      {#each estimateLines(settings) as l (l)}<p class="t-body">{l}</p>{/each}
    </div>
    {#if !compact && k}
      <dl class="rules">
        <div><dt class="t-label">Deep dive when</dt><dd class="t-secondary">no research yet, the thesis is broken, at risk or out of date, a 10-Q, 10-K or 8-K with results since the research, a move of {k.move_pct}% or more on the day, or research older than {k.research_days} days</dd></div>
        <div><dt class="t-label">Deep dives a day</dt><dd class="t-secondary">at most {k.daily_dives}; the rest wait for the following days, oldest first</dd></div>
        <div><dt class="t-label">Ideas a day</dt><dd class="t-secondary">{k.ideas_daily}, stocks from {capW(k.min_stock_mcap_usd)} and coins from {capW(k.min_crypto_mcap_usd)} in market cap, each with one line on why it fits</dd></div>
        <div><dt class="t-label">Alert when done</dt><dd class="t-secondary">{settings.alert_on ? 'on: it leaves the console on your alert channel' : 'off: it stays on the tape and the alert list (Settings, Which events alert)'}</dd></div>
      </dl>
    {/if}
    <div class="go">
      {#if runnable}
        <Button variant="neutral" size="sm" glyph="rotate-cw" data-review-run aria-haspopup="dialog" onclick={() => (runOpen = true)}>Run the review now</Button>
      {/if}
      {#if compact}<Button variant="link" size="sm" href="/research/admin/portfolio/review">Open the daily review</Button>{/if}
      <Button variant="link" size="sm" href="/research/platform/settings#portfolio">Change its time and rules in Settings</Button>
    </div>
  {/if}
</section>

{#if settings}
  <ConfirmDialog bind:open key="review-switch" kind="DAILY REVIEW" title={copy.title} body={copy.body} backOut={copy.back} confirm={copy.confirm}
    variant={on ? 'neutral' : 'primary'} pendingLabel="Saving..." onconfirm={commit} />
  <ConfirmDialog bind:open={runOpen} key="review-run" kind="DAILY REVIEW" title="Run the daily portfolio review now?"
    body={`It reviews every open position now: one cheap note each (${daily} for today's positions, from the Portfolio jobs budget), deep dives only where one is needed and the day's limit allows, and today's ideas. A review already run today is redone in place; notes already queued are not doubled.`}
    backOut="Not now" confirm="Run it now" variant="primary" pendingLabel="Running..." onconfirm={runNow} />
{/if}

<style>
  .card { display: grid; gap: var(--size-3); padding: var(--size-4) var(--size-5); border: 1px solid var(--fg); border-radius: var(--radius-md); box-shadow: 6px 6px 0 var(--card-shadow); background: var(--bg-app); min-width: 0; }
  .top { display: flex; flex-wrap: wrap; align-items: start; justify-content: space-between; gap: var(--size-3); }
  .kick, .line { color: var(--fg-muted); }
  .ttl { margin: var(--size-1) 0 0; }
  p { margin: 0; }
  .warn { color: var(--fg-warning-strong); }
  .est { display: grid; gap: var(--size-1); padding: var(--size-3) 0; border-top: 1px solid var(--border-subtle); border-bottom: 1px solid var(--border-subtle); }
  .rules { display: grid; gap: var(--size-2); margin: 0; }
  .rules div { display: grid; grid-template-columns: 160px minmax(0, 1fr); gap: var(--size-3); }
  .rules dt { color: var(--fg-muted); }
  .rules dd { margin: 0; }
  .go { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); }
  @media (width < 640px) { .rules div { grid-template-columns: minmax(0, 1fr); gap: 2px; } .card { padding: var(--size-4); } }
</style>
