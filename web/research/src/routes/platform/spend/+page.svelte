<script lang="ts">
  /*
    Spend by app: the platform's daily cap and what each app spent under it, at /platform/spend with
    the platform layout. The old /money?app=meme and /money?app=all land here with the same app. The lede says the
    total today against the cap; the gauge draws it with the last 14 days; the share bar splits today by app (each
    part its own texture, never colour alone); then one row per app with its spend today, its calls, its 14 days and
    the way to its own money screen (the research app's Money, the meme app's Performance). ?app= marks one app's row.
    Every figure comes from the money routes' ?app= (research, meme or all); nothing is computed from prices here.
    Hooks: [data-spend-app={id}], [data-spend-total].
  */
  import { page } from '$app/state';
  import { Screen, Inspector, Lede, BlockHead, Skeleton } from '#lib/components';
  import AppMark from '@platform/ui/shell/AppMark.svelte';
  import SpendGauge from '@platform/ui/charts/SpendGauge.svelte';
  import ShareBar from '@platform/ui/charts/ShareBar.svelte';
  import Days14 from '@platform/ui/charts/Days14.svelte';
  import { reveal } from '#lib/motion/reveal';
  import { formatUsd } from '#lib/money';
  import { useAppMoney, useAppDays, perDay, APP_IDS, type AppId } from '#lib/platform/query';

  const NAMES: Record<AppId, { name: string; own: string; ownLabel: string }> = {
    research: { name: 'Research', own: '/research/admin/money', ownLabel: "Research's Money screen" },
    meme: { name: 'Meme Desk', own: '/meme/performance', ownLabel: "Meme Desk's Performance" },
  };
  const focus = $derived(APP_IDS.find((a) => a === page.url.searchParams.get('app')) ?? null);
  const all = useAppMoney('all');
  const money = { research: useAppMoney('research'), meme: useAppMoney('meme') };
  const days = { research: useAppDays('research'), meme: useAppDays('meme') };

  const num = (v: string | null | undefined) => (v ? Number(v) || 0 : 0);
  const cap = $derived(num(all.data?.budget_today));
  const spent = $derived(num(all.data?.spent_today));
  const totalDays = $derived.by(() => { const r = perDay(days.research.data?.rows), m = perDay(days.meme.data?.rows); return r.map((v, i) => v + (m[i] ?? 0)); });
  const parts = $derived(APP_IDS.map((a) => ({ label: NAMES[a].name, value: num(money[a].data?.spent_today) })).filter((p) => p.value > 0));
  const head = $derived(!all.data ? 'What every app spent today.' : cap ? `${formatUsd(all.data.spent_today)} of the ${formatUsd(all.data.budget_today)} daily cap spent today.` : `${formatUsd(all.data.spent_today)} spent today across every app.`);
  const detail = $derived(!all.data ? '' : [
    APP_IDS.map((a) => (money[a].data ? `${NAMES[a].name} ${formatUsd(money[a].data!.spent_today)}` : null)).filter(Boolean).join(', ') + '.',
    all.data.unpriced_calls_today ? `${all.data.unpriced_calls_today} calls have no price yet, so the figure is low.` : '',
    'The cap is the platform\'s: when every app together reaches it, AI work waits for 00:00 UTC.',
  ].filter(Boolean).join(' '));
  const usd = (n: number) => formatUsd(n);
</script>

