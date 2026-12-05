<!--
  ValueStage: the Portfolio screen's centre (docs/design/wireframes/portfolio.md; interaction-feel, the stage you
  scrub). The book's value per UTC day as the engraved BookCurve, large, with the dashed line for what was put in.
  Tabs over it pick the window (7 days to all) and turn the stage the way you went; a segmented lens narrows it to
  one asset class. Beside the plot a rail of round tools: previous and next day, latest, refresh prices, and focus
  (F; Escape leaves). Hovering the curve, or focusing it and pressing Left and Right (Home, End), moves a cursor; the
  detail panel reads the cursor day and swaps in reading order. One caption in the stage's own voice, and a hint that
  fades after the first touch (remembered per browser). Idle life: after 1.8 s still the end dot breathes.
  Breakdown (15 Oct 2026): a second segmented control on the bar turns the stage from Total (the engraved curve,
  the default) to By asset (BookStack: the top six holdings by the newest value plus Other, stacked); the switch
  crossfades. In both views the day detail lists each holding on the cursor day, largest first with cash and
  currency last: its value, its share of the book as a figure and a bar, its gain against what went in, and "last
  priced" when its price was carried forward. Hovering a band lights its row, and hovering a row lights its band.
  Props: days (daily points oldest first, from the server, each with its per asset rows), lens (bindable ALL,
  crypto, stock, fx), lenses (the classes this book holds), order (the book's subject ids largest first, so a
  holding keeps its shade across windows and lenses), view (bindable total or asset), focus (bindable), refreshing
  (a price refresh is running), refreshNote (its last line), onrefresh.
-->
<script lang="ts" module>
  export type Range = '7' | '30' | '90' | '365' | 'all';
  export type View = 'total' | 'asset';
</script>

