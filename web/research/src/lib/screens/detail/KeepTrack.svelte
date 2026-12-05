<!--
  KeepTrack: "Add to a list" and "Add to the book" on the asset page (M7). Each opens a small sheet (a modal dialog on
  desk, a bottom sheet on phones) that reuses the screen's own flow: the list sheet picks a watchlist and sends the
  Watchlists add (useAddItem, the price noted the moment it lands, Undo in the toast); the book sheet picks a paper
  book and shows the Portfolio change form (ChangeForm) with this asset filled in, so the change still goes through
  its review dialog. The sheet is a Bits Dialog (portalled like the ConfirmDialog), so that review dialog stacks above
  it. Only assets the price sources can price get the two actions (tokens, coins, stocks, currencies).
  Paper only: nothing here moves real money or spends AI money.
  Above the two actions, the lists the asset is on (Mandate picks first), each a link that opens that list, with the
  price it was added at; or a line saying it is on none.
  Props: subject ({ id, kind, chain, identifier, name }), labels (the two buttons' words, default "Add to a list" and
  "Add to the book"; the theme page's Best upside now says "Add to watchlist" and "Add to paper book"), lists (show the
  lists the asset is on above the buttons; default true, off on the theme page where the buttons sit in a row).
  Hooks: [data-keep="list" | "book"], [data-keep-sheet], [data-on-lists] with one [data-on-list={list id}] per list.
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import { Dialog } from 'bits-ui';
  import Button from '#lib/components/Button.svelte';
  import Skeleton from '#lib/components/Skeleton.svelte';
  import { createQuery } from '@tanstack/svelte-query';
  import { keys } from '#lib/query/keys';
  import { listPortfolios } from '#lib/api';
  import { listWatchlists } from '#lib/screens/watchlist/api';
  import { useAddItem, useRemoveItem, useSubjectLists } from '#lib/screens/watchlist/query';
  import { useHoldings } from '#lib/screens/portfolio/query';
  import ChangeForm from '#lib/screens/portfolio/ChangeForm.svelte';
  import { apiWords, price } from '#lib/screens/watchlist/words';

  type Subj = { id: string; kind: string; chain: string | null; identifier: string | null; name: string | null };
  let { subject, labels = { list: 'Add to a list', book: 'Add to the book' }, lists: showLists = true }:
    { subject: Subj; labels?: { list: string; book: string }; lists?: boolean } = $props();
  const uid = $props.id();

  const LIST_KIND: Record<string, 'crypto' | 'coin' | 'stock'> = { token: 'crypto', memecoin: 'crypto', coin: 'coin', stock: 'stock' };
  const BOOK_KIND: Record<string, 'crypto' | 'stock' | 'fx'> = { token: 'crypto', memecoin: 'crypto', coin: 'crypto', stock: 'stock', fx: 'fx' };
  const ticker = $derived((subject.name ?? subject.identifier ?? 'this asset').toUpperCase());
  const canList = $derived(subject.kind in LIST_KIND);
  const canBook = $derived(subject.kind in BOOK_KIND);

  // The lists and books are read only once a sheet is asked for (same keys as the Watchlists and Portfolio screens).
  let asked = $state<{ list: boolean; book: boolean }>({ list: false, book: false });
  const lists = createQuery(() => ({ queryKey: keys.watchlist.all(), queryFn: listWatchlists, staleTime: 60_000, enabled: asked.list }));
  const books = createQuery(() => ({ queryKey: keys.portfolio.list({ portfolios: true }), queryFn: listPortfolios, staleTime: 60_000, enabled: asked.book }));
  const onLists = useSubjectLists(() => (showLists ? subject.id : null));
  const add = useAddItem();
  const removeItem = useRemoveItem();

  let open = $state(false);
  let mode = $state<'list' | 'book'>('list');
  let listId = $state<string | null>(null);
  let note = $state('');
  let err = $state('');
  let bookId = $state<string | null>(null);
  const holdings = useHoldings(() => (mode === 'book' && open ? bookSel : null));

  function openSheet(m: 'list' | 'book') {
    mode = m; err = ''; note = '';
    asked = { ...asked, [m]: true };
    open = true;
  }
  // The operator's pick, else the first user list and the book with the most open positions.
  const listSel = $derived(listId ?? lists.data?.find((l) => l.owner === 'user')?.id ?? lists.data?.[0]?.id ?? null);
  const bookSel = $derived(bookId ?? [...(books.data ?? [])].sort((a, b) => b.open_positions - a.open_positions)[0]?.id ?? null);
  function close() { open = false; }

  function watch() {
    const target = (lists.data ?? []).find((l) => l.id === listSel);
    if (!target) { err = 'Pick a list first.'; return; }
    err = '';
    add.mutate({ listId: target.id, spec: { identifier: subject.identifier ?? '', asset_type: LIST_KIND[subject.kind], subject_id: subject.id, note: note.trim() || undefined }, temp: `pending:${Date.now()}` }, {
      onSuccess: (it) => {
        close();
        toast(it.entry_price !== null ? `Watching ${ticker} on ${target.name} from ${price(it.entry_price)}.` : `Watching ${ticker} on ${target.name}.`, {
          duration: 8000,
          action: { label: 'Undo', onClick: () => removeItem.mutate({ item: it }, {
            onSuccess: () => toast(`Undone. ${ticker} is off ${target.name}.`),
            onError: (e) => toast(`Undo failed: ${apiWords((e as Error).message)}.`),
          }) },
        });
      },
      onError: (e) => { err = `Could not add ${ticker}. ${apiWords((e as Error).message)}.`; },
    });
  }
