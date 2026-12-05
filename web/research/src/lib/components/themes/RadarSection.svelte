<!--
  RadarSection: the trend radar on the Themes page (core/internal/themes/radar.go, no AI): what moves now and what may
  move next, in two columns. Now is a trend already running (strong over 30 days against its benchmark, broad, its
  share rising); Next is early and unconfirmed (strength picking up, breadth widening, small caps leading, volume or TVL
  before price, listings or pairs clustering), and says so on every card. Each card: the category or ETF, its figures
  (the median member's move over 30 and 7 days, the members up, volume against its month), every reason it is on the
  radar in the core's own sentence, the days seen as five cells (3 of 5 makes it persistent, the only kind that becomes
  a theme on its own), and Draft (open it as a theme the cheap model names; nothing is adopted) and Dismiss (30 days
  off the radar; the page asks first). A card already drafted links to its theme instead.
  Motion: the cards rise in once, staggered, and their seen cells fill; nothing moves under reduced motion, the
  console's Motion setting or keyboard arrival.
  Props: radar (the core's body; undefined while loading), error, pending (key to 'draft' | 'dismiss'), ondraft,
  ondismiss.
  Hooks: [data-component="RadarSection"], [data-radar-col="now"|"next"], [data-radar=<key>][data-kind][data-persistent],
  [data-radar-verb="draft"|"dismiss"], [data-seen] [data-cell][data-on], [data-radar-sig=<key>].
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import Button from '../Button.svelte';
  import BlockHead from '../BlockHead.svelte';
  import Skeleton from '../Skeleton.svelte';
  import { motion } from '#lib/motion.svelte';
  import { pct, type RadarBody, type RadarEntry } from '#lib/screens/themes/api';
  import { compactUsd } from '#lib/table/types';

  let { radar, error, pending = {}, ondraft, ondismiss }: {
    radar: RadarBody | undefined; error?: string; pending?: Record<string, 'draft' | 'dismiss'>;
    ondraft?: (e: RadarEntry) => void; ondismiss?: (e: RadarEntry) => void;
  } = $props();

  let moving = $state(false);
  onMount(() => { moving = !motion.reduced && document.documentElement.dataset.input !== 'keyboard'; });

  const cols = $derived([
    { key: 'now' as const, label: 'Now', meta: 'running: strong, broad, its share rising', rows: radar?.now ?? [] },
    { key: 'next' as const, label: 'Next', meta: 'early, unconfirmed: the signals before a move', rows: radar?.next ?? [] },
  ]);
  const meta = $derived(radar ? `no AI · read ${radar.day || 'not yet'} · ${radar.counts.persistent} seen on 3 of 5 days` : 'no AI');
  const dayWord = (d: string) => (d ? new Date(`${d}T00:00:00Z`).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' }) : '');
  const ratio = (v: number | undefined) => (v === undefined || v === null ? 'n/a' : `${v.toFixed(2).replace(/0$/, '')}x`);
  const perc = (v: number | undefined) => (v === undefined || v === null ? 'n/a' : `${Math.round(v)}%`);
  const bench = (e: RadarEntry) => e.evidence.benchmark || (e.market === 'stocks' ? 'SPY' : 'BTC');
</script>

<section class="radar" data-component="RadarSection" aria-labelledby="th-radar-h" data-moving={moving ? '' : undefined}>
  <BlockHead id="th-radar-h" label="Trend radar: now and next" {meta} />
  {#if !radar && error}
    <p class="t-secondary none" data-radar-error>The radar cannot be read right now: {error}</p>
  {:else if !radar}
    <Skeleton lines={4} />
  {:else}
    <div class="cols">
      {#each cols as c (c.key)}
        <div class="col" data-radar-col={c.key}>
          <h3 class="t-label ch"><span class="cw">{c.label}</span><span class="t-caption cm">{c.rows.length} · {c.meta}</span></h3>
          {#if c.rows.length}
            <ol class="cards">
              {#each c.rows as e, i (e.market + e.key)}
                {@const busy = pending[e.market + '|' + e.key]}
                <li class="card" data-radar={e.key} data-kind={e.kind} data-market={e.market} data-persistent={e.persistent ? 'true' : 'false'} style:--i={i}>
                  <div class="head">
                    {#if e.theme_slug}<a class="name" href={`/research/themes/${e.theme_slug}`}>{e.name}</a>{:else}<span class="name">{e.name}</span>{/if}
                    {#if e.market === 'stocks'}<span class="mk t-micro">Stocks</span>{/if}
                    {#if e.kind === 'next'}<span class="early t-micro" data-early>Early, unconfirmed</span>{/if}
                  </div>
                  <dl class="figs">
                    <div><dt class="t-caption">vs {bench(e)}, 30 days</dt><dd class="t-data">{pct(e.evidence.basket_30d)}</dd></div>
                    <div><dt class="t-caption">7 days</dt><dd class="t-data">{pct(e.evidence.basket_7d)}</dd></div>
                    <div><dt class="t-caption">members up</dt><dd class="t-data">{perc(e.evidence.breadth_30d)}</dd></div>
                    <div><dt class="t-caption">volume vs month</dt><dd class="t-data">{ratio(e.evidence.volume_ratio)}</dd></div>
                    {#if e.evidence.volume_usd}<div><dt class="t-caption">{e.market === 'stocks' ? 'ETF dollar volume' : 'volume, 24h'}</dt><dd class="t-data">{compactUsd(e.evidence.volume_usd)}</dd></div>{/if}
                  </dl>
                  <ul class="sigs">
                    {#each e.evidence.signals as s (s.key)}
                      <li data-radar-sig={s.key} data-side={s.side}><span class="t-label sl">{s.label}</span> <span class="t-secondary">{s.line}</span></li>
                    {/each}
                  </ul>
                  <div class="foot">
                    <span class="seen" data-seen={e.days_seen} role="img" aria-label={`Seen on ${e.days_seen} of the last 5 days${e.persistent ? '' : ', it needs 3 to become a theme on its own'}.`}>
                      {#each [0, 1, 2, 3, 4] as k (k)}<i data-cell data-on={k < e.days_seen ? '' : undefined} style:--k={k}></i>{/each}
                      <span class="t-caption sw" aria-hidden="true">{e.label}</span>
                    </span>
                    <span class="verbs">
                      {#if e.theme_id}
                        <span class="t-caption done" data-drafted>Drafted{#if e.theme_slug}: <a class="u" href={`/research/themes/${e.theme_slug}`}>open the theme</a>{/if}</span>
                      {:else}
                        {#if ondraft}<Button size="sm" variant="primary" glyph="sparkles" data-radar-verb="draft" pending={busy === 'draft'} pendingLabel="Drafting..." onclick={() => ondraft?.(e)}>Draft</Button>{/if}
                        {#if ondismiss}<Button size="sm" variant="neutral" glyph="x" data-radar-verb="dismiss" pending={busy === 'dismiss'} pendingLabel="Dismissing..." onclick={() => ondismiss?.(e)}>Dismiss</Button>{/if}
                      {/if}
                    </span>
                  </div>
                  <p class="t-caption day">Read {dayWord(e.day)}</p>
                </li>
              {/each}
            </ol>
          {:else}
            <p class="t-secondary none" data-radar-empty={c.key}>{c.key === 'now'
              ? 'Nothing running above the floors today.'
              : 'No early signal clears the floors today.'}</p>
          {/if}
        </div>
      {/each}
    </div>
    {#if radar.floors.length}<p class="t-caption floors" data-radar-floors>Floors: {radar.floors.join('; ')}.</p>{/if}
  {/if}
</section>

<style>
  .radar { display: grid; gap: var(--size-3); }
  .cols { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--size-6); }
  @media (width < 900px) { .cols { grid-template-columns: minmax(0, 1fr); gap: var(--size-8); } }
  .col { display: grid; align-content: start; gap: var(--size-3); min-width: 0; }
  .ch { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--size-1) var(--size-3); margin: 0; padding-bottom: var(--size-2); border-bottom: 2px solid var(--fg); }
  .cw { font-size: var(--text-body); line-height: var(--text-body-lh); font-weight: 500; letter-spacing: 0; text-transform: none; color: var(--fg); }
  .cm { color: var(--fg-muted); text-transform: none; letter-spacing: 0; }
  .cards { display: grid; gap: var(--size-4); margin: 0; padding: 0; list-style: none; }
  .card { display: grid; gap: var(--size-2); padding: var(--size-4); border: 1px solid var(--fg); border-radius: var(--radius-md); background: var(--bg-app); box-shadow: 4px 4px 0 var(--card-shadow); min-width: 0; }
  .card[data-kind="next"] { border-style: dashed; box-shadow: none; }
  .head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-1) var(--size-2); }
  .name { font-weight: 500; font-size: var(--text-body); line-height: var(--text-body-lh); color: var(--fg); text-decoration: none; overflow-wrap: anywhere; }
  a.name:hover, a.name:focus-visible { text-decoration: underline 1px; text-underline-offset: 4px; }
  .mk { padding: 2px 6px; border-radius: var(--radius-pill); background: var(--fg); color: var(--bg-app); text-transform: uppercase; letter-spacing: var(--tracking-label); }
  .early { padding: 2px 6px; border-radius: var(--radius-pill); box-shadow: inset 0 0 0 1px var(--border-info); color: var(--fg-info-strong); text-transform: uppercase; letter-spacing: var(--tracking-label); }
  .figs { display: flex; flex-wrap: wrap; gap: var(--size-1) var(--size-5); margin: 0; }
  .figs div { display: grid; gap: 1px; }
  .figs dt { color: var(--fg-muted); }
  .figs dd { margin: 0; }
  .sigs { display: grid; gap: var(--size-1); margin: 0; padding: 0; list-style: none; }
  .sigs li { padding-left: var(--size-2); border-left: 2px solid var(--fg); text-wrap: pretty; }
  .sigs li[data-side="next"] { border-left-style: dashed; }
  .sl { color: var(--fg); }
  .foot { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-2) var(--size-3); }
  .seen { display: inline-flex; align-items: center; gap: 3px; }
  .seen i { width: 10px; height: 10px; border-radius: 2px; box-shadow: inset 0 0 0 1px var(--border-strong); }
  .seen i[data-on] { background: var(--fg); box-shadow: none; }
  .sw { margin-left: var(--size-2); color: var(--fg-muted); }
  .verbs { display: inline-flex; flex-wrap: wrap; gap: var(--size-2); }
  .done { color: var(--fg-muted); }
  .day { margin: 0; color: var(--fg-muted); }
  .none { margin: 0; color: var(--fg-muted); }
  .floors { margin: 0; color: var(--fg-muted); max-width: 90ch; }
  @media (prefers-reduced-motion: no-preference) {
    .radar[data-moving] .card { animation: thm-radar-rise 520ms var(--ease-enter) both; animation-delay: calc(min(var(--i), 6) * 70ms); }
    .radar[data-moving] .seen i[data-on] { animation: thm-seen-fill 360ms var(--ease-enter) both; animation-delay: calc(240ms + var(--k) * 60ms); }
  }
  @keyframes -global-thm-radar-rise { from { opacity: 0; transform: perspective(1200px) translateY(24px) rotateX(5deg); } to { opacity: 1; transform: none; } }
  @keyframes -global-thm-seen-fill { from { opacity: 0; scale: 0.2; } to { opacity: 1; scale: 1; } }
</style>
