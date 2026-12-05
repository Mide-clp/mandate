<!--
  CoinCard: one watched coin (PopCard's pattern, docs/design/wireframes/watchlist.md). At rest: the kind as a kicker,
  the name, the move since it was added as the big figure (arrow, sign and word, the hue only as a second cue), the
  stored prices as a sparkline with the entry price dashed, then the price now against the price when added. It
  rises into place the first time it scrolls into view, leans up to 3 degrees toward the pointer and lifts off the
  Newsprint hard shadow on hover. A click opens the coin's panel (the page morphs the card into it). The stop
  watching control is a sibling of the card button, never inside it. A pending card (an add the server has not
  answered) shows the typed text and a pulsing line instead of figures, and cannot be opened or removed yet.
  Its line comes from the page's one batched history call (GET /api/watchlists/{id}/history?points=64), already from
  the add date and thinned by the core.
  A rejected or dropped coin stays, muted, under an ink stamp with the date ("Rejected Sat 11 Oct"), keeping its entry
  price and its move. Under the card, its research: while a deep dive runs a stage chip with a four step line (queued,
  researching, testing the case, writing the report), then the evidence score and value word with a link to the asset
  page; or why the list's switch did not queue one. The card menu (More actions) holds Research this coin..., Open the
  asset page and, after a separator, Stop watching.
  Research this (Research this stock for a stock, Research again once it has a report) is offered on every list's coins,
  tokens, protocols, projects and stocks, a Mandate pick once its research is 14 days old; unavailable with the reason
  otherwise. While the page is selecting (Select to research), the menu button becomes a checkbox and a click on the card
  ticks it instead of opening it; an item research cannot take shows its checkbox unavailable with the reason.
  On Portfolio ideas (the daily portfolio review's list, 14 Oct 2026) a card also carries its idea under the research
  strip: the position it fits next to, the AI's one line on why (the code's reason until the line is written), and
  three actions: Add to paper book (the book's own add, you choose how many and at what price), Research this (asks
  first, as from the menu) and Reject (the asset is rejected with Undo; the row stays, marked, and is never suggested
  again).
  Props: item, quote (the live price row), line (stored prices, oldest first; undefined while loading, null when the
  history did not answer), alert (an open alert for it, if any), i (stagger index), onopen, onremove, onresearch,
  selecting, selected, onselect(item, on), onaddbook(item), onreject(item) (the idea's actions).
  Its labels (Meme, Protocol, ...) sit as small chips on the kicker line and are read as part of the card's name.
  Where it lives (15 Oct 2026): the kicker names the chain from the core's place (Token · Solana, Coin · Native coin,
  Coin · Chain not known), and a token's address sits under the card, outside its button, with Copy and the chain's
  explorer (AddressRow). With no move to show the big line says why in a word (Checking price, Price unavailable, No
  entry price) and, when the core gave a reason, PriceNote takes the place of "since you added it".
  Hooks: [data-coin={item id}] on the card button, [data-card-menu={item id}] on the menu trigger, [data-remove={item id}]
  and [data-research={item id}] on the menu items, [data-rejected] on the cell, [data-research-strip={item id}],
  [data-pick={item id}] on the selection checkbox, [data-idea={item id}] with [data-idea-act="book" | "research" | "reject"],
  [data-place-strip={item id}] around the address row.
-->
<script lang="ts">
  import Glyph from '#lib/components/Glyph.svelte';
  import Button from '#lib/components/Button.svelte';
  import Tip from '#lib/components/tips/Tip.svelte';
  import { tilt } from '#lib/motion/pointer';
  import { reveal } from '#lib/motion/reveal';
  import { flashOnChange } from '#lib/motion/flash';
  import PriceSpark from './PriceSpark.svelte';
  import LabelChips from '#lib/components/LabelChips.svelte';
  import AddressRow from '#lib/components/AddressRow.svelte';
  import PriceNote from '#lib/components/PriceNote.svelte';
  import { placeSentence } from '#lib/components/place';
  import { sortLabels } from '#lib/labels';
  import { DropdownMenu } from 'bits-ui';
  import { kindLine, noMoveWord, nameOf, pct, price, day, moveOf, shortId, rejectedLine, stageWord, stageLive, stageStep, reportLine, canResearch, researchWhy, researchLabel } from './words';
  import type { WatchItem, ItemPrice, AlertRow } from './api';

  let { item, quote, line, alert, i = 0, onopen, onremove, onresearch, selecting = false, selected = false, onselect, onaddbook, onreject }:
    { item: WatchItem; quote?: ItemPrice; line?: { timestamp: string; price_value: number }[] | null; alert?: AlertRow; i?: number;
      onopen: (item: WatchItem) => void; onremove: (item: WatchItem) => void; onresearch: (item: WatchItem) => void;
      selecting?: boolean; selected?: boolean; onselect?: (item: WatchItem, on: boolean) => void;
      onaddbook?: (item: WatchItem) => void; onreject?: (item: WatchItem) => void } = $props();

  const move = $derived(moveOf(quote));
  const name = $derived(item.pending ? shortId(item.identifier.toUpperCase()) : nameOf(item));
  const points = $derived((line ?? []).map((h) => ({ t: Date.parse(h.timestamp), p: h.price_value })).filter((x) => Number.isFinite(x.t) && x.p > 0));
  const dir = $derived(move === null ? 'flat' : move > 0.05 ? 'up' : move < -0.05 ? 'down' : 'flat');
  const sparkLabel = $derived(`${name} price over ${points.length} stored points${item.entry_price !== null ? `, against ${price(item.entry_price)} when added` : ''}.`);
  const noMove = $derived(noMoveWord(item, quote));
  const moveWords = $derived(move === null ? noMove.toLowerCase() : dir === 'up' ? `up ${pct(move).slice(1)}` : dir === 'down' ? `down ${pct(move).slice(1)}` : 'flat');
  const where = $derived(item.place ? `${placeSentence(item.place)}, ` : '');
  const stamp = $derived(rejectedLine(item));
  const stage = $derived(stageWord(item.research));
  const running = $derived(stageLive(item.research));
  const step = $derived(stageStep(item.research));
  const report = $derived(reportLine(item.research));
  const researchable = $derived(canResearch(item));
  // a stock's kicker already says Stock: its chip is its sector instead
  // (and a protocol's or project's kicker already says so: no chip repeats it)
  const same: Record<string, string> = { stock: 'Stock', protocol: 'Protocol', project: 'Project' };
  const chips = $derived([...(item.kind === 'stock' && item.sector ? [item.sector] : []), ...(item.labels ?? []).filter((l) => l !== same[item.kind])]);
  const labelWords = $derived(sortLabels(chips).join(', '));
  const why = $derived(running ? 'A deep dive is already on its way.' : researchWhy(item));
  const verb = $derived(researchLabel(item));
  const pickable = $derived(researchable && !running);
  function tap() {
    if (selecting) { if (pickable) onselect?.(item, !selected); return; }
    onopen(item);
  }
</script>

<div class="cell" data-pending={item.pending ? 'true' : undefined} data-rejected={stamp ? 'true' : undefined} data-selected={selecting && selected ? 'true' : undefined} {@attach reveal(i)}>
  <button type="button" class="card fx-card" data-coin={item.id} data-dir={dir} disabled={item.pending}
    aria-haspopup={item.pending || selecting ? undefined : 'dialog'}
    aria-label={item.pending ? `Adding ${name}` : `${name}, ${where}${labelWords ? `${labelWords}, ` : ''}${stamp ? `${stamp}, ` : ''}${moveWords}${move === null ? '' : ' since added'}. ${selecting ? (pickable ? (selected ? 'Ticked to research. Untick.' : 'Tick to research.') : 'Cannot be ticked.') : 'Open details.'}`}
    onclick={tap}>
    <span class="face" use:tilt={{ max: item.pending ? 0 : 3 }}>
      <span class="kicker t-label"><span class="kind">{kindLine(item)}</span>{#if chips.length}<span class="labels"><LabelChips labels={chips} max={2} decorative /></span>{/if}{#if alert}<span class="chip t-micro" ><Glyph name="circle-alert" />Alert</span>{/if}</span>
      <span class="name">{name}</span>
      {#if stamp}<span class="stamp t-label" data-stamp>{stamp}</span>{/if}
      {#if item.pending}
        <span class="looking t-secondary">Looking it up and noting the price</span>
        <span class="bar" aria-hidden="true"></span>
      {:else}
        <span class="move" data-dir={dir}>
          {#if move === null}<span class="nomove" data-no-move={quote ? (quote.price === null ? 'unavailable' : 'no-entry') : 'checking'}>{noMove}</span>{:else}{#if dir !== 'flat'}<Glyph name={dir === 'up' ? 'arrow-up-right' : 'arrow-down-right'} size={20} />{/if}{pct(move)}{/if}
        </span>
        {#if quote?.why}<span class="since t-secondary"><PriceNote why={quote.why} price={quote.price} asOf={quote.as_of ?? null} /></span>
        {:else}<span class="since t-secondary">since you added it, {day(item.added_at)}</span>{/if}
        <span class="viz">
          {#if line === null}<span class="t-caption none">Stored prices are not answering.</span>
          {:else}<PriceSpark {points} entry={item.entry_price} key={item.id} label={sparkLabel} />{/if}
        </span>
        <span class="foot">
          <span class="fig"><span class="t-caption k">Now</span><span class="t-data v" use:flashOnChange={quote?.price ?? null}>{price(quote?.price)}</span></span>
          <span class="fig end"><span class="t-caption k">When added</span><span class="t-data v">{price(item.entry_price)}</span></span>
        </span>
      {/if}
    </span>
  </button>
  {#if !item.pending && selecting}
    <label class="pick" data-pick={item.id} title={pickable ? undefined : why}>
      <input type="checkbox" checked={selected} disabled={!pickable} aria-label={pickable ? `Tick ${name} to research` : `${name} cannot be ticked: ${why}`}
        onchange={(e) => onselect?.(item, (e.currentTarget as HTMLInputElement).checked)} />
    </label>
  {:else if !item.pending}
    <DropdownMenu.Root>
      <Tip text="More actions">
        {#snippet trigger(tp)}
          <DropdownMenu.Trigger>
            {#snippet child({ props })}
              <button {...tp} {...props} type="button" class="remove" data-card-menu={item.id} aria-label={`More actions for ${name}`}><Glyph name="ellipsis" /></button>
            {/snippet}
          </DropdownMenu.Trigger>
        {/snippet}
      </Tip>
      <DropdownMenu.Portal>
        <DropdownMenu.Content align="end" sideOffset={6} loop class="wl-menu" data-motion="exit">
          <DropdownMenu.Item class="wl-menu-item t-secondary" textValue={verb} data-research={item.id}
            disabled={!researchable || running} onSelect={() => onresearch(item)}>
            <Glyph name="scan-search" /><span class="text">{verb}...{#if !researchable || running}<span class="t-caption wl-menu-why">{why}</span>{/if}</span>
          </DropdownMenu.Item>
          <DropdownMenu.Item textValue="Open the asset page">
            {#snippet child({ props })}
              <a {...props} class="wl-menu-item t-secondary" href={`/research/coin/${item.subject_id}`}><Glyph name="arrow-up-right" /><span class="text">Open the asset page</span></a>
            {/snippet}
          </DropdownMenu.Item>
          <DropdownMenu.Separator class="wl-menu-sep" />
          <DropdownMenu.Item class="wl-menu-item t-secondary" data-variant="destructive" textValue="Stop watching" data-remove={item.id} onSelect={() => onremove(item)}>
            <Glyph name="x" /><span class="text">Stop watching</span>
          </DropdownMenu.Item>
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  {/if}
  {#if !item.pending && item.place?.address}
    <div class="place" data-place-strip={item.id}><AddressRow place={item.place} {name} /></div>
  {/if}
  {#if !item.pending}
    {#if stage || report || item.research_note}
      <div class="strip" data-research-strip={item.id} data-stage={item.research?.stage ?? 'none'}>
        {#if stage}
          <span class="stage t-label" data-live={running ? 'true' : undefined}><span class="dot" aria-hidden="true"></span>{stage}</span>
          {#if running}<span class="steps" role="img" aria-label={`Step ${step} of 4`}>{#each [1, 2, 3, 4] as n (n)}<span class="tick" data-on={n <= step ? 'true' : undefined}></span>{/each}</span>{/if}
          {#if item.research?.place}<a class="t-secondary place" href="/research/admin/queue" data-research-place={item.id}>{item.research.place}<span class="sr-only">: see the queue</span></a>{/if}
        {/if}
        {#if report && !running}
          <span class="report t-secondary">{report}</span>
          <a class="t-secondary go" href={`/research/coin/${item.subject_id}`}>Asset page<span class="sr-only"> for {name}</span></a>
        {:else if !stage && item.research_note}
          <span class="t-caption note">{item.research_note}</span>
        {/if}
      </div>
    {/if}
    {#if item.idea}
      <div class="idea" data-idea={item.id}>
        <p class="t-secondary iw"><span class="t-label k">Next to {item.idea.source_ticker}</span> {item.idea.why_line || item.idea.reason}</p>
        {#if item.idea.why_line}<p class="t-caption k">{item.idea.reason}</p>{/if}
        <div class="ia">
          <Button variant="neutral" size="sm" glyph="coins" data-idea-act="book" aria-haspopup="dialog"
            unavailable={stamp ? 'You rejected it; it stays here, marked.' : undefined} onclick={() => onaddbook?.(item)}>Add to paper book</Button>
          <Button variant="neutral" size="sm" glyph="scan-search" data-idea-act="research" aria-haspopup="dialog"
            unavailable={!researchable || running ? why : undefined} onclick={() => onresearch(item)}>{verb}</Button>
          {#if !stamp}<Button variant="ghost" size="sm" glyph="ban" data-idea-act="reject" onclick={() => onreject?.(item)}>Reject</Button>{/if}
        </div>
      </div>
    {/if}
  {/if}
</div>

<style>
  .labels { display: inline-flex; min-width: 0; overflow: hidden; color: var(--fg); }
  /* a long sector chip gives way, never the kind: the chip is cut at the kicker's edge with an ellipsis */
  .labels :global([data-component="LabelChips"]) { flex-wrap: nowrap; min-width: 0; }
  .labels :global([data-label]) { min-width: 0; }
  .labels :global(.chip) { display: block; min-width: 0; overflow: hidden; text-overflow: ellipsis; line-height: var(--size-5); }
  .kind { flex: none; white-space: nowrap; }
  .cell { position: relative; min-width: 0; display: grid; }
  .card { display: grid; width: 100%; min-height: 268px; padding: 0; border: 0; border-radius: var(--radius-md); color: var(--fg); font: inherit; text-align: left; cursor: pointer; }
  .card:disabled { cursor: progress; }
  .card:focus-visible { outline: 2px solid var(--fg); outline-offset: 3px; }
  .face { display: grid; grid-template-rows: auto auto auto auto 1fr auto; gap: var(--size-1); padding: var(--size-5) var(--size-5) var(--size-4); min-width: 0; }
  .kicker { display: flex; align-items: center; gap: var(--size-2); min-width: 0; min-height: var(--size-6); padding-right: calc(var(--size-8) + var(--size-3)); color: var(--fg-muted); }
  .chip { display: inline-flex; align-items: center; gap: 4px; padding: 0 6px; height: 20px; color: var(--bg-app); background: var(--fg); clip-path: polygon(4px 0, 100% 0, 100% calc(100% - 4px), calc(100% - 4px) 100%, 0 100%, 0 4px); text-transform: none; }
  .name { margin-top: var(--size-2); font-size: var(--text-h1); line-height: var(--text-h1-lh); letter-spacing: var(--tracking-h1); font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .move { display: inline-flex; align-items: center; gap: var(--size-1); font-family: var(--font-mono); font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); letter-spacing: var(--tracking-display); font-weight: 500; font-feature-settings: "calt" 0; }
  .move[data-dir="up"] { color: var(--fg-success); }
  .move[data-dir="down"] { color: var(--fg-danger); }
  .since { color: var(--fg-muted); }
  .nomove { display: block; padding: var(--size-3) 0; font-family: var(--font-sans); font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); color: var(--fg-muted); }
  .viz { display: block; align-self: end; margin-top: var(--size-3); min-width: 0; }
  .none { color: var(--fg-muted); }
  .foot { display: flex; justify-content: space-between; gap: var(--size-3); margin-top: var(--size-3); padding-top: var(--size-2); border-top: 1px solid var(--border-subtle); }
  .fig { display: grid; gap: 2px; min-width: 0; }
  .fig.end { text-align: right; }
  .k { color: var(--fg-muted); }
  .looking { margin-top: var(--size-2); color: var(--fg-muted); }
  .bar { display: block; align-self: end; height: 2px; margin-top: var(--size-6); background: var(--fg); transform-origin: left; opacity: 0.4; }
  .pick { position: absolute; top: var(--size-4); right: var(--size-4); z-index: 1; display: grid; place-items: center; width: var(--size-8); height: var(--size-8); border: 1px solid var(--fg); border-radius: var(--radius-pill); background: var(--bg-app); cursor: pointer; }
  .pick:has(input:disabled) { border-color: var(--border-subtle); cursor: default; }
  .pick input { width: var(--size-4); height: var(--size-4); margin: 0; accent-color: var(--fg); cursor: inherit; }
  .pick:has(input:focus-visible) { outline: 2px solid var(--ring); outline-offset: 2px; }
  .cell[data-selected] .card { outline: 2px solid var(--fg); outline-offset: 3px; }
  .remove { position: absolute; top: var(--size-4); right: var(--size-4); z-index: 1; display: grid; place-items: center; width: var(--size-8); height: var(--size-8); padding: 0; border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); background: var(--bg-app); color: var(--fg-muted); cursor: pointer; }
  .remove::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: currentColor; opacity: 0; pointer-events: none; }
  @media (hover: hover) { .remove:hover { color: var(--fg-danger); border-color: var(--fg-danger); } .remove:hover::after { opacity: var(--layer-hover); } }
  .remove:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; color: var(--fg); }
  .stamp { justify-self: start; margin-top: var(--size-1); padding: 2px var(--size-2); border: 2px solid var(--fg); color: var(--fg); rotate: -3deg; }
  .cell[data-rejected] .name, .cell[data-rejected] .move, .cell[data-rejected] .foot { color: var(--fg-muted); }
  .cell[data-rejected] .viz :global([data-component="PriceSpark"] .plot) { opacity: 0.45; filter: grayscale(1); }
  .place { margin-top: var(--size-2); padding: 0 var(--size-1); min-width: 0; }
  .strip { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); margin-top: var(--size-2); padding: var(--size-2) var(--size-1) 0; min-width: 0; }
  .stage { display: inline-flex; align-items: center; gap: var(--size-2); color: var(--fg); }
  .dot { width: var(--size-2); height: var(--size-2); border-radius: var(--radius-pill); background: var(--fg-muted); }
  .stage[data-live] .dot { background: var(--fg); }
  .strip[data-stage="failed"] .stage { color: var(--fg-danger); }
  .strip[data-stage="failed"] .dot { background: var(--fg-danger); }
  .steps { display: inline-grid; grid-template-columns: repeat(4, var(--size-4)); gap: 2px; }
  .tick { height: 2px; background: var(--border); }
  .tick[data-on] { background: var(--fg); }
  .report { color: var(--fg); font-weight: 500; }
  .go { color: var(--fg); text-decoration: underline; text-underline-offset: 3px; }
  .go:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .place { color: var(--fg-muted); text-decoration: underline 1px; text-underline-offset: 3px; overflow-wrap: anywhere; }
  .note { color: var(--fg-muted); }
  .idea { display: grid; gap: var(--size-2); margin-top: var(--size-2); padding: var(--size-3) var(--size-1) 0; border-top: 1px solid var(--border-subtle); min-width: 0; }
  .idea p { margin: 0; overflow-wrap: anywhere; }
  .iw .k { margin-right: var(--size-1); }
  .ia { display: flex; flex-wrap: wrap; gap: var(--size-2); }
  :global(.wl-menu) { z-index: var(--z-popover); min-width: 200px; max-width: calc(100vw - 32px); padding: var(--size-1); border: 1px solid var(--border-subtle); border-radius: var(--radius-lg); background: var(--bg-popover); box-shadow: var(--shadow-ambient); }
  :global(.wl-menu-item) { position: relative; display: flex; text-decoration: none; align-items: center; gap: var(--size-2); min-height: var(--row-nav); padding: 0 var(--size-2); border-radius: var(--radius-md); color: var(--fg); cursor: pointer; outline: none; }
  :global(.wl-menu-item::after) { content: ""; position: absolute; inset: 0; border-radius: inherit; background: var(--fg); opacity: 0; pointer-events: none; }
  :global(.wl-menu-item[data-highlighted]::after) { opacity: var(--layer-focus); }
  :global(.wl-menu-item[data-variant="destructive"]) { color: var(--fg-danger); }
  :global(.wl-menu-item[data-disabled]) { color: var(--fg-muted); cursor: default; }
  :global(.wl-menu-item .text) { display: grid; padding: var(--size-1) 0; }
  :global(.wl-menu-why) { max-width: 240px; color: var(--fg-muted); }
  :global(.wl-menu-sep) { height: 1px; margin: var(--size-1) 0; background: var(--border-subtle); }
  @media (width < 1024px) { :global(.wl-menu-item) { min-height: var(--row-touch); padding: 0 var(--size-3); } }
  @media (width >= 1024px) { .move { font-size: var(--text-display); line-height: var(--text-display-lh); } }
  @media (width < 1024px) { .card { min-height: 0; } .remove, .pick { width: var(--row-touch); height: var(--row-touch); top: var(--size-3); right: var(--size-3); } .kicker { padding-right: var(--size-12); } }

  @media (prefers-reduced-motion: no-preference) {
    .cell:global([data-reveal="wait"]) { opacity: 0; }
    .cell:global([data-reveal="in"]) { animation: wl-rise 560ms calc(var(--i, 0) * 70ms) var(--ease-studio) both; }
    .bar { animation: wl-pending 1200ms var(--ease-in-place) infinite alternate; }
    .remove:active { scale: 0.92; transition: scale var(--motion-fast) var(--ease-enter); }
    .cell:global([data-reveal="in"]) .stamp { animation: wl-stamp 360ms calc(var(--i, 0) * 70ms + 420ms) var(--ease-studio) both; }
    .stage[data-live] .dot { animation: wl-stage 1200ms var(--ease-in-place) infinite alternate; }
  }
  @keyframes -global-wl-stamp { from { opacity: 0; scale: 1.6; rotate: -12deg; } 70% { opacity: 1; scale: 0.96; } }
  @keyframes -global-wl-stage { from { opacity: 0.25; scale: 0.7; } }
  @keyframes -global-wl-rise { from { opacity: 0; transform: perspective(900px) translateY(28px) rotateX(9deg); } }
  @keyframes -global-wl-pending { from { scale: 0.08 1; } to { scale: 1 1; } }
</style>