<script lang="ts">
  import { onMount } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import BookCurve from '#lib/components/desk/BookCurve.svelte';
  import BookStack from './BookStack.svelte';
  import { bands, rows, shadeOf } from './breakdown';
  import { motion } from '#lib/motion.svelte';
  import { cubicInOut } from 'svelte/easing';
  import RailButton from '#lib/components/RailButton.svelte';
  import Segmented from '#lib/screens/settings/controls/Segmented.svelte';
  import { swapIn, swapOut, viewIn, viewOut } from '#lib/motion/choreo';
  import { reveal } from '#lib/motion/reveal';
  import { sample, type BookDay } from './query';
  import { dollars, pct, longDay, day as shortDay, KIND } from './words';

  let { days, lens = $bindable('ALL'), lenses, order = [], view = $bindable('total'), focus = $bindable(false), refreshing = false, refreshNote = '', onrefresh }: {
    days: BookDay[]; lens?: string; lenses: string[]; order?: string[]; view?: View; focus?: boolean; refreshing?: boolean; refreshNote?: string; onrefresh: () => void;
  } = $props();

  const desk = new MediaQuery('(width >= 1024px)', true);
  const RANGES: { id: Range; label: string; days: number | null }[] = [
    { id: '7', label: '7 days', days: 7 }, { id: '30', label: '30 days', days: 30 }, { id: '90', label: '90 days', days: 90 },
    { id: '365', label: '1 year', days: 365 }, { id: 'all', label: 'All', days: null },
  ];
  let range = $state<Range>('90');
  let dir = $state(1);
  function setRange(r: Range) {
    if (r === range) return;
    dir = RANGES.findIndex((x) => x.id === r) > RANGES.findIndex((x) => x.id === range) ? 1 : -1;
    range = r; cursor = null; seen();
  }
  function rangeKey(e: KeyboardEvent) {
    const i = RANGES.findIndex((x) => x.id === range);
    const to = e.key === 'ArrowRight' ? (i + 1) % RANGES.length : e.key === 'ArrowLeft' ? (i - 1 + RANGES.length) % RANGES.length : e.key === 'Home' ? 0 : e.key === 'End' ? RANGES.length - 1 : -1;
    if (to < 0) return;
    e.preventDefault();
    setRange(RANGES[to].id);
    document.getElementById(`pf-range-${RANGES[to].id}`)?.focus();
  }

  // The window counts back from the newest point, not from the clock, so the stage and its caption always agree.
  const shown = $derived.by(() => {
    const n = RANGES.find((r) => r.id === range)?.days ?? null;
    if (!days.length || n === null) return sample(days, 180);
    const end = Date.parse(days[days.length - 1].date);
    return sample(days.filter((d) => end - Date.parse(d.date) < n * 86_400_000), 180);
  });
  let cursor = $state<number | null>(null);
  const at = $derived(cursor !== null && cursor < shown.length ? cursor : shown.length - 1);
  const pt = $derived(shown[at] ?? null);
  const first = $derived(shown[0] ?? null);
  function step(n: number) { if (!shown.length) return; cursor = Math.max(0, Math.min(shown.length - 1, at + n)); seen(); }

  let plot = $state<HTMLDivElement>();
  function move(e: PointerEvent) {
    if (!plot || shown.length < 2) return;
    const r = plot.getBoundingClientRect();
    cursor = Math.round(Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)) * (shown.length - 1));
    seen(); wake();
  }
  function key(e: KeyboardEvent) {
    const m: Record<string, () => void> = { ArrowLeft: () => step(-1), ArrowRight: () => step(1), Home: () => { cursor = 0; }, End: () => { cursor = null; } };
    if (!m[e.key]) return;
    e.preventDefault(); m[e.key](); seen(); wake();
  }

  // The breakdown: bands for the window shown, the cursor day's rows, and the band (or row) the pointer is on.
  const hasAssets = $derived(days.some((d) => d.assets?.length));
  const bandList = $derived(bands(shown, order));
  const stacked = $derived(view === 'asset' && bandList.length > 0);
  const dayRows = $derived(rows(pt, bandList));
  const bandOf = $derived(new Map(bandList.map((b) => [b.key, b])));
  let hot = $state<string | null>(null);
  const VIEWS: { value: View; label: string }[] = [{ value: 'total', label: 'Total' }, { value: 'asset', label: 'By asset' }];
  /** The view switch: the old chart fades out as the new one fades in over it; under reduced motion a short fade. */
  function cross(_node: Element) { return { duration: motion.reduced ? 120 : 280, easing: cubicInOut, css: (t: number) => `opacity: ${t}` }; }
  const sharePct = (v: number) => `${(Math.max(0, v) * 100).toFixed(1)}%`;

  const gain = (d: BookDay) => d.value - d.invested;
  const gainPct = (d: BookDay) => (d.invested > 0 ? (gain(d) / d.invested) * 100 : 0);
  const caption = $derived.by(() => {
    if (shown.length < 2 || !first || !pt) return 'One day of history so far; the curve grows with each price refresh.';
    const last = shown[shown.length - 1];
    const moved = last.value - first.value;
    const put = last.invested - first.invested;
    const lbl = RANGES.find((r) => r.id === range)!;
    const span = lbl.days === null ? `since ${shortDay(first.date)}` : `over ${lbl.label}`;
    const added = Math.abs(put) >= 1 ? ` while ${dollars(Math.abs(put))} was ${put > 0 ? 'added' : 'taken out'}` : ' with nothing added';
    return `${moved >= 0 ? 'Up' : 'Down'} ${dollars(Math.abs(moved))} ${span}${added}; ${gain(last) >= 0 ? 'ahead of' : 'behind'} what went in by ${dollars(Math.abs(gain(last)))}.`;
  });

  // The hint: shown until the first touch, then fades; remembered in this browser.
  let hint = $state(false);
  onMount(() => { try { hint = localStorage.getItem('mandate.hint.portfolio') !== 'seen'; } catch { hint = true; } });
  function seen() { if (!hint) return; hint = false; try { localStorage.setItem('mandate.hint.portfolio', 'seen'); } catch { /* private window */ } }

  // Idle life: after 1.8 s with no input the end dot breathes (CSS, off under reduced motion); any input stops it.
  let idle = $state(false);
  let t: ReturnType<typeof setTimeout> | undefined;
  function wake() { idle = false; clearTimeout(t); t = setTimeout(() => (idle = true), 1800); }
  onMount(() => { wake(); return () => clearTimeout(t); });

  // Focus mode: Escape leaves; F toggles from anywhere on the page (not inside a field or a dialog).
  $effect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement | null;
      if (el && (el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName))) return;
      if (e.key === 'Escape' && focus) { e.stopPropagation(); focus = false; }
      else if ((e.key === 'f' || e.key === 'F') && !e.metaKey && !e.ctrlKey && !e.altKey && desk.current && !document.querySelector('[role="dialog"], [role="alertdialog"], dialog[open]')) { focus = !focus; seen(); }
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  });

  const lensOptions = $derived([{ value: 'ALL', label: 'Everything' }, ...lenses.map((l) => ({ value: l, label: KIND[l] ?? l }))]);
</script>

