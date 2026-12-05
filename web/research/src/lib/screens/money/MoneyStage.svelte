<!--
  MoneyStage: the centre of the Money screen (docs/design/interaction-feel.md; wireframe docs/design/wireframes/
  money.md). Tabs over the stage switch the view: 7 days, 30 days, or by AI service; Left and Right on the tabs move
  between them and the stage turns the way you went (outgoing slides out that side, incoming arrives with a slight
  overshoot). Beside the plot, a rail of round tools: previous day, next day, today, close look (narrows the AI
  sessions table to the day) and focus (F; Escape leaves). The detail panel reads the day cursor (or the service
  cursor) and swaps in reading order: out together, then one child at a time 45 ms apart. A caption in the stage's
  own voice sits under the plot, and a hint names the gestures once, fading after the first touch (remembered per
  browser). Every figure is the server's; the screen never adds ledger values.
  Props: tab and cursor (bindable, so focus mode keeps them), days (30 UTC days oldest first), dayService and dayJob (ledger rows by day and AI service or job), services
  (30-day rows by AI service), recon (bill check rows), providers, budget, selected (bindable day), focus
  (bindable), onlook (close look on a day).
-->
<script lang="ts" module>
  export type Tab = '7' | '30' | 'service';
</script>

<script lang="ts">
  import { onMount } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import type { LedgerRow, ReconRow, Provider } from '#lib/api';
  import CostTip from '#lib/components/tips/CostTip.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import { formatUsd } from '#lib/money';
  import SpendChart, { type Day } from './SpendChart.svelte';
  import RailButton from '#lib/components/RailButton.svelte';
  import { turnIn, turnOut, staggerIn } from '#lib/motion/stage';
  import { long, short, today as todayOf } from './days';
  import { service, job, billWord, serviceState } from './words';

  let { days, dayService, dayJob, services, recon, providers, budget, selected = $bindable(null), focus = $bindable(false), tab = $bindable('30'), cursor = $bindable(null), onlook }: {
    days: Day[]; dayService: LedgerRow[]; dayJob: LedgerRow[]; services: LedgerRow[]; recon: ReconRow[]; providers: Provider[];
    budget: string | null; selected?: string | null; focus?: boolean; tab?: Tab; cursor?: string | null; onlook: (day: string) => void;
  } = $props();

  const desk = new MediaQuery('(width >= 1024px)', true);
  const TABS: { id: Tab; label: string }[] = [{ id: '7', label: '7 days' }, { id: '30', label: '30 days' }, { id: 'service', label: 'By AI service' }];
  let dir = $state(1);
  let tabSet = $state(false);
  $effect(() => { if (!tabSet && !desk.current) { tab = '7'; } });
  function setTab(t: Tab) {
    if (t === tab) return;
    dir = TABS.findIndex((x) => x.id === t) > TABS.findIndex((x) => x.id === tab) ? 1 : -1;
    tab = t; tabSet = true; seen();
  }
  function tabKey(e: KeyboardEvent) {
    const i = TABS.findIndex((x) => x.id === tab);
    const to = e.key === 'ArrowRight' ? (i + 1) % TABS.length : e.key === 'ArrowLeft' ? (i - 1 + TABS.length) % TABS.length : e.key === 'Home' ? 0 : e.key === 'End' ? TABS.length - 1 : -1;
    if (to < 0) return;
    e.preventDefault();
    setTab(TABS[to].id);
    document.getElementById(`money-tab-${TABS[to].id}`)?.focus();
  }

  const shown = $derived(tab === '7' ? days.slice(-7) : days);
  const today = todayOf();
  const lastSpent = $derived([...days].reverse().find((d) => d.cost !== null)?.day ?? today);
  $effect(() => { if (cursor === null || !days.some((d) => d.day === cursor)) cursor = days.find((d) => d.day === today)?.cost ? today : lastSpent; });
  $effect(() => { if (tab === '7' && cursor && !shown.some((d) => d.day === cursor)) cursor = shown[shown.length - 1]?.day ?? null; });
  const cursorDay = $derived(days.find((d) => d.day === cursor) ?? null);
  /** Which way the detail panel turns: +1 when the cursor moved to a later day (or a lower service), -1 back. */
  let pdir = $state(1);
  let lastCursor: string | null = null;
  $effect.pre(() => { const c = cursor; if (lastCursor !== null && c !== null) pdir = c > lastCursor ? 1 : -1; lastCursor = c; });
  function step(n: number) {
    const i = shown.findIndex((d) => d.day === cursor);
    cursor = shown[Math.max(0, Math.min(shown.length - 1, (i < 0 ? shown.length - 1 : i) + n))]?.day ?? cursor;
    seen();
  }

  // By AI service: one bar row per service for the 30 days; its own cursor.
  const svcRows = $derived([...services].sort((a, b) => Number(b.cost_usd) - Number(a.cost_usd)));
  const svcMax = $derived(Math.max(0, ...svcRows.map((r) => Number(r.cost_usd))));
  let svc = $state<string | null>(null);
  $effect(() => { if (!svc || !svcRows.some((r) => r.provider === svc)) svc = svcRows[0]?.provider ?? null; });
  function svcKey(e: KeyboardEvent) {
    const i = svcRows.findIndex((r) => r.provider === svc);
    const to = e.key === 'ArrowDown' || e.key === 'ArrowRight' ? i + 1 : e.key === 'ArrowUp' || e.key === 'ArrowLeft' ? i - 1 : null;
    if (to === null) return;
    e.preventDefault(); seen();
    svc = svcRows[Math.max(0, Math.min(svcRows.length - 1, to))]?.provider ?? svc;
  }

  // The detail panel's facts for the cursor.
  const dayServices = $derived(dayService.filter((r) => r.day === cursor).sort((a, b) => Number(b.cost_usd) - Number(a.cost_usd)));
  const dayJobs = $derived(dayJob.filter((r) => r.day === cursor).sort((a, b) => Number(b.cost_usd) - Number(a.cost_usd)).slice(0, 4));
  const dayBills = $derived(recon.filter((r) => r.day_utc === cursor));
  const barMax = (rows: LedgerRow[]) => Math.max(0, ...rows.map((r) => Number(r.cost_usd)));
  const svcRow = $derived(svcRows.find((r) => r.provider === svc) ?? null);
  const svcDays = $derived(dayService.filter((r) => r.provider === svc && Number(r.cost_usd) > 0).sort((a, b) => Number(b.cost_usd) - Number(a.cost_usd)).slice(0, 5));
  const svcState = $derived.by(() => { const p = providers.find((x) => x.provider === svc); return p ? serviceState(p) : null; });

  // The caption, in the stage's own voice, from the window's own figures.
  const caption = $derived.by(() => {
    if (tab === 'service') {
      if (!svcRows.length) return 'No AI service charged anything in the last 30 days.';
      const top = svcRows[0];
      return `${service(top.provider)} carried the most over 30 days, ${formatUsd(top.cost_usd)} across ${top.calls} calls.`;
    }
    const spent = shown.filter((d) => d.cost !== null);
    if (!spent.length) return `Nothing was spent in the last ${shown.length} days.`;
    const peak = spent.reduce((a, b) => (Number(b.cost) > Number(a.cost) ? b : a));
    const t = shown.find((d) => d.day === today);
    return `Spending peaked on ${long(peak.day).slice(0, -5)} at ${formatUsd(peak.cost)}; ${t?.cost ? `today is ${formatUsd(t.cost)} so far` : 'nothing yet today'}, against ${budget ? formatUsd(budget) : 'no'} a day.`;
  });

  // The hint: shown until the first touch, then fades; remembered in this browser.
  let hint = $state(false);
  onMount(() => { try { hint = localStorage.getItem('mandate.hint.money') !== 'seen'; } catch { hint = true; } });
  function seen() { if (!hint) return; hint = false; try { localStorage.setItem('mandate.hint.money', 'seen'); } catch { /* private window */ } }

  // Focus mode: Escape leaves; F toggles from anywhere on the page (not inside a field).
  $effect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      if (t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName))) return;
      if (e.key === 'Escape' && focus && !document.querySelector('dialog[open]')) { e.stopPropagation(); focus = false; }
      else if ((e.key === 'f' || e.key === 'F') && !e.metaKey && !e.ctrlKey && !e.altKey && !document.querySelector('[role="dialog"], dialog[open]')) { focus = !focus; seen(); }
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  });
</script>