<Screen id="platform-spend" title="Spend by app" platform>
  {#snippet decision()}
    <Lede kicker="Every app" figure={all.data ? formatUsd(all.data.spent_today) : null} {head} {detail} />
  {/snippet}
  {#snippet note()}
    <section class="top" aria-labelledby="cap-h" data-spend-total>
      <div class="cell">
        <BlockHead id="cap-h" label="Today against the daily cap" meta="every app together" />
        {#if all.data}<SpendGauge {spent} budget={cap} days={totalDays} fmt={usd} />{:else}<Skeleton lines={3} />{/if}
      </div>
      <div class="cell">
        <BlockHead label="Today by app" meta="share of the spend" />
        {#if !all.data}<Skeleton lines={2} />
        {:else if parts.length}<ShareBar {parts} fmt={usd} label={`Today's spend by app: ${parts.map((p) => `${p.label} ${usd(p.value)}`).join(', ')}.`} />
        {:else}<p class="t-secondary muted">No app has spent anything today.</p>{/if}
      </div>
    </section>
  {/snippet}
  {#snippet list()}
    <section class="block" aria-labelledby="apps-h">
      <BlockHead id="apps-h" label="Each app" meta="spend today and the last 14 days" />
      <ul class="rows">
        {#each APP_IDS as a, i (a)}
          {@const m = money[a].data}
          <li class="row ui-reveal" class:focus={focus === a} data-spend-app={a} aria-current={focus === a ? 'true' : undefined} {@attach reveal(i)}>
            <span class="who"><span class="mark"><AppMark app={a} size={20} /></span><span class="t-heading">{NAMES[a].name}</span></span>
            <dl class="figs">
              <div><dt class="t-label">Today</dt><dd class="t-data">{m ? formatUsd(m.spent_today) : 'not known'}</dd></div>
              <div><dt class="t-label">AI calls</dt><dd class="t-data">{m?.calls_today ?? 'not known'}</dd></div>
              <div><dt class="t-label">Share</dt><dd class="t-data">{m && spent ? `${Math.round((num(m.spent_today) / spent) * 100)}%` : 'not known'}</dd></div>
            </dl>
            <span class="spark">{#if days[a].data}<Days14 sessions={perDay(days[a].data?.rows)} fromWord="14 days ago" toWord="today" label={`${NAMES[a].name}: AI spend on each of the last 14 days.`} />{:else}<Skeleton lines={1} />{/if}</span>
            <a class="u t-secondary" href={NAMES[a].own}>{NAMES[a].ownLabel}</a>
          </li>
        {/each}
      </ul>
      <p class="t-secondary muted">Change the cap and each app's budgets in <a class="u" href="/research/platform/settings#daily-budget">Settings</a>; Meme Desk's AI line is in its <a class="u" href="/research/platform/settings#meme">segment</a>.</p>
    </section>
  {/snippet}
  {#snippet inspector()}<Inspector open={false} kind="App" />{/snippet}
</Screen>

<style>
  .muted { color: var(--fg-muted); }
  .top { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 340px), 1fr)); gap: var(--size-4); }
  .cell { display: grid; gap: var(--size-2); align-content: start; padding: var(--size-4); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); min-width: 0; }
  .block { display: grid; gap: var(--size-3); min-width: 0; }
  .rows { margin: 0; padding: 0; list-style: none; display: grid; }
  .row { display: grid; grid-template-columns: minmax(140px, 1fr) minmax(0, 2fr) minmax(120px, 1fr) auto; align-items: center; gap: var(--size-4); padding: var(--size-3) var(--size-2); border-bottom: 1px solid var(--border-subtle); }
  .row.focus { background: var(--bg-element); box-shadow: inset 2px 0 0 var(--fg); }
  @media (width < 1024px) { .row { grid-template-columns: minmax(0, 1fr); gap: var(--size-2); } }
  .who { display: inline-flex; align-items: center; gap: var(--size-2); min-width: 0; }
  .mark { display: grid; place-items: center; width: var(--size-8); height: var(--size-8); border: 1px solid var(--border); border-radius: var(--radius-md); }
  .figs { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-3); margin: 0; }
  .figs div { display: grid; gap: 2px; min-width: 0; }
  .figs dt { color: var(--fg-muted); }
  .figs dd { margin: 0; font-variant-numeric: tabular-nums; }
  .spark { min-width: 0; }
  .u { color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; }
  .u:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
</style>