<div class="stage" data-component="ValueStage" data-focus={focus ? 'true' : undefined} data-idle={idle ? 'true' : undefined} {@attach reveal(0)}>
  <div class="bar">
    <div class="tabs" role="tablist" aria-label="Time window" tabindex="-1">
      {#each RANGES as r (r.id)}
        <button type="button" role="tab" id={`pf-range-${r.id}`} class="tab" aria-selected={range === r.id} aria-controls="pf-stage-view" tabindex={range === r.id ? 0 : -1}
          onclick={() => setRange(r.id)} onkeydown={rangeKey}>{r.label}</button>
      {/each}
    </div>
    <div class="controls">
      {#if hasAssets}<Segmented options={VIEWS} bind:value={view} label="How the curve is drawn" onchange={() => { hot = null; seen(); }} />{/if}
      {#if lenses.length > 1}<Segmented options={lensOptions} bind:value={lens} label="Which assets the curve counts" onchange={() => { cursor = null; hot = null; seen(); }} />{/if}
    </div>
  </div>

  <div class="body">
    <div class="rail" role="toolbar" aria-label="Stage tools" aria-orientation={desk.current ? 'vertical' : 'horizontal'}>
      <RailButton glyph="chevron-right" flip label="Previous day" tip="Move the cursor one day back" kbd="Left" side={desk.current ? 'right' : 'bottom'} onclick={() => step(-1)} />
      <RailButton glyph="chevron-right" label="Next day" tip="Move the cursor one day on" kbd="Right" side={desk.current ? 'right' : 'bottom'} onclick={() => step(1)} />
      <RailButton glyph="circle-dot" label="Latest" tip="Put the cursor on the newest price" kbd="End" side={desk.current ? 'right' : 'bottom'} onclick={() => { cursor = null; seen(); }} />
      <RailButton glyph="rotate-cw" label={refreshing ? 'Refreshing prices' : 'Refresh prices'} tip={refreshing ? 'Prices are being fetched now' : 'Fetch every price now instead of waiting for the 30 minute refresh'} side={desk.current ? 'right' : 'bottom'} onclick={onrefresh} />
      {#if desk.current}<RailButton glyph="square" label="Focus" tip={focus ? 'Leave focus' : 'Study the curve without the rest of the page'} kbd="F" pressed={focus} onclick={() => { focus = !focus; seen(); }} />{/if}
    </div>

    <div class="view-wrap" id="pf-stage-view" role="tabpanel" aria-labelledby={`pf-range-${range}`}>
      {#key `${range}:${lens}`}
        <div class="view" in:viewIn={{ dir }} out:viewOut={{ dir }}>
          {#if shown.length >= 2}
            <div bind:this={plot} class="plot" role="slider" tabindex="0" data-plot
              aria-label="Book value by day. Left and Right move a day, Home and End jump to the ends."
              aria-valuemin={0} aria-valuemax={shown.length - 1} aria-valuenow={at}
              aria-valuetext={pt ? `${longDay(pt.date)}, worth ${dollars(pt.value)}, put in ${dollars(pt.invested)}` : ''}
              onpointermove={move} onpointerdown={move} onkeydown={key}>
              <div class="charts">
                {#key stacked}
                  <div class="chart" data-view={stacked ? 'asset' : 'total'} in:cross out:cross>
                    {#if stacked}
                      <BookStack points={shown} bands={bandList} height={focus ? 340 : desk.current ? 236 : 168} cursor={cursor === null ? null : at} {hot} onhot={(k) => (hot = k)} />
                    {:else}
                      <BookCurve points={shown} height={focus ? 340 : desk.current ? 236 : 168} cursor={cursor === null ? null : at} />
                    {/if}
                  </div>
                {/key}
              </div>
            </div>
            <p class="axis t-data" aria-hidden="true"><span>{shortDay(shown[0].date)}</span><span class="key">{#if stacked}<i class="k-ink"></i>total{:else}<i class="k-val"></i>value{/if} <i class="k-inv"></i>put in</span><span>{shortDay(shown[shown.length - 1].date)}</span></p>
            {#if stacked}
              <ul class="legend t-data" aria-label="Bands, bottom first" data-legend>
                {#each bandList as b (b.key)}
                  <li data-legend-band={b.key} data-lit={hot === null ? undefined : hot === b.key ? 'true' : 'false'} onpointerenter={() => (hot = b.key)} onpointerleave={() => (hot = null)}>
                    <i class="sw" data-shade={String(b.shade)} style:--sw={shadeOf(b)}></i>{b.label}
                  </li>
                {/each}
              </ul>
            {/if}
          {:else}
            <p class="t-secondary muted empty">Not enough days in this window to draw a curve yet.</p>
          {/if}
        </div>
      {/key}
      <p class="t-secondary caption" data-caption>{caption}</p>
      {#if refreshNote}<p class="t-caption muted note" role="status">{refreshNote}</p>{/if}
      {#if hint}<p class="t-caption hint" data-hint>Hover the curve, or focus it and use Left and Right, to read a day.{desk.current ? ' F for focus.' : ''}</p>{/if}
    </div>

    <aside class="detail" aria-live="polite" aria-label="Day detail" data-detail>
      <div class="panes">
        {#key pt?.date}
          <div class="pane">
            {#if pt}
              <p class="t-label k" in:swapIn={{ i: 0 }} out:swapOut>{longDay(pt.date)}{cursor === null ? ' · latest' : ''}</p>
              <p class="fig t-tile" in:swapIn={{ i: 1 }} out:swapOut>{dollars(pt.value)}</p>
              <p class="t-secondary muted" in:swapIn={{ i: 2 }} out:swapOut>worth, against {dollars(pt.invested)} put in</p>
              <div class="grp" in:swapIn={{ i: 3 }} out:swapOut>
                <p class="line"><span>On paper</span><span class="t-data" class:upc={gain(pt) >= 0} class:down={gain(pt) < 0}>{dollars(gain(pt), true)} ({pct(gainPct(pt))})</span></p>
                {#if first && first !== pt}<p class="line"><span>Since {shortDay(first.date)}</span><span class="t-data">{dollars(pt.value - first.value, true)}</span></p>{/if}
              </div>
              {#if dayRows.length}
                <ul class="rows" aria-label={`Each holding on ${longDay(pt.date)}`} data-rows in:swapIn={{ i: 4 }} out:swapOut>
                  {#each dayRows as r (r.key)}
                    {@const b = bandOf.get(r.band)}
                    <li class="row" data-row={r.key} data-class={r.assetClass} data-lit={hot === null ? undefined : hot === r.band ? 'true' : 'false'}
                      onpointerenter={() => (hot = r.band)} onpointerleave={() => (hot = null)}>
                      <span class="name">
                        {#if stacked && b}<i class="sw" data-shade={String(b.shade)} style:--sw={shadeOf(b)}></i>{/if}
                        <span class="tk">{r.ticker}</span>
                      </span>
                      <span class="t-data val">{dollars(r.value)}</span>
                      <i class="bar" aria-hidden="true"><b style:width={sharePct(r.share)}></b></i>
                      <span class="t-data share" data-share>{sharePct(r.share)}<span class="vh"> of the book</span></span>
                      <span class="t-data gain" class:upc={r.gain >= 0} class:down={r.gain < 0} data-gain>{dollars(r.gain, true)}{r.gainPct === null ? '' : ` (${pct(r.gainPct)})`}</span>
                      {#if r.lastPriced}<span class="t-caption stale" data-stale>last priced {shortDay(r.lastPriced)}</span>{/if}
                      {#if r.band === 'unlogged'}<span class="t-caption stale">the stored total holds more than the log explains</span>{/if}
                    </li>
                  {/each}
                </ul>
              {/if}
            {/if}
          </div>
        {/key}
      </div>
    </aside>
  </div>
</div>

<style>
  .stage { display: grid; gap: var(--size-3); padding-top: var(--size-3); }
  .muted { color: var(--fg-muted); }
  .bar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-3); border-bottom: 1px solid var(--border-subtle); }
  .tabs { display: flex; gap: var(--size-5); overflow-x: auto; scrollbar-width: none; }
  .tab { position: relative; height: var(--size-8); padding: 0; border: 0; background: none; color: var(--fg-muted); font: inherit; font-size: var(--text-secondary); font-weight: 500; white-space: nowrap; cursor: pointer; }
  .tab[aria-selected="true"] { color: var(--fg); }
  .tab[aria-selected="true"]::after { content: ""; position: absolute; left: 0; right: 0; bottom: 0; height: 2px; background: var(--fg); }
  @media (hover: hover) { .tab:hover { color: var(--fg); } }
  .tab:focus-visible { outline: 2px solid var(--ring); outline-offset: -2px; border-radius: var(--radius-md); }
  .controls { display: flex; flex-wrap: wrap; gap: var(--size-2); margin-bottom: var(--size-2); }
  .charts { display: grid; }
  .chart { grid-area: 1 / 1; min-width: 0; }
  .k-ink { width: 14px; border-top: 1.5px solid var(--fg); }
  .legend { display: flex; flex-wrap: wrap; gap: var(--size-1) var(--size-3); margin: 0; padding: 0; list-style: none; color: var(--fg-muted); font-size: var(--text-micro); }
  .legend li { display: inline-flex; align-items: center; gap: 6px; cursor: default; }
  .legend li[data-lit="true"] { color: var(--fg); }
  .sw { flex: none; width: 10px; height: 10px; border-radius: 2px; background: var(--sw); }
  .sw[data-shade="other"] { background: repeating-linear-gradient(45deg, var(--fg) 0 1px, transparent 1px 3px); opacity: 0.7; }
  .sw[data-shade="unlogged"] { opacity: 0.3; }
  .rows { display: grid; gap: 2px; margin: var(--size-1) 0 0; padding: var(--size-2) 0 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .row { position: relative; display: grid; grid-template-columns: minmax(0, 1fr) auto auto; align-items: center; column-gap: var(--size-2); row-gap: 1px; padding: 4px 6px; margin: 0 -6px; border-radius: var(--radius-md); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); }
  .row::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: var(--fg); opacity: 0; pointer-events: none; }
  .row[data-lit="true"]::after { opacity: var(--layer-hover); }
  .row[data-class="cash"], .row[data-class="fx"] { color: var(--fg-muted); }
  .row[data-class="unlogged"] { color: var(--fg-muted); }
  .name { grid-column: 1 / 3; display: inline-flex; align-items: center; gap: 6px; min-width: 0; }
  .tk { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 500; }
  .val { text-align: right; }
  .row .bar { display: block; height: 3px; border-radius: 2px; background: var(--border-subtle); overflow: hidden; }
  .row .bar b { display: block; height: 100%; background: var(--fg); }
  .share, .gain { font-size: var(--text-micro); }
  .share { color: var(--fg-muted); text-align: right; }
  .vh { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  .gain { text-align: right; }
  .stale { grid-column: 1 / -1; color: var(--fg-muted); }
  .body { display: grid; grid-template-columns: 38px minmax(0, 1fr) 248px; column-gap: var(--size-5); align-items: start; }
  .rail { display: grid; gap: var(--size-2); padding-top: var(--size-4); }
  .view-wrap { display: grid; min-width: 0; padding-top: var(--size-4); }
  .view { grid-area: 1 / 1; min-width: 0; display: grid; gap: var(--size-2); }
  .plot { position: relative; cursor: crosshair; border-radius: var(--radius-md); outline: none; touch-action: pan-y; }
  .plot:focus-visible { outline: 2px solid var(--ring); outline-offset: 6px; }
  .axis { display: flex; justify-content: space-between; gap: var(--size-3); margin: 0; color: var(--fg-muted); font-size: var(--text-micro); }
  .key { display: inline-flex; align-items: center; gap: 6px; }
  .k-val { width: 14px; border-top: 2px solid var(--fg); }
  .k-inv { width: 14px; margin-left: var(--size-2); border-top: 1px dashed var(--fg-muted); }
  .empty { margin: var(--size-6) 0; }
  .caption { margin: var(--size-2) 0 0; }
  .note, .hint { margin: var(--size-1) 0 0; color: var(--fg-muted); }
  .detail { min-width: 0; padding: var(--size-4) 0 0 var(--size-5); border-left: 1px solid var(--border-subtle); align-self: stretch; }
  .panes { display: grid; }
  .pane { grid-area: 1 / 1; display: grid; gap: var(--size-2); align-content: start; min-width: 0; }
  .pane p { margin: 0; }
  .k { color: var(--fg-muted); }
  .fig { min-height: var(--text-h1-lh); }
  .grp { display: grid; gap: 4px; padding-top: var(--size-2); border-top: 1px solid var(--border-subtle); }
  .line { display: grid; grid-template-columns: minmax(0, 1fr) auto; column-gap: var(--size-3); align-items: center; font-size: var(--text-secondary); line-height: var(--text-secondary-lh); }
  .upc { color: var(--fg-success); } .down { color: var(--fg-danger); }
  .stage[data-focus="true"] .body { grid-template-columns: 38px minmax(0, 1fr) 300px; }
  @media (prefers-reduced-motion: no-preference) {
    .stage[data-idle="true"] .plot :global(.dot) { animation: pf-breathe 2400ms ease-in-out infinite; }
  }
  @keyframes -global-pf-breathe { 50% { scale: 1.6; } }
  @media (width < 1024px) {
    .body { grid-template-columns: minmax(0, 1fr); row-gap: var(--size-3); }
    .rail { display: flex; padding-top: 0; order: 2; }
    .view-wrap { order: 1; padding-top: var(--size-2); }
    .detail { order: 3; border-left: 0; padding: var(--size-3) 0 0; border-top: 1px solid var(--border-subtle); }
  }
</style>
