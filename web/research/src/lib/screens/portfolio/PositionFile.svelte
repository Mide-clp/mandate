<!--
  PositionFile: everything about one position, in the Inspector (the old dossier, rebuilt). The head: ticker, worth,
  the gain on paper, the stored price as a small line, and six facts. The standing note under it. Then three tabs
  (APG tabs; Left and Right move, the panel swaps in reading order):
    Log: the change form (bought more, sold some, set a new total), then every line of this position's log, newest
    first, each with its note to click and write and an Undo; a line just logged prints in. Migrated lines are locked.
    At the foot, Remove from the book: the whole history goes. Both act at once and offer Undo in a toast, because the
    core keeps what they removed for a few seconds (M7).
    Thesis: first the trade thesis this position locked (TradeThesis: "Trade thesis, locked [date]", its conditions and
    their states, the exit prompt with Close position when it broke, stricter proposals and re-locking); then the
    research view with its chip, where its research stands, Research this and Build or Rebuild thesis (PositionActions;
    the page asks first) and a link to the asset page's Thesis block; your own thesis line with its history, what would
    prove it wrong (a plain edit, each change kept), and the broken-thesis stamp (rung 0 toggle).
    Close position (from the card or the trade thesis) opens the Log tab with the change form prefilled: sold, the
    whole quantity, the price now, and its confirm open. The operator confirms or goes back; nothing closes on its own.
    Exit plan: the exit ladder (ExitLadder) and the moon target (a plain edit with its history), with how far the
    price has come toward it.
  A token's file also carries the Safety block under the facts.
  Paper only, said once in the head. Props: pid, h (the holding), tab (bindable), focusEntry (a log id to put in
  edit, from the change log table), onremoved, research (the position's PositionRow), asking, onresearch, onthesis;
  close(qty, price) (bind:this) opens the close flow.
  Hooks: [data-position-file={ticker}], [data-file-tab], [data-log-row={id}].
-->
<script lang="ts" module>
  export type FileTab = 'log' | 'thesis' | 'exit';
</script>

<script lang="ts">
  import { tick } from 'svelte';
  import Breadcrumbs from '#lib/components/Breadcrumbs.svelte';
  import type { PortfolioHolding, LogEntry } from '#lib/api';
  import { ApiError } from '#lib/api';
  import Button from '#lib/components/Button.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import Skeleton from '#lib/components/Skeleton.svelte';
  import { swapIn, swapOut } from '#lib/motion/choreo';
  import ChangeForm from './ChangeForm.svelte';
  import ExitLadder from './ExitLadder.svelte';
  import NoteEdit from './NoteEdit.svelte';
  import MetaEdit from './MetaEdit.svelte';
  import SafetyBlock from '#lib/screens/safety/SafetyBlock.svelte';
  import { offerUndo } from './undo';
  import { usePositionLog, usePriceHistory, useThesisNotes, useResearchedThesis, usePositionNote, useLogNote, useUndoEntry, useRemovePosition, useThesisText, useInvalidation, useExitLadder, useBookUndo } from './query';
  import { dollars, pct, price, qty, rate, change, day, longDay, clock, KIND, up } from './words';
  import PositionActions from './PositionActions.svelte';
  import TradeThesis from './TradeThesis.svelte';
  import type { PositionRow } from './review-api';
  import type { ChangePreset } from './trade';

  let { pid, h, tab = $bindable('log'), onremoved, book = null, research = null, asking = null, onresearch, onthesis }:
    { pid: string; h: PortfolioHolding; tab?: FileTab; onremoved?: () => void; book?: string | null; research?: PositionRow | null;
      asking?: 'research' | 'thesis' | null; onresearch?: (r: PositionRow) => void; onthesis?: (r: PositionRow) => void } = $props();

  // Close position: the book's own change form, prefilled with the whole quantity at the price now; its confirm opens.
  let form = $state<ChangeForm>();
  /** Opens the close flow (the page calls it from a card's Close position, through bind:this). */
  export async function close(q: number = h.qty, px: number | null = h.current_price) {
    tab = 'log';
    await tick();
    form?.prefill({ act: 'sell', amount: String(q), at: px && px > 0 ? String(px) : '' } satisfies ChangePreset);
  }

  const sid = () => h.subject_id;
  const log = usePositionLog(() => pid, sid);
  const prices = usePriceHistory(sid);
  const researched = useResearchedThesis(sid, () => pid);
  let histOpen = $state(false);
  const notes = useThesisNotes(sid, () => histOpen);
  const posNote = usePositionNote();
  const logNote = useLogNote();
  const undo = useUndoEntry();
  const remove = useRemovePosition();
  const thesis = useThesisText();
  const stamp = useInvalidation();
  const ladder = useExitLadder();
  const putBack = useBookUndo();

  const TABS: { id: FileTab; label: string }[] = [{ id: 'log', label: 'Log' }, { id: 'thesis', label: 'Thesis' }, { id: 'exit', label: 'Exit plan' }];
  function tabKey(e: KeyboardEvent) {
    const i = TABS.findIndex((x) => x.id === tab);
    const to = e.key === 'ArrowRight' ? (i + 1) % TABS.length : e.key === 'ArrowLeft' ? (i - 1 + TABS.length) % TABS.length : e.key === 'Home' ? 0 : e.key === 'End' ? TABS.length - 1 : -1;
    if (to < 0) return;
    e.preventDefault(); tab = TABS[to].id;
    document.getElementById(`pf-file-tab-${TABS[to].id}`)?.focus();
  }

  const isUp = $derived(up(h.pnl));
  const spark = $derived.by(() => {
    const ps = prices.data ?? [];
    if (ps.length < 2) return null;
    const v = ps.map((p) => p.price_value), lo = Math.min(...v), hi = Math.max(...v), r = hi - lo || 1;
    const d = v.map((x, i) => `${i ? 'L' : 'M'}${((i / (v.length - 1)) * 300).toFixed(1)} ${(36 - ((x - lo) / r) * 32).toFixed(1)}`).join(' ');
    return { d, first: ps[0], last: ps[ps.length - 1] };
  });

  // The living ledger: the line a change just wrote prints in.
  let printed = $state<number | null>(null);
  const entries = $derived(log.data ?? []);
  let lastTop = $state<number | null>(null);
  $effect(() => { const top = entries[0]?.id ?? null; if (lastTop !== null && top !== null && top !== lastTop) printed = top; lastTop = top; });

  // Undo a line and Remove: done at once, with Undo in the toast while the core keeps what went.
  let actErr = $state('');
  // A struck line's Undo sits in the file itself, where the operator is (on a phone the file is a full-screen sheet
  // and a toast would sit under it); it goes when the core's window closes.
  let struck = $state<{ token: string; text: string; back: string } | null>(null);
  let struckTimer: ReturnType<typeof setTimeout> | undefined;
  let struckMsg = $state('');
  async function strike(l: LogEntry) {
    actErr = ''; struckMsg = '';
    const what = change(l.qty_delta, l.price_used);
    try {
      const t = await undo.mutateAsync(l.id);
      if (!t?.undo_token) { struckMsg = `Struck ${h.ticker} ${what} from the log.`; return; }
      struck = { token: t.undo_token, text: `Struck ${h.ticker} ${what} from the log.`, back: `Undone. The ${h.ticker} line is back.` };
      clearTimeout(struckTimer);
      struckTimer = setTimeout(() => { struck = null; }, Math.max(3000, (t.undo_ms ?? 10_000) - 500));
    } catch (e) { actErr = `Could not strike the line: ${(e as Error).message}.`; }
  }
  async function unstrike() {
    const x = struck;
    if (!x) return;
    clearTimeout(struckTimer); struck = null;
    try { await putBack.mutateAsync(x.token); struckMsg = x.back; }
    catch (e) { struckMsg = e instanceof ApiError && e.status === 409 ? 'Too late to undo; the change has landed.' : `Undo failed: ${(e as Error).message}.`; }
  }
  $effect(() => () => clearTimeout(struckTimer));
  async function removeAll() {
    actErr = '';
    const tk = h.ticker, worth = dollars(h.value);
    try {
      const t = await remove.mutateAsync({ pid, subject: h.subject_id });
      onremoved?.();
      offerUndo(`Removed ${tk} (${worth}) and its history from the book.`, t, (tok) => putBack.mutateAsync(tok), `Undone. ${tk} is back in the book.`);
    } catch (e) { actErr = `Could not remove ${tk}: ${(e as Error).message}.`; }
  }

  let editingThesis = $state(false);
  let thesisDraft = $state('');
  let thesisErr = $state('');
  async function saveThesis() {
    thesisErr = '';
    try { await thesis.mutateAsync({ subject: h.subject_id, text: thesisDraft.trim() }); editingThesis = false; }
    catch (e) { thesisErr = `Could not save: ${(e as Error).message}.`; }
  }
  let stampErr = $state('');
  async function toggleStamp() {
    stampErr = '';
    try { await stamp.mutateAsync({ subject: h.subject_id, broken: !h.invalidated }); }
    catch (e) { stampErr = `Could not change the stamp: ${(e as Error).message}.`; }
  }
</script>

<article class="file" data-position-file={h.ticker} aria-labelledby="pf-file-h">
  <header class="head">
    <Breadcrumbs label="Where this position sits" items={[{ label: 'Portfolio', href: '/research/admin/portfolio' }, ...(book ? [{ label: `${book} book` }] : []), { label: h.ticker }]} />
    <p class="t-label kick">{KIND[h.asset_type] ?? h.asset_type} · paper position{h.invalidated ? ' · thesis broken' : ''}</p>
    <div class="tk-row">
      <h2 id="pf-file-h" class="tk">{h.ticker}</h2>
      <Button variant="neutral" size="sm" glyph="arrow-up-right" href={`/research/coin/${encodeURIComponent(h.subject_id)}`} data-asset-page-link>Open the asset page</Button>
    </div>
    <p class="worth"><span class="t-tile">{dollars(h.value)}</span>
      <span class="t-data chg" class:upc={isUp} class:down={!isUp}><Glyph name={isUp ? 'arrow-up-right' : 'arrow-down-right'} label={isUp ? 'up' : 'down'} />{dollars(h.pnl, true)} ({pct(h.pnl_percent)}) on paper</span></p>
    {#if spark}
      <figure class="spark">
        <svg viewBox="0 0 300 40" preserveAspectRatio="none" role="presentation" focusable="false"><path d={spark.d} /></svg>
        <figcaption class="t-data cap"><span>{day(spark.first.timestamp)} · {price(spark.first.price_value)}</span><span>stored prices</span><span>{day(spark.last.timestamp)} · {price(spark.last.price_value)}</span></figcaption>
      </figure>
    {:else if prices.isPending}<Skeleton lines={1} />{/if}
    <dl class="facts">
      <div><dt class="t-label">Held</dt><dd class="t-data">{qty(h.qty)}</dd></div>
      <div><dt class="t-label">Average cost</dt><dd class="t-data">{price(h.avg_price)}</dd></div>
      <div><dt class="t-label">Price now</dt><dd class="t-data">{h.asset_type === 'fx' ? rate(h) : price(h.current_price)}</dd></div>
      <div><dt class="t-label">Put in</dt><dd class="t-data">{dollars(h.invested)}</dd></div>
      <div><dt class="t-label">Banked</dt><dd class="t-data" class:upc={h.realized_pnl > 0} class:down={h.realized_pnl < 0}>{dollars(h.realized_pnl, true)}</dd></div>
      <div><dt class="t-label">Buying near lows</dt><dd class="t-data">{Number.isFinite(h.efficiency) && h.efficiency > 0 ? `${Math.round(h.efficiency)}%` : 'n/a'}</dd></div>
    </dl>
    <p class="t-caption muted">{h.price_as_of ? `Priced ${longDay(h.price_as_of)} ${clock(h.price_as_of)}. ` : ''}Paper only; no real money moves.</p>
    {#if h.kind === 'token'}<SafetyBlock subject={h.subject_id} name={h.ticker} />{/if}
    <div class="pnote"><span class="t-label muted">Note</span>
      <NoteEdit value={h.note} label={`Note on ${h.ticker}`} placeholder="Add a note on this position" onsave={(note) => posNote.mutateAsync({ pid, subject: h.subject_id, note })} />
    </div>
  </header>

  <div class="tabs" role="tablist" aria-label={`${h.ticker} file`}>
    {#each TABS as t (t.id)}
      <button type="button" role="tab" id={`pf-file-tab-${t.id}`} class="tab" data-file-tab={t.id} aria-selected={tab === t.id} aria-controls="pf-file-panel" tabindex={tab === t.id ? 0 : -1}
        onclick={() => (tab = t.id)} onkeydown={tabKey}>{t.label}</button>
    {/each}
  </div>

  <div class="panes" id="pf-file-panel" role="tabpanel" aria-labelledby={`pf-file-tab-${tab}`} aria-live="polite">
    {#key tab}
      <div class="pane">
        {#if tab === 'log'}
          <section class="blk" in:swapIn={{ i: 0 }} out:swapOut aria-label="Log a change">
            <ChangeForm bind:this={form} {pid} holding={h} />
          </section>
          <section class="blk" in:swapIn={{ i: 1 }} out:swapOut aria-labelledby="pf-log-h">
            <h3 id="pf-log-h" class="t-label sub">Every change, newest first</h3>
            <div class="struck" role="status">
              {#if struck}<span class="t-secondary" data-struck>{struck.text}</span><Button variant="neutral" size="sm" glyph="rotate-cw" onclick={unstrike}>Undo</Button>
              {:else if struckMsg}<span class="t-secondary muted">{struckMsg}</span>{/if}
            </div>
            {#if actErr}<p class="t-caption err" role="alert">{actErr}</p>{/if}
            {#if log.isPending}<Skeleton lines={3} />
            {:else if log.isError}<p class="t-secondary err">The log is not answering: {(log.error as Error).message}.</p>
            {:else if !entries.length}<p class="t-secondary muted">No changes logged in this book yet.</p>
            {:else}
              <ol class="lines">
                {#each entries as l (l.id)}
                  <li class="line" data-log-row={l.id} data-printed={printed === l.id ? 'true' : undefined}>
                    <span class="t-data when">{day(l.ts)}</span>
                    <span class="t-data what" class:down={l.qty_delta < 0}>{change(l.qty_delta, l.price_used)}</span>
                    <span class="t-data val">{dollars(Math.abs(l.value_delta ?? 0))}</span>
                    <span class="act">
                      {#if l.source === 'migrated'}<span class="t-caption muted lock">Migrated, locked</span>
                      {:else}<Button variant="ghost" size="sm" data-undo={l.id} pending={undo.isPending && undo.variables === l.id} pendingLabel="Undoing..." onclick={() => strike(l)}>Undo</Button>{/if}
                    </span>
                    <span class="lnote"><NoteEdit value={l.note} label={`Note on the ${day(l.ts)} ${h.ticker} line`} onsave={(note) => logNote.mutateAsync({ id: l.id, note })} /></span>
                  </li>
                {/each}
              </ol>
            {/if}
          </section>
          <section class="blk danger" in:swapIn={{ i: 2 }} out:swapOut aria-label="Remove from the book">
            <p class="t-secondary muted">To close the position, sell it all or set its total to 0; the history stays. Removing deletes {h.ticker}'s whole history from this book; you have a few seconds to undo it.</p>
            <Button variant="destructive" size="sm" pending={remove.isPending} pendingLabel="Removing..." onclick={removeAll}>Remove {h.ticker} from the book</Button>
            {#if actErr}<p class="t-caption err" role="alert">{actErr}</p>{/if}
          </section>
        {:else if tab === 'thesis'}
          {#if h.asset_type !== 'fx' && h.asset_type !== 'cash'}
            <div class="blk" in:swapIn={{ i: 0 }} out:swapOut><TradeThesis {pid} {h} onclose={(q, px) => close(q, px)} /></div>
          {/if}
          <section class="blk" in:swapIn={{ i: 0 }} out:swapOut aria-labelledby="pf-res-h">
            <h3 id="pf-res-h" class="t-label sub">{h.trade_thesis ? 'Research view' : 'The researched thesis'}</h3>
            {#if researched.isPending}<Skeleton lines={2} />
            {:else if researched.data}
              {@const t = researched.data}
              <p class="t-body headline">{t.headline}</p>
              <p class="t-secondary muted">Rating {t.stance ? t.stance[0].toUpperCase() + t.stance.slice(1) : 'not given'} · {t.horizon_months} month horizon · version {t.version}. {t.predicates} conditions on file{t.tripping || t.breached ? `: ${t.tripping} at risk, ${t.breached} broken` : ', all intact'}.</p>
            {:else}
              <p class="t-secondary muted">No researched thesis on file for {h.ticker} in this book yet. Build one here: it reads the newest research and writes the conditions that would prove it wrong.</p>
            {/if}
            {#if onresearch && onthesis}
              <PositionActions row={research} ticker={h.ticker} subjectId={h.subject_id} {asking} {onresearch} {onthesis} />
            {/if}
            <a class="link t-secondary" href={`/research/coin/${encodeURIComponent(h.subject_id)}#thesis`} data-thesis-link>Open {h.ticker}'s Thesis on its asset page</a>
          </section>
          <section class="blk" in:swapIn={{ i: 1 }} out:swapOut aria-labelledby="pf-own-h">
            <h3 id="pf-own-h" class="t-label sub">Your thesis</h3>
            {#if editingThesis}
              <label class="sr-only" for="pf-thesis-ta">Your thesis for {h.ticker}</label>
              <textarea id="pf-thesis-ta" class="ta t-body" rows="4" maxlength="2000" bind:value={thesisDraft}></textarea>
              {#if thesisErr}<p class="t-caption err" role="alert">{thesisErr}</p>{/if}
              <div class="acts">
                <Button variant="primary" size="sm" pending={thesis.isPending} pendingLabel="Saving..." onclick={saveThesis}>Save thesis</Button>
                <Button variant="link" size="sm" onclick={() => (editingThesis = false)}>Cancel</Button>
              </div>
            {:else}
              <p class="t-body" class:muted={!h.thesis_text}>{h.thesis_text || `You have not written why you hold ${h.ticker}.`}</p>
              <div class="acts"><Button variant="neutral" size="sm" glyph="text" onclick={() => { thesisDraft = h.thesis_text; editingThesis = true; }}>{h.thesis_text ? 'Edit your thesis' : 'Write your thesis'}</Button></div>
            {/if}
            <details class="disc" bind:open={histOpen}>
              <summary class="t-secondary">Earlier versions</summary>
              {#if notes.isPending}<Skeleton lines={2} />
              {:else if notes.data?.filter((n) => n.thesis_text).length}
                <ol class="hist">
                  {#each [...notes.data].filter((n) => n.thesis_text).reverse() as n, i (i)}
                    <li><span class="t-caption muted">{day(n.ts ?? n.timestamp ?? n.created_at ?? '')}</span><span class="t-secondary">{n.thesis_text}</span></li>
                  {/each}
                </ol>
              {:else}<p class="t-secondary muted">No earlier versions.</p>{/if}
            </details>
          </section>
          <section class="blk" in:swapIn={{ i: 2 }} out:swapOut aria-labelledby="pf-wrong-h">
            <h3 id="pf-wrong-h" class="t-label sub">Invalidation</h3>
            <MetaEdit subject={h.subject_id} field="invalidation_price" value={h.invalidation_price} ticker={h.ticker} />
            <div class="acts">
              <Button variant={h.invalidated ? 'neutral' : 'destructive'} size="sm" glyph={h.invalidated ? 'shield-check' : 'shield-x'} pending={stamp.isPending} pendingLabel="Saving..." onclick={toggleStamp}>{h.invalidated ? 'The thesis holds again' : 'Mark the thesis broken'}</Button>
              <span class="t-caption muted">{h.invalidated ? 'Stamped broken: the card says so until you lift it.' : 'A stamp for you; nothing sells.'}</span>
            </div>
            {#if stampErr}<p class="t-caption err" role="alert">{stampErr}</p>{/if}
          </section>
        {:else}
          <section class="blk" in:swapIn={{ i: 0 }} out:swapOut aria-labelledby="pf-exit-h">
            <h3 id="pf-exit-h" class="t-label sub">Where you plan to sell</h3>
            <ExitLadder ladder={h.exit_ladder} now={h.current_price} avg={h.avg_price} ticker={h.ticker} onsave={(r) => ladder.mutateAsync({ subject: h.subject_id, ladder: r })} />
          </section>
          {#if h.asset_type !== 'fx'}
            <section class="blk" in:swapIn={{ i: 1 }} out:swapOut aria-labelledby="pf-target-h">
              <h3 id="pf-target-h" class="t-label sub">Moon target</h3>
              {#if h.moon_target > 0}
                <div class="track" role="img" aria-label={`${Math.round(h.moon_progress)}% of the way to ${price(h.moon_target)}`}><i style:--p={`${Math.min(100, Math.max(0, h.moon_progress))}%`}></i></div>
                <p class="t-body">{price(h.moon_target)}, {Math.round(h.moon_progress)}% of the way there. At that price the position would be worth {dollars(h.potential_value)}.</p>
              {/if}
              <MetaEdit subject={h.subject_id} field="moon_target" value={h.moon_target > 0 ? String(h.moon_target) : ''} ticker={h.ticker} />
            </section>
          {/if}
        {/if}
      </div>
    {/key}
  </div>
</article>

<style>
  .tk-row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-2); }
  .file { display: grid; gap: var(--size-4); min-width: 0; }
  p { margin: 0; }
  .muted { color: var(--fg-muted); }
  .err { color: var(--fg-danger); }
  .upc { color: var(--fg-success); } .down { color: var(--fg-danger); }
  .head { display: grid; gap: var(--size-2); }
  .kick { color: var(--fg-muted); }
  .tk { margin: 0; font-size: var(--text-h1); line-height: var(--text-h1-lh); letter-spacing: var(--tracking-h1); font-weight: 500; }
  .worth { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--size-3); }
  .chg { display: inline-flex; align-items: baseline; gap: 2px; }
  .chg :global(.glyph) { align-self: center; }
  .spark { margin: 0; display: grid; gap: 4px; }
  .spark svg { display: block; width: 100%; height: 40px; overflow: visible; }
  .spark path { fill: none; stroke: var(--fg); stroke-width: 1.5; vector-effect: non-scaling-stroke; stroke-linejoin: round; }
  .cap { display: flex; justify-content: space-between; gap: var(--size-2); color: var(--fg-muted); font-size: var(--text-micro); }
  .facts { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-2) var(--size-3); margin: var(--size-2) 0 0; padding-top: var(--size-2); border-top: 1px solid var(--border-subtle); }
  .facts div { display: grid; gap: 2px; min-width: 0; }
  .facts dt { color: var(--fg-muted); }
  .facts dd { margin: 0; overflow-wrap: anywhere; }
  .pnote { display: grid; gap: 4px; padding-top: var(--size-2); border-top: 1px solid var(--border-subtle); }
  .tabs { display: flex; gap: var(--size-5); border-bottom: 1px solid var(--border-subtle); position: sticky; top: 0; z-index: 1; background: var(--bg-app); }
  .tab { position: relative; height: var(--row-action); padding: 0; border: 0; background: none; color: var(--fg-muted); font: inherit; font-size: var(--text-body); font-weight: 500; cursor: pointer; }
  .tab[aria-selected="true"] { color: var(--fg); }
  .tab[aria-selected="true"]::after { content: ""; position: absolute; left: 0; right: 0; bottom: -1px; height: 2px; background: var(--fg); }
  @media (hover: hover) { .tab:hover { color: var(--fg); } }
  .tab:focus-visible { outline: 2px solid var(--ring); outline-offset: -2px; border-radius: var(--radius-md); }
  .panes { display: grid; }
  .pane { grid-area: 1 / 1; display: grid; gap: var(--size-5); align-content: start; min-width: 0; }
  .blk { display: grid; gap: var(--size-2); min-width: 0; }
  .sub { margin: 0; color: var(--fg-muted); }
  .lines { margin: 0; padding: 0; list-style: none; }
  .struck { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); }
  .struck:empty { display: none; }
  .line { display: grid; grid-template-columns: 52px minmax(0, 1fr) auto auto; column-gap: var(--size-3); row-gap: 2px; align-items: center; padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .when { color: var(--fg-muted); }
  .what { overflow-wrap: anywhere; }
  .val { text-align: right; }
  .lnote { grid-column: 2 / -1; min-width: 0; }
  .lock { white-space: nowrap; }
  .danger { padding-top: var(--size-3); border-top: 2px solid var(--solid-danger); justify-items: start; }
  .headline { font-weight: 500; }
  .track { height: 6px; border: 1px solid var(--fg); border-radius: var(--radius-pill); overflow: hidden; }
  .track i { display: block; height: 100%; width: var(--p); background: var(--fg); transform-origin: left; }
  @media (prefers-reduced-motion: no-preference) { .track i { animation: pf-target-fill 600ms var(--ease-studio) 200ms both; } }
  @keyframes -global-pf-target-fill { from { scale: 0 1; } }
  .ta { width: 100%; min-height: 96px; padding: var(--size-2) 0; border: 0; border-bottom: 2px solid var(--fg); background: transparent; color: var(--fg); font: inherit; resize: vertical; outline: none; border-radius: 0; }
  .ta:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--size-2); align-items: center; }
  .disc summary { cursor: pointer; color: var(--fg-muted); }
  .disc[open] summary { margin-bottom: var(--size-2); }
  .hist { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--size-2); }
  .hist li { display: grid; gap: 2px; }
  @media (prefers-reduced-motion: no-preference) {
    .line[data-printed="true"] { animation: pf-print 600ms var(--ease-studio) both; }
  }
  @keyframes -global-pf-print { from { clip-path: inset(0 100% 0 0); } to { clip-path: inset(0 0 0 0); } }
  @media (width < 1024px) { .facts { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
