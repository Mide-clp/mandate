<!--
  CoinPanel: one coin, opened from its card (PopCard's morph, one dialog for the whole grid). The card and the panel
  share a view-transition-name while it morphs (280 ms, the .pop timing in effects.css); the page behind is inert,
  character shortcuts are blocked, and Escape, Close or a click outside morphs it back into its card. With no View
  Transitions, or under reduced motion, it just appears. The facts arrive in reading order (swapIn, 45 ms apart):
  the move in a sentence, the big chart with the entry price, four figures, open alerts, the thesis (ThesisBlock, the
  asset page's own card in its compact form: the state, the claim, each condition, Accept and Reject), then where to go.
  A token also gets the Safety block (who can mint or freeze, holders, the largest wallets, its pools and trading).
  Exports show(item) and hide(); calls onremove(item) after closing itself (the page answers with an Undo toast), and
  onack(alert) from an open alert's Mark done (the in-app notification closes and its alert is acknowledged).
  The Identity block (AssetIdentity, shared with the asset page) carries the full address with Copy, the pools, the
  direct links by chain and address, the project's own links and where the coin came from, with plain warnings when
  its identity is ambiguous; it replaces the old address line and outside-site buttons.
  A rejected coin carries its stamp under the title. The Research block says where its deep dive is (the same four
  steps as the card) or what the newest report found, with Research this (Research this stock, Research again) beside Open
  the asset page; it calls onresearch(item), which asks before anything is queued. When it cannot be researched now (a
  Mandate pick researched in the last 14 days, a currency) the reason stands in for the button.
  Props: quotes (by item id), alerts (by subject id), onremove, onack, onresearch.
  Hooks: [data-coin-panel={item id}], [data-panel-research={item id}].
-->
<script lang="ts">
  import Breadcrumbs from '#lib/components/Breadcrumbs.svelte';
  import { flushSync } from 'svelte';
  import Button from '#lib/components/Button.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import { motion } from '#lib/motion.svelte';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';
  import { swapIn } from '#lib/motion/choreo';
  import PriceSpark from './PriceSpark.svelte';
  import SafetyBlock from '#lib/screens/safety/SafetyBlock.svelte';
  import AssetIdentity from '#lib/components/AssetIdentity.svelte';
  import { useHistory } from './query';
  import { useIdentity } from '#lib/screens/detail/query';
  import { kindLine, nameOf, pct, price, day, hhmm, usdShort, moveOf, moveSentence, sourceWord, alertWords, rejectedLine, stageWord, stageLive, stageStep, reportLine, canResearch, researchWhy, researchLabel, ago } from './words';
  import type { WatchItem, ItemPrice, AlertRow } from './api';
  import ThesisBlock from '#lib/screens/thesis/ThesisBlock.svelte';

  let { quotes, alerts, onremove, onack, onresearch, list = null, fresh = null }:
    { quotes: Record<string, ItemPrice> | undefined; alerts: Map<string, AlertRow[]>; onremove: (item: WatchItem) => void;
      onack: (alert: AlertRow) => void; onresearch: (item: WatchItem) => void; list?: string | null;
      /** The list's rows, so an open panel follows its card's research as the list is read again. */
      fresh?: WatchItem[] | null } = $props();

  let item = $state<WatchItem | null>(null);
  let dlg = $state<HTMLDialogElement>();
  let panel = $state<HTMLDivElement>();
  let unblock: (() => void) | null = null;
  const NAME = 'wl-coin';
  const cardOf = (it: WatchItem) => document.querySelector(`[data-coin="${CSS.escape(it.id)}"]`) as HTMLElement | null;

  const history = useHistory(() => item?.subject_id ?? null);
  const ident = useIdentity(() => item?.subject_id ?? null);
  // The open row as the list now has it (research moves on while the panel is open).
  const cur = $derived(item ? (fresh?.find((r) => r.id === item!.id) ?? item) : null);
  const stamp = $derived(cur ? rejectedLine(cur) : null);
  const research = $derived(cur?.research ?? null);
  const running = $derived(stageLive(research));
  const quote = $derived(item ? quotes?.[item.id] : undefined);
  const move = $derived(moveOf(quote));
  const open = $derived(item ? (alerts.get(item.subject_id) ?? []) : []);
  // The core thins the series to 240 points (first and last kept).
  const points = $derived((history.data ?? []).map((h) => ({ t: Date.parse(h.timestamp), p: h.price_value })).filter((x) => Number.isFinite(x.t) && x.p > 0));

  type VT = { finished: Promise<void> };
  const morph = (fn: () => void): VT | null => {
    const d = document as Document & { startViewTransition?: (cb: () => void) => VT };
    const plain = !d.startViewTransition || motion.reduced;
    dlg?.toggleAttribute('data-plain', plain);
    if (plain) { fn(); return null; }
    return d.startViewTransition(fn);
  };

  export function show(it: WatchItem) {
    if (!dlg || dlg.open) return;
    item = it;
    flushSync();
    unblock ??= shortcuts.block();
    const card = cardOf(it);
    if (card) card.style.viewTransitionName = NAME;
    morph(() => { if (card) card.style.viewTransitionName = ''; if (panel) panel.style.viewTransitionName = NAME; dlg!.showModal(); });
  }
  function settle() { unblock?.(); unblock = null; if (panel) panel.style.viewTransitionName = ''; document.querySelectorAll<HTMLElement>('[data-coin]').forEach((c) => (c.style.viewTransitionName = '')); item = null; }
  export function hide(instant = false) {
    if (!dlg?.open) return;
    const card = item ? cardOf(item) : null;
    if (instant || !card) { dlg.close(); settle(); return; }
    const vt = morph(() => { if (panel) panel.style.viewTransitionName = ''; card.style.viewTransitionName = NAME; dlg!.close(); });
    if (vt) vt.finished.then(settle, settle); else settle();
  }
  function remove() { const it = item; if (!it) return; hide(true); onremove(it); }
  $effect(() => () => { unblock?.(); unblock = null; });
</script>

<dialog bind:this={dlg} class="sheet" data-coin-panel={item?.id} aria-labelledby="wl-coin-h"
  oncancel={(e) => { e.preventDefault(); hide(); }} onclick={(e) => { if (e.target === dlg) hide(); }}>
  <div bind:this={panel} class="panel">
    {#if item}
      <header class="head">
        <div class="who">
          <Breadcrumbs label="Where this coin sits" items={[{ label: 'Watchlists', href: '/research/admin/watchlist' }, ...(list ? [{ label: list }] : []), { label: nameOf(item) }]} />
          <p class="t-label kicker">{kindLine(item)}</p>
          <h2 id="wl-coin-h" class="title">{nameOf(item)}</h2>
          {#if stamp}<p class="t-label stamp" data-stamp>{stamp}</p>{/if}
        </div>
        <Button variant="tool" glyph="x" aria-label="Close" title="Close (Esc)" onclick={() => hide()}>Close</Button>
      </header>
      {#key item.id}
        <div class="body" aria-live="polite">
          <p class="lead" in:swapIn={{ i: 0 }}>
            <span class="move" data-dir={move === null ? 'flat' : move > 0 ? 'up' : 'down'}>
              {#if move !== null && Math.abs(move) >= 0.05}<Glyph name={move > 0 ? 'arrow-up-right' : 'arrow-down-right'} size={20} />{/if}{pct(move)}
            </span>
            <span class="said">{moveSentence(item, quote)}</span>
          </p>

          <div class="chart" in:swapIn={{ i: 1 }}>
            {#if history.isError}<p class="t-secondary muted">Stored prices are not answering right now.</p>
            {:else}<PriceSpark {points} entry={item.entry_price} height={160} axis key={item.id} label={`${nameOf(item)} price over ${points.length} stored points.`} />{/if}
          </div>

          <dl class="figs" in:swapIn={{ i: 2 }}>
            <div><dt class="t-label">Price now</dt><dd class="t-tile">{price(quote?.price)}</dd><dd class="t-caption sub">{#if quote?.stored && quote.as_of}last stored, {day(quote.as_of)}, {hhmm(quote.as_of)}{:else if quote && quote.price === null}none: see why above{:else}from {sourceWord(quote?.source)}{/if}</dd></div>
            <div><dt class="t-label">When you added it</dt><dd class="t-tile">{price(item.entry_price)}</dd><dd class="t-caption sub">{day(item.entry_price_at ?? item.added_at)}{item.entry_price_at ? `, ${hhmm(item.entry_price_at)}` : ''}</dd></div>
            <div><dt class="t-label">Move</dt><dd class="t-tile">{pct(move)}</dd><dd class="t-caption sub">since it was added</dd></div>
            {#if item.asset_type === 'crypto'}
              <div><dt class="t-label">Money in its pools</dt><dd class="t-tile">{usdShort(quote?.liquidity_usd)}</dd><dd class="t-caption sub">low means a sale moves the price a lot</dd></div>
            {:else}
              <div><dt class="t-label">Added by</dt><dd class="t-tile">{item.added_by === 'mandate' ? 'Mandate' : 'You'}</dd><dd class="t-caption sub">{item.note || 'no note'}</dd></div>
            {/if}
          </dl>

          {#if open.length}
            <section class="block" in:swapIn={{ i: 3 }} aria-labelledby="wl-coin-al">
              <h3 id="wl-coin-al" class="t-label bh">Open alerts</h3>
              <ul class="alerts">
                {#each open.slice(0, 3) as a (a.id)}
                  <li data-alert={a.id}><Glyph name="circle-alert" /><span>{alertWords(a, nameOf(item))} <span class="t-caption when" data-mask>{day(a.created_at)}</span></span>
                    <Button variant="ghost" size="sm" glyph="check" onclick={() => onack(a)}>Mark done</Button></li>
                {/each}
              </ul>
            </section>
          {/if}

          <section class="block" in:swapIn={{ i: 3 }} aria-labelledby="wl-coin-id" data-panel-identity={item.id}>
            <h3 id="wl-coin-id" class="t-label bh">Identity</h3>
            <AssetIdentity identity={ident.data?.subject_id === item.subject_id ? ident.data : null} pending={ident.isPending}
              error={ident.isError ? `Its identity did not load: ${(ident.error as Error)?.message ?? 'no response'}.` : undefined} onretry={() => ident.refetch()} headingLevel={4} />
          </section>

          {#if item.asset_type === 'crypto'}
            <div in:swapIn={{ i: 4 }}><SafetyBlock subject={item.subject_id} name={nameOf(item)} compact /></div>
          {/if}

          <section class="block" in:swapIn={{ i: 4 }} aria-labelledby="wl-coin-rs" data-panel-research={item.id}>
            <h3 id="wl-coin-rs" class="t-label bh">Research</h3>
            {#if running}
              <p class="view"><span class="live-dot" aria-hidden="true"></span>{stageWord(research)}</p>
              <p class="t-caption muted">Step {stageStep(research)} of 4: queued, researching, testing the case, writing the report. This panel follows it.</p>
            {:else if reportLine(research)}
              <p class="view">{reportLine(research)}</p>
              <p class="t-caption muted">Researched {ago(research?.report_at)}{research?.report_at ? `, ${day(research.report_at)}` : ''}. The asset page has the whole case.</p>
            {:else if research?.stage === 'failed'}
              <p class="view danger">{stageWord(research)}</p>
              <p class="t-caption muted">{research.error || 'It stopped before a report was written; nothing more is spent on it.'}</p>
            {:else}
              <p class="t-secondary muted">{cur?.research_note || 'Not researched yet. A deep dive reads its sources, tests the case against itself and writes a report with its evidence strength.'}</p>
            {/if}
            {#if canResearch(cur ?? item)}
              <div><Button variant="neutral" glyph="scan-search" data-panel-research-go unavailable={running ? 'A deep dive is already on its way.' : undefined} onclick={() => onresearch(cur ?? item!)}>{researchLabel(cur ?? item)}</Button></div>
            {:else if researchWhy(cur ?? item)}
              <p class="t-caption muted" data-panel-research-why>{researchWhy(cur ?? item)}</p>
            {/if}
          </section>

          <section class="block" in:swapIn={{ i: 4 }} aria-labelledby="wl-coin-th" data-panel-thesis={item.id}>
            <h3 id="wl-coin-th" class="t-label bh">Thesis</h3>
            <ThesisBlock subjectId={item.subject_id} name={nameOf(item)} compact headingLevel={4} />
          </section>

          <div class="go" in:swapIn={{ i: 5 }}>
            <Button variant="primary" href={`/research/coin/${item.subject_id}`} orb>Open the asset page</Button>
            <span class="spacer"></span>
            <Button variant="destructive" glyph="x" onclick={remove}>Stop watching</Button>
          </div>
        </div>
      {/key}
    {/if}
  </div>
</dialog>

<style>
  .sheet { width: 100vw; height: 100dvh; max-width: none; max-height: none; margin: 0; padding: var(--size-4); border: 0; background: transparent; display: grid; place-items: center; overflow: auto; }
  .sheet:not([open]) { display: none; }
  .sheet::backdrop { background: oklch(0.17 0 0 / 0.36); }
  .panel { width: min(100%, 760px); max-height: min(88dvh, 920px); overflow: auto; background: var(--bg-app); color: var(--fg); border: 1px solid var(--fg); border-radius: var(--radius-md); box-shadow: 8px 8px 0 var(--card-shadow); view-transition-class: pop; }
  .head { position: sticky; top: 0; z-index: 1; display: flex; justify-content: space-between; align-items: start; gap: var(--size-4); padding: var(--size-5) var(--size-5) var(--size-3); background: var(--bg-app); border-bottom: 1px solid var(--border-subtle); }
  .who { min-width: 0; }
  .kicker { margin: 0; color: var(--fg-muted); }
  .title { margin: var(--size-1) 0 0; font-size: var(--text-h1); line-height: var(--text-h1-lh); letter-spacing: var(--tracking-h1); font-weight: 500; overflow-wrap: anywhere; }
  .body { display: grid; gap: var(--size-5); padding: var(--size-4) var(--size-5) var(--size-5); }
  .lead { display: grid; gap: var(--size-1); margin: 0; }
  .move { display: inline-flex; align-items: center; gap: var(--size-1); font-family: var(--font-mono); font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); letter-spacing: var(--tracking-display); font-weight: 500; font-feature-settings: "calt" 0; }
  .move[data-dir="up"] { color: var(--fg-success); }
  .move[data-dir="down"] { color: var(--fg-danger); }
  .said { font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); font-weight: 500; text-wrap: pretty; }
  .figs { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--size-4); margin: 0; padding-top: var(--size-3); border-top: 2px solid var(--fg); }
  .figs div { display: grid; gap: 2px; align-content: start; min-width: 0; }
  .figs dt { color: var(--fg-muted); }
  .figs dd { margin: 0; overflow-wrap: anywhere; white-space: normal; }
  .sub, .muted { color: var(--fg-muted); }
  .block { display: grid; gap: var(--size-2); padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); }
  .bh { margin: 0; color: var(--fg-muted); }
  .view { display: flex; align-items: center; gap: var(--size-2); margin: 0; font-weight: 500; }
  .view.danger { color: var(--fg-danger); }
  .stamp { display: inline-block; margin: var(--size-2) 0 0; padding: 2px var(--size-2); border: 2px solid var(--fg); color: var(--fg); rotate: -2deg; }
  .live-dot { width: var(--size-2); height: var(--size-2); border-radius: var(--radius-pill); background: var(--fg); }
  .muted { margin: 0; }
  .alerts { display: grid; gap: var(--size-2); margin: 0; padding: 0; list-style: none; }
  .alerts li { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: var(--size-2); align-items: center; }
  .when { color: var(--fg-muted); }
  .go { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); }
  .spacer { flex: 1; }
  @media (width < 640px) {
    .sheet { padding: 0; place-items: end stretch; }
    .panel { width: 100%; max-height: 92dvh; border-radius: var(--radius-lg) var(--radius-lg) 0 0; box-shadow: none; border-width: 1px 0 0; }
    .figs { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .spacer { display: none; }
  }
  @media (width >= 1024px) { .move { font-size: var(--text-display); line-height: var(--text-display-lh); } }
  @media (prefers-reduced-motion: no-preference) {
    .sheet:global([open][data-plain]) .panel { animation: wl-panel-pop 200ms var(--ease-enter) both; }
    .live-dot { animation: wl-stage 1200ms var(--ease-in-place) infinite alternate; }
  }
  @keyframes -global-wl-panel-pop { from { opacity: 0; scale: 0.96; } }
</style>