<div class="stage" data-component="MoneyStage" data-focus={focus ? 'true' : undefined} data-tab={tab}>
  <div class="tabs" role="tablist" aria-label="Spend view" tabindex="-1">
    {#each TABS as t (t.id)}
      <button type="button" role="tab" id={`money-tab-${t.id}`} class="tab" aria-selected={tab === t.id} aria-controls="money-stage-view" tabindex={tab === t.id ? 0 : -1}
        onclick={() => setTab(t.id)} onkeydown={tabKey}>{t.label}</button>
    {/each}
  </div>

  <div class="body">
    <div class="rail" role="toolbar" aria-label="Stage tools" aria-orientation={desk.current ? 'vertical' : 'horizontal'}>
      {#if tab !== 'service'}
        <RailButton glyph="chevron-right" flip label="Previous day" tip="Move the cursor one day back" kbd="Left" side={desk.current ? 'right' : 'bottom'} onclick={() => step(-1)} />
        <RailButton glyph="chevron-right" label="Next day" tip="Move the cursor one day on" kbd="Right" side={desk.current ? 'right' : 'bottom'} onclick={() => step(1)} />
        <RailButton glyph="circle-dot" label="Today" tip="Put the cursor on today" side={desk.current ? 'right' : 'bottom'} onclick={() => { cursor = today; seen(); }} />
        <RailButton glyph="search" label="Close look" tip="Show only this day's AI sessions below" side={desk.current ? 'right' : 'bottom'} onclick={() => { if (cursor) onlook(cursor); }} />
      {/if}
      {#if desk.current}<RailButton glyph="square" label="Focus" tip={focus ? 'Leave focus' : 'Study the chart without the rest of the page'} kbd="F" pressed={focus} onclick={() => { focus = !focus; seen(); }} />{/if}
    </div>

    <div class="view-wrap" id="money-stage-view" role="tabpanel" aria-labelledby={`money-tab-${tab}`}>
      {#key tab}
        <div class="view" in:turnIn={{ dir }} out:turnOut={{ dir }}>
          {#if tab === 'service'}
            <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
            <ul class="svc" tabindex="0" aria-label="Spend by AI service, 30 UTC days. Up and Down move between services." onkeydown={svcKey}>
              {#each svcRows as r (r.provider)}
                <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
                <li data-active={svc === r.provider ? 'true' : undefined} onmouseenter={() => { svc = r.provider ?? null; seen(); }} onclick={() => (svc = r.provider ?? null)}>
                  <span class="svc-name">{service(r.provider)}</span>
                  <span class="svc-track"><i style:transform="scaleX({svcMax > 0 ? Number(r.cost_usd) / svcMax : 0})"></i></span>
                  <span class="t-data">{formatUsd(r.cost_usd)}</span>
                </li>
              {/each}
              {#if !svcRows.length}<li class="t-secondary muted">No spend in the last 30 days.</li>{/if}
            </ul>
          {:else}
            <SpendChart days={shown} {budget} bind:cursor bind:selected height={focus ? 280 : desk.current ? 184 : 150} oninteract={seen} />
          {/if}
        </div>
      {/key}
      <p class="t-secondary caption" data-caption>{caption}</p>
      {#if hint}<p class="t-caption hint" data-hint>{tab === 'service' ? 'Hover or use Up and Down to read a service.' : 'Hover the chart, or focus it and use Left and Right, to read a day.'}{desk.current ? ' F for focus.' : ''}</p>{/if}
    </div>

    <aside class="detail" id="money-day-detail" aria-live="polite" aria-label="Detail">
      <div class="panes">
        {#if tab === 'service'}
          {#key svc}
            <div class="pane">
              {#if svcRow}
                <p class="t-label k" in:staggerIn={{ i: 0 }} out:turnOut={{ dir: pdir }}>{service(svcRow.provider)} · last 30 UTC days</p>
                <p class="fig" in:staggerIn={{ i: 1 }} out:turnOut={{ dir: pdir }}><CostTip cost={{ cost_usd: svcRow.cost_usd, calls: svcRow.calls, unpriced_calls: svcRow.unpriced_calls, scope: 'last 30 UTC days' }} type="t-tile" /></p>
                <p class="t-secondary muted" in:staggerIn={{ i: 2 }} out:turnOut={{ dir: pdir }}>{svcRow.calls} calls, {svcRow.runs} AI sessions{svcState ? `. ${svcState.word} now.` : '.'}</p>
                <div class="grp" in:staggerIn={{ i: 3 }} out:turnOut={{ dir: pdir }}>
                  <p class="t-label k">Busiest days</p>
                  {#each svcDays as d (d.day)}
                    <p class="line"><span>{short(d.day!)}</span><span class="t-data">{formatUsd(d.cost_usd)}</span></p>
                  {:else}<p class="t-secondary muted">No priced day yet.</p>{/each}
                </div>
              {/if}
            </div>
          {/key}
        {:else}
          {#key cursor}
            <div class="pane">
              {#if cursorDay}
                <p class="t-label k" in:staggerIn={{ i: 0 }} out:turnOut={{ dir: pdir }}>{long(cursorDay.day)}{cursorDay.day === today ? ' · today' : ''}</p>
                <p class="fig" in:staggerIn={{ i: 1 }} out:turnOut={{ dir: pdir }}>
                  {#if cursorDay.cost !== null}<CostTip cost={{ cost_usd: cursorDay.cost, calls: cursorDay.calls, unpriced_calls: cursorDay.unpriced, scope: `UTC day ${cursorDay.day}` }} type="t-tile" data-day-total={cursorDay.day} />
                  {:else}<span class="t-tile na">$0.000</span>{/if}
                </p>
                <p class="t-secondary muted" in:staggerIn={{ i: 2 }} out:turnOut={{ dir: pdir }}>
                  {#if cursorDay.cost === null}No spend recorded on this day.{:else}{cursorDay.calls} calls, {cursorDay.runs} AI sessions{cursorDay.unpriced ? `, ${cursorDay.unpriced} with no price yet` : ''}.{/if}
                </p>
                {#if dayServices.length}
                  <div class="grp" in:staggerIn={{ i: 3 }} out:turnOut={{ dir: pdir }}>
                    <p class="t-label k">By AI service</p>
                    {#each dayServices as r (r.provider)}
                      <p class="bar-line"><span>{service(r.provider)}</span><span class="mini"><i style:transform="scaleX({barMax(dayServices) > 0 ? Number(r.cost_usd) / barMax(dayServices) : 0})"></i></span><span class="t-data">{formatUsd(r.cost_usd)}</span></p>
                    {/each}
                  </div>
                {/if}
                {#if dayJobs.length}
                  <div class="grp" in:staggerIn={{ i: 4 }} out:turnOut={{ dir: pdir }}>
                    <p class="t-label k">By job</p>
                    {#each dayJobs as r (r.kind)}
                      <p class="bar-line"><span>{job(r.kind)}</span><span class="mini"><i style:transform="scaleX({barMax(dayJobs) > 0 ? Number(r.cost_usd) / barMax(dayJobs) : 0})"></i></span><span class="t-data">{formatUsd(r.cost_usd)}</span></p>
                    {/each}
                  </div>
                {/if}
                {#if dayBills.length}
                  <div class="grp" in:staggerIn={{ i: 5 }} out:turnOut={{ dir: pdir }}>
                    <p class="t-label k">Against the bills</p>
                    {#each dayBills as b (b.provider)}
                      {@const w = billWord(b, formatUsd)}
                      <p class="line"><span>{service(b.provider)}</span><span class="word" data-tone={w.tone}><Glyph name={w.glyph} />{w.word}</span></p>
                    {/each}
                  </div>
                {/if}
                {#if cursorDay.cost !== null}
                  <button type="button" class="link t-secondary look" in:staggerIn={{ i: 5 }} out:turnOut={{ dir: pdir }} onclick={() => onlook(cursorDay.day)}>See this day's {cursorDay.runs} AI sessions</button>
                {/if}
              {/if}
            </div>
          {/key}
        {/if}
      </div>
    </aside>
  </div>
</div>

<style>
  .stage { display: grid; gap: var(--size-3); padding-top: var(--size-3); }
  .muted { color: var(--fg-muted); }
  .tabs { display: flex; gap: var(--size-5); border-bottom: 1px solid var(--border-subtle); }
  .tab { position: relative; height: var(--size-8); padding: 0; border: 0; background: none; color: var(--fg-muted); font: inherit; font-size: var(--text-secondary); font-weight: 500; cursor: pointer; }
  .tab[aria-selected="true"] { color: var(--fg); }
  .tab[aria-selected="true"]::after { content: ""; position: absolute; left: 0; right: 0; bottom: -1px; height: 2px; background: var(--fg); }
  @media (hover: hover) { .tab:hover { color: var(--fg); } }
  .tab:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; border-radius: var(--radius-md); }
  .body { display: grid; grid-template-columns: 38px minmax(0, 1fr) 300px; column-gap: var(--size-5); align-items: start; }
  .rail { display: grid; gap: var(--size-2); padding-top: var(--size-6); }
  .view-wrap { display: grid; min-width: 0; }
  .view { grid-area: 1 / 1; min-width: 0; }
  .caption { grid-row: 2; margin: var(--size-2) 0 0; padding-left: 64px; }
  .hint { grid-row: 3; margin: var(--size-1) 0 0; padding-left: 64px; color: var(--fg-muted); }
  .detail { min-width: 0; padding-top: var(--size-6); border-left: 1px solid var(--border-subtle); padding-left: var(--size-5); align-self: stretch; }
  .panes { display: grid; }
  .pane { grid-area: 1 / 1; display: grid; gap: var(--size-2); align-content: start; min-width: 0; }
  .pane p { margin: 0; }
  .k { color: var(--fg-muted); }
  .fig { min-height: var(--text-h1-lh); }
  .na { color: var(--fg-muted); }
  .grp { display: grid; gap: 4px; padding-top: var(--size-2); border-top: 1px solid var(--border-subtle); }
  .line, .bar-line { display: grid; grid-template-columns: minmax(0, 1fr) auto; column-gap: var(--size-3); align-items: center; font-size: var(--text-secondary); line-height: var(--text-secondary-lh); }
  .bar-line { grid-template-columns: minmax(0, 1fr) 40px 52px; }
  .bar-line > span:first-child, .line > span:first-child { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .bar-line .t-data { text-align: right; }
  .mini { position: relative; height: 6px; background: var(--border-subtle); }
  .mini i { position: absolute; inset: 0; background: var(--fg); transform-origin: left; }
  .word { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; }
  .word[data-tone="success"] { color: var(--fg-success); } .word[data-tone="warning"] { color: var(--fg-warning); }
  .word[data-tone="danger"] { color: var(--fg-danger); } .word[data-tone="muted"] { color: var(--fg-muted); }
  .look { justify-self: start; margin-top: var(--size-1); background: none; border: 0; padding: 0; color: var(--fg); cursor: pointer; }
  .svc { margin: 0; padding: var(--size-6) 0 0; list-style: none; outline: none; border-radius: var(--radius-md); }
  .svc:focus-visible { outline: 2px solid var(--ring); outline-offset: 4px; }
  .svc li { position: relative; cursor: pointer; display: grid; grid-template-columns: 120px minmax(0, 1fr) 72px; column-gap: var(--size-4); align-items: center; min-height: 44px; border-bottom: 1px solid var(--border-subtle); }
  .svc li::before { content: ""; position: absolute; inset: 0; background: var(--fg); opacity: 0; pointer-events: none; }
  .svc li[data-active="true"]::before { opacity: var(--layer-hover); }
  .svc li[data-active="true"] .svc-track i { background: var(--chart-5); }
  .svc-name { font-weight: 500; }
  .svc-track { position: relative; height: 12px; }
  .svc-track i { position: absolute; inset: 0; background: var(--fg); transform-origin: left; }
  .svc .t-data { text-align: right; }
  .stage[data-focus="true"] .body { grid-template-columns: 38px minmax(0, 1fr) 340px; }
  @media (width < 1024px) {
    .body { grid-template-columns: minmax(0, 1fr); row-gap: var(--size-3); }
    .rail { display: flex; padding-top: 0; }
    .caption, .hint { padding-left: 0; }
    .detail { border-left: 0; padding-left: 0; padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); }
    .svc li { grid-template-columns: 96px minmax(0, 1fr) 64px; }
  }
</style>