</script>

{#if showLists && onLists.data}
  <div class="on" data-on-lists>
    {#if onLists.data.length}
      <span class="t-label lab">On {onLists.data.length === 1 ? 'one list' : `${onLists.data.length} lists`}</span>
      <ul class="lists">
        {#each onLists.data as l (l.item_id)}
          <li data-on-list={l.watchlist_id}><a class="t-secondary lnk" href={`/research/admin/watchlist?list=${encodeURIComponent(l.watchlist_id)}`}>{l.name}</a><span class="t-caption muted">{l.entry_price !== null ? ` from ${price(l.entry_price)}` : ''}, {l.added_by === 'mandate' ? 'added by the desk' : 'added by you'}</span></li>
        {/each}
      </ul>
    {:else}
      <span class="t-secondary muted">Not on any list yet. Add to watchlist puts it on the desk watchlist; Add to a list puts it on yours.</span>
    {/if}
  </div>
{/if}
{#if canList || canBook}
  <div class="keep">
    {#if canList}<Button variant="neutral" size="md" glyph="plus" data-keep="list" aria-haspopup="dialog" onclick={() => openSheet('list')}>{labels.list}</Button>{/if}
    {#if canBook}<Button variant="neutral" size="md" glyph="coins" data-keep="book" aria-haspopup="dialog" onclick={() => openSheet('book')}>{labels.book}</Button>{/if}
  </div>
{:else}
  <p class="t-secondary muted">Only tokens, coins, stocks and currencies can be watched or held; {ticker} has no price to follow.</p>
{/if}

<Dialog.Root bind:open>
  <Dialog.Portal>
  <Dialog.Overlay class="keep-scrim" />
  <Dialog.Content class="keep-panel" data-keep-sheet={mode} aria-describedby={undefined}>
    <header class="head">
      <div>
        <p class="t-label kicker">{mode === 'list' ? 'Watchlists' : 'Portfolio · paper'}</p>
        <Dialog.Title class="keep-title">{mode === 'list' ? `Watch ${ticker}` : `Add ${ticker} to the book`}</Dialog.Title>
      </div>
      <Button variant="tool" glyph="x" aria-label="Close" title="Close (Esc)" onclick={close}>Close</Button>
    </header>
    <div class="body">
      {#if mode === 'list'}
        {#if lists.isPending}<Skeleton lines={3} />
        {:else if !(lists.data ?? []).length}
          <p class="t-secondary muted">You have no lists yet. Make one on the Watchlists page, then come back.</p>
          <div><Button variant="link" size="sm" href="/research/admin/watchlist">Open Watchlists</Button></div>
        {:else}
          <fieldset class="pick">
            <legend class="t-label lab">Which list</legend>
            {#each lists.data ?? [] as l (l.id)}
              <label class="opt"><input type="radio" name={`${uid}-list`} value={l.id} checked={listSel === l.id} onchange={() => (listId = l.id)} />
                <span>{l.name}</span><span class="t-caption muted">{l.items} coin{l.items === 1 ? '' : 's'}{l.owner === 'mandate' ? ' · the desk list' : ''}</span></label>
            {/each}
          </fieldset>
          <div class="field">
            <label class="t-label lab" for={`${uid}-note`}>Note (optional)</label>
            <input id={`${uid}-note`} class="inp" type="text" maxlength="400" placeholder="Why you are watching it" bind:value={note} />
          </div>
          {#if err}<p class="t-caption err" role="alert">{err}</p>{/if}
          <div class="go">
            <Button variant="primary" size="md" glyph="plus" pending={add.isPending} pendingLabel="Adding..." onclick={watch}>Watch it</Button>
            <span class="t-caption muted">Its price is noted the moment it is added.</span>
          </div>
        {/if}
      {:else}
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
          {#if bookSel}
            {#key bookSel}
              <ChangeForm pid={bookSel} holdings={holdings.data ?? []} subject={{ id: subject.id, ticker, asset_type: BOOK_KIND[subject.kind] }}
                ondone={(t) => { close(); toast(`Logged ${t} in the book. Paper only.`); }} />
            {/key}
          {/if}
        {/if}
      {/if}
    </div>
  </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  .keep { display: flex; flex-wrap: wrap; gap: var(--size-2); }
  .on { display: grid; gap: var(--size-1); margin-bottom: var(--size-3); min-width: 0; }
  .lists { display: flex; flex-wrap: wrap; gap: var(--size-1) var(--size-4); margin: 0; padding: 0; list-style: none; }
  .lists li { min-width: 0; overflow-wrap: anywhere; }
  .lnk { color: var(--fg); font-weight: 500; text-decoration: underline; text-underline-offset: 3px; }
  .lnk:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  p { margin: 0; }
  .muted, .lab, .kicker { color: var(--fg-muted); }
  .err { color: var(--fg-danger); }
  :global(.keep-scrim) { position: fixed; inset: 0; z-index: var(--z-dialog); background: oklch(0.17 0 0 / 0.36); }
  :global(.keep-panel) { position: fixed; z-index: var(--z-dialog); left: 50%; top: 8vh; translate: -50% 0; width: min(560px, calc(100vw - 32px)); max-height: min(84dvh, 820px); overflow: auto;
    background: var(--bg-app); color: var(--fg); border: 1px solid var(--fg); border-radius: var(--radius-md); box-shadow: 8px 8px 0 var(--card-shadow); }
  .head { position: sticky; top: 0; z-index: 1; display: flex; justify-content: space-between; align-items: start; gap: var(--size-4); padding: var(--size-5) var(--size-5) var(--size-3); background: var(--bg-app); border-bottom: 1px solid var(--border-subtle); }
  :global(.keep-title) { margin: var(--size-1) 0 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); font-weight: 500; overflow-wrap: anywhere; }
  .body { display: grid; gap: var(--size-4); padding: var(--size-4) var(--size-5) var(--size-5); }
  .pick { display: grid; gap: var(--size-1); margin: 0; padding: 0; border: 0; min-width: 0; }
  .opt { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: var(--size-2); align-items: center; min-height: var(--row-action); padding: 0 var(--size-2); border-bottom: 1px solid var(--border-subtle); cursor: pointer; }
  .opt input { cursor: pointer; }
  .opt:has(input:checked) { background: var(--bg-inset); }
  .opt:has(input:focus-visible) { outline: 2px solid var(--ring); outline-offset: -2px; }
  .field { display: grid; gap: 4px; }
  .inp { width: 100%; height: var(--size-8); padding: 0; border: 0; border-bottom: 1px solid var(--border-subtle); background: transparent; color: var(--fg); font: inherit; outline: none; border-radius: 0; }
  .inp:focus-visible { border-bottom: 2px solid var(--fg); outline: 2px solid var(--ring); outline-offset: 4px; }
  .go { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3); }
  @media (width < 640px) {
    :global(.keep-panel) { top: auto; bottom: 0; left: 0; translate: none; width: 100%; max-height: 92dvh; border-radius: var(--radius-lg) var(--radius-lg) 0 0; box-shadow: none; border-width: 1px 0 0; }
    .opt { min-height: var(--row-touch); }
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(.keep-panel) { animation: keep-sheet-in 260ms var(--ease-studio) both; }
  }
  @keyframes -global-keep-sheet-in { from { opacity: 0; translate: 0 18px; scale: 0.98; } }
</style>
