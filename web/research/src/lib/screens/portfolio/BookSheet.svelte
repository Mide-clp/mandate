<!--
  BookSheet: "Add to paper book" for an asset that is not in the book yet (Portfolio ideas, 14 Oct 2026). The asset
  page's book sheet (KeepTrack) as a sheet of its own: a modal dialog on desk, a bottom sheet on phones, that picks a
  paper book and shows the Portfolio change form (ChangeForm) with the asset filled in, so you choose how many and at
  what price and the change still goes through its review dialog. The mandate never adds to the book itself; this is
  the operator's own add. Paper only: no real money moves.
  Props: open (bindable), subject ({ id, ticker, asset_type }), note (a line under the title: why it was suggested),
  ondone(ticker).
  Hooks: [data-book-sheet].
-->
<script lang="ts">
  import { Dialog } from 'bits-ui';
  import { createQuery } from '@tanstack/svelte-query';
  import Button from '#lib/components/Button.svelte';
  import Skeleton from '#lib/components/Skeleton.svelte';
  import { keys } from '#lib/query/keys';
  import { listPortfolios } from '#lib/api';
  import ChangeForm from './ChangeForm.svelte';
  import { useHoldings } from './query';

  let { open = $bindable(false), subject, note = '', ondone }:
    { open?: boolean; subject: { id: string; ticker: string; asset_type: 'crypto' | 'stock' | 'fx' } | null; note?: string; ondone?: (ticker: string) => void } = $props();
  const uid = $props.id();
  const books = createQuery(() => ({ queryKey: keys.portfolio.list({ portfolios: true }), queryFn: listPortfolios, staleTime: 60_000, enabled: open }));
  let bookId = $state<string | null>(null);
  const bookSel = $derived(bookId ?? [...(books.data ?? [])].sort((a, b) => b.open_positions - a.open_positions)[0]?.id ?? null);
  const holdings = useHoldings(() => (open ? bookSel : null));
</script>

<Dialog.Root bind:open>
  <Dialog.Portal>
    <Dialog.Overlay class="book-scrim" />
    <Dialog.Content class="book-panel" data-book-sheet aria-describedby={undefined}>
      <header class="head">
        <div>
          <p class="t-label kicker">Portfolio · paper</p>
          <Dialog.Title class="book-title">Add {subject?.ticker ?? 'it'} to the paper book</Dialog.Title>
          {#if note}<p class="t-secondary muted why">{note}</p>{/if}
        </div>
        <Button variant="tool" glyph="x" aria-label="Close" title="Close (Esc)" onclick={() => (open = false)}>Close</Button>
      </header>
      <div class="body">
        {#if books.isPending}<Skeleton lines={3} />
        {:else if !(books.data ?? []).length}
          <p class="t-secondary muted">There is no paper book yet. Start one on the Portfolio page.</p>
          <div><Button variant="link" size="sm" href="/research/admin/portfolio">Open Portfolio</Button></div>
        {:else}
          {#if (books.data ?? []).length > 1}
            <fieldset class="pick">
              <legend class="t-label lab">Which book</legend>
              {#each books.data ?? [] as b (b.id)}
                <label class="opt"><input type="radio" name={`${uid}-book`} value={b.id} checked={bookSel === b.id} onchange={() => (bookId = b.id)} /><span>{b.name}</span><span class="t-caption muted">{b.open_positions} open</span></label>
              {/each}
            </fieldset>
          {/if}
          {#if bookSel && subject}
            {#key bookSel}
              <ChangeForm pid={bookSel} holdings={holdings.data ?? []} {subject} ondone={(t) => { open = false; ondone?.(t); }} />
            {/key}
          {/if}
        {/if}
      </div>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  p { margin: 0; }
  .muted, .lab, .kicker { color: var(--fg-muted); }
  .why { margin-top: var(--size-1); overflow-wrap: anywhere; }
  :global(.book-scrim) { position: fixed; inset: 0; z-index: var(--z-dialog); background: oklch(0.17 0 0 / 0.36); }
  :global(.book-panel) { position: fixed; z-index: var(--z-dialog); left: 50%; top: 8vh; translate: -50% 0; width: min(560px, calc(100vw - 32px)); max-height: min(84dvh, 820px); overflow: auto;
    background: var(--bg-app); color: var(--fg); border: 1px solid var(--fg); border-radius: var(--radius-md); box-shadow: 8px 8px 0 var(--card-shadow); }
  .head { position: sticky; top: 0; z-index: 1; display: flex; justify-content: space-between; align-items: start; gap: var(--size-4); padding: var(--size-5) var(--size-5) var(--size-3); background: var(--bg-app); border-bottom: 1px solid var(--border-subtle); }
  :global(.book-title) { margin: var(--size-1) 0 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); font-weight: 500; overflow-wrap: anywhere; }
  .body { display: grid; gap: var(--size-4); padding: var(--size-4) var(--size-5) var(--size-5); }
  .pick { display: grid; gap: var(--size-1); margin: 0; padding: 0; border: 0; min-width: 0; }
  .opt { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: var(--size-2); align-items: center; min-height: var(--row-action); padding: 0 var(--size-2); border-bottom: 1px solid var(--border-subtle); cursor: pointer; }
  .opt input { cursor: pointer; }
  .opt:has(input:checked) { background: var(--bg-inset); }
  .opt:has(input:focus-visible) { outline: 2px solid var(--ring); outline-offset: -2px; }
  @media (width < 640px) {
    :global(.book-panel) { top: auto; bottom: 0; left: 0; translate: none; width: 100%; max-height: 92dvh; border-radius: var(--radius-lg) var(--radius-lg) 0 0; box-shadow: none; border-width: 1px 0 0; }
    .opt { min-height: var(--row-touch); }
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(.book-panel) { animation: book-sheet-in 260ms var(--ease-studio) both; }
  }
  @keyframes -global-book-sheet-in { from { opacity: 0; translate: 0 18px; scale: 0.98; } }
</style>
