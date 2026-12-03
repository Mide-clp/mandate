<!--
  Wire: the event wire, newest first (narration skill tape rows). Each line: the time in mono, the server's sentence
  in Inter, cost and duration in mono on the right. A 2 px rule marks unread lines; the divider "Since you looked,
  08:12" sits where the read marker falls. Days are separated by an ornament ("Today, Sunday 11 October") with the
  day's line count. A burst ("Gate rejected 13 candidates") opens in place to its rows. Failed lines lead with the
  danger glyph and the word Failed.
  Live: lines that arrive while the screen is open enter with rowIn (operator decision 11 Oct 2026, overriding the
  list motion law's "tape never animates"), gated to one animated arrival per second and at most three lines at a
  time, so a burst lands still; they carry the unread rule. Reduced motion: opacity only.
  unreadFirst (gap 7, decided here): the unread lines come first in the order they happened, oldest first, so the
  operator catches up in sequence; the lines already seen follow, newest first, under the divider.
  Props: rows (newest first), marker (ms or null), unreadFirst, limit (lines before the "more" link), moreHref, now,
  details (print a failed line's second sentence under it; the log screen only).
Shared by platform/ui (decision D23): a plain row shape (WireRow below) instead of the research tape type; the words are props (lineWord, failedWord,
  sinceWord, moreWord) and the more link is optional. Meme Desk's SignalWire and recent events build on it.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import Glyph from '../components/Glyph.svelte';
  import { rowIn } from '../motion/list';
  import { motion } from '../motion/motion.svelte';
  import type { WireRow } from './types';
  let { rows, marker = null, unreadFirst = false, limit, moreHref, now, details = false, lineWord = ['line', 'lines'], failedWord = 'Failed', sinceWord = 'Since you looked', moreWord = 'Open the full log', moreTail = 'more lines' }: {
    rows: WireRow[]; marker?: number | null; unreadFirst?: boolean; limit?: number; moreHref?: string; now: number; details?: boolean;
    lineWord?: [string, string]; failedWord?: string; sinceWord?: string; moreWord?: string; moreTail?: string;
  } = $props();
  const pad = (n: number) => String(n).padStart(2, '0');
  const hhmm = (iso: string | number) => { const d = new Date(iso); return Number.isNaN(d.getTime()) ? 'n/a' : `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`; };
  const hhmmss = (iso: string | number) => { const d = new Date(iso); return Number.isNaN(d.getTime()) ? 'n/a' : `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())}`; };
  const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
  const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
  const dayKey = (iso: string) => new Date(iso).toISOString().slice(0, 10);
  const dayLabel = (key: string, n: number) => {
    const d = new Date(`${key}T00:00:00Z`);
    const long = `${DAYS[d.getUTCDay()]} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`;
    return key === new Date(n).toISOString().slice(0, 10) ? `Today, ${long}` : key === new Date(n - 86_400_000).toISOString().slice(0, 10) ? `Yesterday, ${long}` : long;
  };
  const clockOrDate = (iso: string, n: number) => {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return 'n/a';
    if (dayKey(iso) === new Date(n).toISOString().slice(0, 10)) return hhmm(iso);
    return `${DAYS[d.getUTCDay()].slice(0, 3)} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()].slice(0, 3)} ${hhmm(iso)}`;
  };

  const isUnread = (r: WireRow): boolean => (marker === null ? !!r.unread : Date.parse(r.at) > marker);
  const ordered = $derived.by(() => {
    if (!unreadFirst) return rows;
    const unread = rows.filter(isUnread).reverse();
    return [...unread, ...rows.filter((r) => !isUnread(r))];
  });
  const shown = $derived(limit ? ordered.slice(0, limit) : ordered);
  const counts = $derived.by(() => {
    // eslint-disable-next-line svelte/prefer-svelte-reactivity -- local to the derived
    const m = new Map<string, number>();
    for (const r of rows) m.set(dayKey(r.at), (m.get(dayKey(r.at)) ?? 0) + (r.burst || 1));
    return m;
  });
  type Item = { type: 'day'; key: string; label: string; n: number } | { type: 'mark'; key: string } | { type: 'row'; key: string; row: WireRow; unread: boolean };
  const items = $derived.by(() => {
    const out: Item[] = [];
    let day = '';
    let marked = false;
    let prevUnread: boolean | null = null;
    for (const r of shown) {
      const u = isUnread(r);
      if (marker !== null && !marked && prevUnread === true && !u) { out.push({ type: 'mark', key: 'mark' }); marked = true; }
      const d = dayKey(r.at);
      if (d !== day) { out.push({ type: 'day', key: `d${d}${out.length}`, label: dayLabel(d, now), n: counts.get(d) ?? 0 }); day = d; }
      out.push({ type: 'row', key: r.key, row: r, unread: u });
      prevUnread = u;
    }
    return out;
  });

  // The arrival gate: one animated commit per second, at most three lines; everything else lands still.
  // eslint-disable-next-line svelte/prefer-svelte-reactivity -- arrival bookkeeping, never rendered
  let allowed = new Set<string>();
  // eslint-disable-next-line svelte/prefer-svelte-reactivity -- arrival bookkeeping, never rendered
  let seen = new Set<string>();
  let lastAnim = 0;
  let primed = false;
  $effect(() => {
    const keys = rows.map((r) => r.key);
    untrack(() => {
      if (!primed) { seen = new Set(keys); primed = true; return; }
      const fresh = rows.filter((r) => !seen.has(r.key) && r.arrived);
      for (const k of keys) seen.add(k);
      const t = performance.now();
      if (fresh.length && fresh.length <= 3 && t - lastAnim > 1000 && document.visibilityState === 'visible') {
        lastAnim = t;
        for (const r of fresh) allowed.add(r.key);
      }
    });
  });
  function arrive(node: Element, key: string) {
    if (!allowed.has(key)) return { duration: 0 };
    allowed.delete(key);
    return rowIn(node);
  }
  let open = $state<Record<string, boolean>>({});
  const span = (r: WireRow) => (r.end && !r.end.startsWith('0001') ? `${hhmm(r.at)} to ${hhmm(r.end)}` : '');
  void motion;
</script>

<div class="wire-log" role="log" aria-live="polite" aria-relevant="additions">
<ol class="wire" data-rows data-component="Wire">
  {#each items as it (it.key)}
    {#if it.type === 'day'}
      <li class="day" aria-label={`${it.label}, ${it.n} ${it.n === 1 ? lineWord[0] : lineWord[1]}`}><span class="orn" aria-hidden="true"></span><span class="t-label dl">{it.label}</span><span class="t-caption dn">{it.n} {it.n === 1 ? lineWord[0] : lineWord[1]}</span><span class="orn" aria-hidden="true"></span></li>
    {:else if it.type === 'mark'}
      <li class="mark t-label" data-read-marker>{sinceWord}, {marker ? clockOrDate(new Date(marker).toISOString(), now) : ''}</li>
    {:else}
      {@const r = it.row}
      <li class="row" data-row data-unread={it.unread ? 'true' : undefined} data-error={r.error ? 'true' : undefined} data-verb={r.verb} in:arrive={it.key}>
        <time class="t-data ts" datetime={r.at}>{hhmmss(r.at)}</time>
        <span class="body">
          <span class="sentence">
            {#if r.error}<span class="failed"><Glyph name="circle-x" /><span>{failedWord}</span></span>{/if}
            {r.sentence}
          </span>
          {#if r.burst && r.rows?.length}
            <button type="button" class="more t-secondary" aria-expanded={!!open[r.key]} aria-controls={`w-${r.key}`} onclick={() => (open = { ...open, [r.key]: !open[r.key] })}>
              <Glyph name={open[r.key] ? 'minus' : 'plus'} />{open[r.key] ? 'Hide' : 'Show'} {r.rows.length} rows{#if span(r)}<span class="t-data sp">{span(r)}</span>{/if}
            </button>
            {#if open[r.key]}
              <ol class="sub" id={`w-${r.key}`} data-disclosure-panel>
                {#each r.rows as x, i (i)}<li><time class="t-data ts" datetime={x.at}>{hhmmss(x.at)}</time><span>{x.sentence}</span></li>{/each}
              </ol>
            {/if}
          {:else if details && r.detail && r.error}
            <span class="t-secondary detail">{r.detail}</span>
          {/if}
        </span>
        <span class="t-data side">{#if r.cost}<span>{r.cost === 'unpriced' ? 'no price yet' : r.cost}</span>{/if}{#if r.duration}<span>{r.duration}</span>{/if}</span>
      </li>
    {/if}
  {/each}
</ol>
</div>
{#if limit && ordered.length > limit && moreHref}
  <p class="end t-secondary"><a class="link" href={moreHref}>{moreWord}</a><span class="muted">{` · ${ordered.length - limit} ${moreTail}`}</span></p>
{/if}

<style>
  .wire { margin: var(--size-2) 0 0; padding: 0; list-style: none; }
  .row { position: relative; display: grid; grid-template-columns: 72px minmax(0, 1fr) auto; column-gap: var(--size-4); align-items: baseline; padding: var(--size-2) 0 var(--size-2) var(--size-3); border-bottom: 1px solid var(--border-subtle); background: var(--bg-app); }
  .row[data-unread]::before { content: ""; position: absolute; left: 0; top: 6px; bottom: 6px; width: 2px; background: var(--tape-rule-unread); }
  .ts { color: var(--tape-fg-read); }
  .row[data-unread] .ts { color: var(--fg); }
  .body { display: grid; gap: 2px; min-width: 0; }
  .sentence { overflow-wrap: anywhere; }
  .failed { display: inline-flex; align-items: center; gap: 4px; margin-right: 6px; color: var(--fg-danger); font-weight: 500; vertical-align: -3px; }
  .failed span { font-size: var(--text-label); line-height: var(--text-label-lh); letter-spacing: var(--label-tracking); text-transform: var(--label-case); }
  .detail { color: var(--fg-muted); overflow-wrap: anywhere; }
  .side { display: inline-flex; gap: var(--size-3); color: var(--fg-muted); justify-self: end; }
  .more { display: inline-flex; align-items: center; gap: var(--size-1); justify-self: start; min-height: 24px; padding: 0; background: none; border: 0; color: var(--fg); cursor: pointer; }
  @media (hover: hover) { .more:hover { text-decoration: underline 1px; text-underline-offset: 3px; } }
  .sp { margin-left: var(--size-2); color: var(--fg-muted); }
  .sub { margin: var(--size-1) 0 0; padding: 0 0 0 var(--size-3); list-style: none; border-left: 1px solid var(--border-subtle); }
  .sub li { display: grid; grid-template-columns: 72px minmax(0, 1fr); gap: var(--size-3); padding: 2px 0; color: var(--fg-muted); }
  .sub li span { overflow-wrap: anywhere; }
  .day { display: flex; align-items: center; gap: var(--size-3); padding: var(--size-5) 0 var(--size-2); }
  .day:first-child { padding-top: var(--size-2); }
  .orn { flex: 1; height: 1px; background: var(--border-subtle); position: relative; }
  .orn:first-child { flex: 0 0 var(--size-6); }
  .dl { color: var(--fg); }
  .dn { color: var(--fg-muted); }
  .mark { display: flex; align-items: center; gap: var(--size-3); padding: var(--size-3) 0 var(--size-1); color: var(--fg); }
  .mark::after { content: ""; flex: 1; height: 2px; background: var(--tape-rule-unread); }
  .end { margin: var(--size-3) 0 0; }
  .link { color: var(--fg); }
  .muted { color: var(--fg-muted); }
  @media (width < 640px) {
    .row { grid-template-columns: auto minmax(0, 1fr); row-gap: 2px; }
    .ts { grid-column: 1; grid-row: 1; }
    .side { grid-column: 2; grid-row: 1; }
    .body { grid-column: 1 / -1; grid-row: 2; }
    .sub li { grid-template-columns: minmax(0, 1fr); }
  }
</style>
