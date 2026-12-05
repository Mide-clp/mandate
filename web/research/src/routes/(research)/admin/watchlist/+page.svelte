<script lang="ts">
  /*
    Watchlists (migrate/watchlist, docs/design/wireframes/watchlist.md). The operator's own lists, migrated from the
    AlphaTrade watchlist page. Under the masthead: the lists as pills; the lede for the open list (how many coins
    are up since they were added, who leads, who lags) beside the price alert rule and any open alerts; the stage,
    every coin as a dot on one line by its move since added; then the coins as cards with their sparklines, the
    add bar and the sort. A card opens into its panel. Adding is optimistic with an Undo; stopping watching is too, since
    the core keeps the removed row for a few seconds (M7) and Undo puts it back; deleting a whole list keeps the
    confirm dialog, because nothing is kept to undo it. The price alerts are the in-app notifications about this list's
    coins that are not done yet (GET /api/notifications?list=&state=open, 15 Oct 2026); Mark done closes one (and
    acknowledges its alert) where it is listed, and the alert rule is edited in place (AlertRules).
    Research (fix/watch-and-research): a coin the operator added gets Research this coin in its card menu and its panel;
    the page reads the core's preview first (an open deep dive, when it was last researched, the expected cost and
    whether an AI service is on) and asks in the confirm dialog before one deep dive is queued. The list's switch
    "Research coins I add to this list" asks the same way before it turns on. Rejected coins stay on their lists, marked,
    sorted after the active ones, and Show rejected keeps them in or out.
    Group by (12 Oct 2026; the operator: "for mandate pick watchlist, is there a way to have it grouped by something, so
    it doesn't get crowded"): the sorted cards split into collapsible groups with their counts, by Label (the default),
    Stage, Chain, Source or Theme (once themes exist), or None; the order inside each group is the Sort's. The grouping
    and which groups are closed are the viewer's own (localStorage, best effort). Each card carries its labels as chips.
    Stocks (12 Oct 2026; the operator: "I can't do a deep dive for asset in watchlist not in mandate watchlist ... for both
    crypto and stock ... the mandate multi watchlist ability not to cluster everything together ability to group by a
    common shared something"): Research this is on every list's coins, tokens, protocols, projects and stocks (Research
    this stock for a stock; a Mandate pick once its research is 14 days old), and asks first with the cost and where the
    Deep research budget stands (spent: queued now, starts after the reset). Select to research ticks several cards, and
    one confirm queues a deep dive for each. Group by adds Kind and Sector; the grouping is remembered per list for this
    viewer, and a list opens on Kind when it mixes crypto and stocks, Sector when it holds stocks only, else Label.
  */
  import { flip } from 'svelte/animate';
  import { replaceState } from '$app/navigation';
  import { page } from '$app/state';
  import { toast } from 'svelte-sonner';
  import { Screen, Lede, Columns, BlockHead, Empty, Skeleton, Inspector, ConfirmDialog, Button, Glyph } from '#lib/components';
  import { groupItems, groupChoices, defaultGroup, isGroupBy, type GroupBy } from '#lib/screens/watchlist/group';
  import Banner from '#lib/shell/Banner.svelte';
  import { viewIn, viewOut } from '#lib/motion/choreo';
  import ListTabs from '#lib/screens/watchlist/ListTabs.svelte';
  import MoveStrip from '#lib/screens/watchlist/MoveStrip.svelte';
  import AddBar from '#lib/screens/watchlist/AddBar.svelte';
  import Toolbar, { type Sort } from '#lib/screens/watchlist/Toolbar.svelte';
  import CoinCard from '#lib/screens/watchlist/CoinCard.svelte';
  import CoinPanel from '#lib/screens/watchlist/CoinPanel.svelte';
  import AlertRules from '#lib/screens/watchlist/AlertRules.svelte';
  import { cardOut, flipMs } from '#lib/screens/watchlist/motion';
  import { useQueryClient } from '@tanstack/svelte-query';
  import { useWatchlists, useItems, usePrices, useAlertRules, useAddItem, useRemoveItem, useCreateList, useDeleteList, useListHistory, useUndoRemove, useResearchItem, useResearchOnAdd, fetchResearchPreview, fetchResearchCost, fetchBatchPreview, useResearchBatch } from '#lib/screens/watchlist/query';
  import { ApiError, putSubjectStatus, postUndo } from '#lib/api';
  import BookSheet from '#lib/screens/portfolio/BookSheet.svelte';
  import { lede as ledeOf, ranked, spreadCaption, nameOf, price, day, moveOf, apiWords, shortId, alertWords, hhmm, isRejected, researchCopy, costWords, canResearch, researchWhy, batchCopy, stageLive } from '#lib/screens/watchlist/words';
  import type { WatchItem, AlertRow } from '#lib/screens/watchlist/api';
  import { useNotes, useMarkDone } from '#lib/screens/notifications/query';
  import type { Note } from '#lib/screens/notifications/api';

  const lists = useWatchlists();
  const addItem = useAddItem();
  const removeItem = useRemoveItem();
  const createList = useCreateList();
  const deleteList = useDeleteList();
  const rules = useAlertRules();

  const store = {
    get: (k: string) => { try { return localStorage.getItem(k); } catch { return null; } },
    set: (k: string, v: string) => { try { localStorage.setItem(k, v); } catch { /* private window */ } },
  };

  // The open list: the ?list= in the address, else the one this viewer had open, else the first with coins.
  let chosen = $state<string | null>(page.url.searchParams.get('list') ?? store.get('mandate.watchlist.list'));
  let dir = $state(1);
  const all = $derived(lists.data ?? []);
  const current = $derived(all.find((l) => l.id === chosen) ?? all.find((l) => l.items > 0) ?? all[0] ?? null);
  const listId = $derived(current?.id ?? null);
  const items = useItems(() => listId);
  const prices = usePrices(() => listId);
  const lines = useListHistory(() => listId);
  const undoRemove = useUndoRemove();
  // The list's open notifications (alerts and the rest about its coins), shaped as the alert rows the cards read.
  const notes = useNotes(() => ({ list: listId ?? undefined, state: 'open', limit: 50 }), () => !!listId && !listId.startsWith('pending:'));
  const markDone = useMarkDone();
  const asAlert = (n: Note): AlertRow => ({ id: n.id, rule_id: null, subject_id: n.subject_id, thesis_id: null, severity: n.severity, title: n.title, body: n.body,
    payload: (n.payload ?? null) as AlertRow['payload'], created_at: n.last_at, acknowledged_at: n.acted_at, rule_type: n.kind });
  const alerts = $derived({ data: (notes.data?.rows ?? []).map(asAlert) });

  /** The grid's transition key: it changes when the operator turns to another list, not when a new list's pill
   *  swaps its temporary id for the server's (that would slide the same empty list out and in again). */
  let viewKey = $state<string | null>(null);
  const shownKey = $derived(viewKey ?? listId);
  function pick(id: string, d: number, turn = true) {
    if (id === listId) return;
    dir = d; chosen = id; addError = '';
    if (turn) viewKey = id;
    if (!id.startsWith('pending:')) {
      store.set('mandate.watchlist.list', id);
      const u = new URL(page.url.href); u.searchParams.set('list', id);
      replaceState(u, {});
    }
  }

  let sort = $state<Sort>((['newest', 'best', 'worst', 'name'] as const).find((s) => s === store.get('mandate.watchlist.sort')) ?? 'newest');
  $effect(() => store.set('mandate.watchlist.sort', sort));

  const rows = $derived(items.data ?? []);
  // Rejected coins stay on the list, marked; Show rejected keeps them in (the default) or out. The viewer's own choice.
  let showRejected = $state(store.get('mandate.watchlist.rejected') !== 'out');
  $effect(() => store.set('mandate.watchlist.rejected', showRejected ? 'in' : 'out'));
  const rejectedCount = $derived(rows.filter(isRejected).length);
  const shown = $derived(showRejected ? rows : rows.filter((r) => !isRejected(r)));
  const sorted = $derived.by(() => {
    const q = prices.data;
    const m = (it: WatchItem) => moveOf(q?.[it.id]);
    const out = [...shown];
    // Pending adds stay first whatever the sort, so the operator sees the card they just asked for; rejected coins
    // sort after the active ones.
    const rank = (a: WatchItem, b: WatchItem, f: () => number) =>
      (a.pending ? -1 : b.pending ? 1 : isRejected(a) !== isRejected(b) ? (isRejected(a) ? 1 : -1) : f());
    if (sort === 'name') out.sort((a, b) => rank(a, b, () => nameOf(a).localeCompare(nameOf(b))));
    else if (sort === 'best' || sort === 'worst') out.sort((a, b) => rank(a, b, () => {
      const x = m(a), y = m(b);
      if (x === null) return y === null ? 0 : 1; // unknown moves sort last either way
      if (y === null) return -1;
      return sort === 'best' ? y - x : x - y;
    }));
    if (sort === 'newest') out.sort((a, b) => rank(a, b, () => 0));
    return out;
  });
  // Group by: the viewer's own choice per list (mandate.watchlist.group.<list id>), else the list's default (Kind for a
  // list mixing crypto and stocks, Sector for stocks only, Label for crypto only); a grouping this list cannot offer
  // (Theme before any coin has one) falls back to the default without losing the stored choice.
  let picked = $state<Record<string, GroupBy>>({});
  const groupKeyOf = (id: string) => `mandate.watchlist.group.${id}`;
  const storedGroup = (id: string | null): GroupBy | null => {
    if (!id) return null;
    if (picked[id]) return picked[id];
    const v = store.get(groupKeyOf(id));
    return isGroupBy(v) ? v : null;
  };
  const choices = $derived(groupChoices(rows));
  const fallback = $derived(defaultGroup(rows));
  const group = $derived(storedGroup(listId) ?? fallback);
  const groupNow = $derived(choices.some((c) => c.k === group) ? group : fallback);
  function setGroup(k: GroupBy) {
    if (!listId || listId.startsWith('pending:')) return;
    picked = { ...picked, [listId]: k };
    store.set(groupKeyOf(listId), k);
  }
  const grouped = $derived(groupItems(sorted, groupNow));
  const readClosed = (): Record<string, boolean> => { try { return JSON.parse(store.get('mandate.watchlist.closed') ?? '{}') ?? {}; } catch { return {}; } };
  let closed = $state<Record<string, boolean>>(readClosed());
  const closedKey = (key: string) => `${groupNow}:${key}`;
  function toggleGroup(key: string) {
    const k = closedKey(key);
    closed = { ...closed, [k]: !closed[k] };
    store.set('mandate.watchlist.closed', JSON.stringify(Object.fromEntries(Object.entries(closed).filter(([, v]) => v))));
  }
  const slug = (k: string) => k.toLowerCase().replace(/[^a-z0-9]+/g, '-');
  // a group's count word: stocks for a group of stocks, coins for crypto, assets for a mix
  const countWord = (xs: WatchItem[]) => {
    const st = xs.filter((x) => x.kind === 'stock').length;
    const w = st === xs.length ? 'stock' : st === 0 ? 'coin' : 'asset';
    return xs.length === 1 ? w : `${w}s`;
  };
  // Small groups sit side by side: the groups share the cards' column grid and each spans as many columns as it has
  // cards (never more than fit), so three one-coin groups take one row, not three.
  let groupsW = $state(0);
  const CARD_MIN = 300, GAP = 24;
  const cols = $derived(Math.max(1, Math.floor((groupsW + GAP) / (CARD_MIN + GAP))));
  const order = $derived(ranked(shown, prices.data));
  const lede = $derived(current ? ledeOf(current.name, shown, prices.data, { pending: prices.isPending, error: prices.isError, checkedAt: prices.dataUpdatedAt || null }) : null);

  const alertsBy = $derived.by(() => {
    // eslint-disable-next-line svelte/prefer-svelte-reactivity
    const m = new Map<string, AlertRow[]>();
    for (const a of alerts.data ?? []) if (a.subject_id) m.set(a.subject_id, [...(m.get(a.subject_id) ?? []), a]);
    return m;
  });
  const onList = $derived(new Set(rows.map((r) => r.subject_id)));
  const listAlerts = $derived((alerts.data ?? []).filter((a) => a.subject_id && onList.has(a.subject_id)));
  const symbolOf = (sid: string | null) => { const it = rows.find((r) => r.subject_id === sid); return it ? nameOf(it) : null; };

  let panel = $state<CoinPanel>();
  const openItem = (it: WatchItem) => { if (!it.pending) panel?.show(it); };
  const openById = (id: string) => { const it = rows.find((r) => r.id === id); if (it) openItem(it); };
  const openBySubject = (sid: string) => { const it = rows.find((r) => r.subject_id === sid); if (it) openItem(it); };

  // Add: optimistic card, toast with Undo (a compensating delete), a refusal back in the field with the text kept.
  let addError = $state('');
  let addText = $state('');
  function add(identifier: string, kind: 'crypto' | 'coin' | 'stock') {
    if (!listId || listId.startsWith('pending:')) return;
    const temp = `pending:${Date.now()}`;
    const target = listId;
    addError = '';
    addItem.mutate({ listId: target, spec: { identifier, asset_type: kind }, temp }, {
      onSuccess: (it) => {
        const n = nameOf(it);
        const auto = it.research?.stage === 'queued' ? ' A deep dive is queued for it.' : it.research_note ? ` ${it.research_note}` : '';
        toast((it.entry_price !== null ? `Watching ${n} from ${price(it.entry_price)}.` : `Watching ${n}. No price was found to note yet.`) + auto, {
          duration: 8000,
          action: { label: 'Undo', onClick: () => removeItem.mutate({ item: it }, {
            onSuccess: () => toast(`Undone. ${n} is off the list.`),
            onError: (e) => toast(`Undo failed: ${apiWords((e as Error).message)}.`),
          }) },
        });
      },
      onError: (e) => { addText = identifier; addError = `Could not add ${shortId(identifier)}. ${apiWords((e as Error).message)}.`; },
    });
  }

  // New list: optimistic pill, opened at once; Undo deletes it (it is empty, nothing is lost).
  let listError = $state('');
  function create(name: string) {
    const temp = `pending:${Date.now()}`;
    listError = '';
    pick(temp, 1);
    createList.mutate({ name, temp }, {
      onSuccess: (w) => {
        if (chosen === temp) pick(w.id, 1, false);
        toast(`Made the list ${w.name}.`, { duration: 8000, action: { label: 'Undo', onClick: () => deleteList.mutate({ id: w.id }, { onSuccess: () => toast(`Undone. ${w.name} is gone.`) }) } });
      },
      onError: (e) => { if (chosen === temp) chosen = null; listError = `Could not make the list ${name}. ${apiWords((e as Error).message)}.`; },
    });
  }

  // Stop watching: the card leaves at once and the toast offers Undo while the core keeps the row.
  function stopWatching(it: WatchItem) {
    const n = nameOf(it);
    removeItem.mutate({ item: it }, {
      onSuccess: (t) => {
        const token = t?.undo_token;
        if (!token) { toast(`Stopped watching ${n}.`); return; }
        toast(`Stopped watching ${n}.`, {
          duration: Math.max(4000, (t.undo_ms ?? 10_000) - 500),
          action: { label: 'Undo', onClick: () => undoRemove.mutate({ token, listId: it.watchlist_id }, {
            onSuccess: () => toast(`Undone. ${n} is back on the list.`),
            onError: (e) => toast(e instanceof ApiError && e.status === 409 ? `Too late to undo; ${n} is off the list.` : `Undo failed: ${apiWords((e as Error).message)}.`),
          }) },
        });
      },
      onError: (e) => toast(`Could not stop watching ${n}: ${apiWords((e as Error).message)}.`),
    });
  }
  // Mark done: the notification leaves the open list at once (and its alert is acknowledged); it stays in the record.
  function acknowledge(a: AlertRow) {
    markDone.mutate(a.id, { onError: (e) => toast(`Could not mark it done: ${apiWords((e as Error).message)}.`) });
  }

  // Research this coin: the core's preview first (never a stale cost), then the confirm (rung 2: it spends money). An
  // open deep dive, or a coin research cannot take, answers in a toast instead of a dialog with nothing to confirm.
  const qc = useQueryClient();

  // Portfolio ideas (the daily portfolio review's list): Add to paper book opens the book's own add (you choose how
  // many and at what price; nothing is added for you); Reject rejects the asset with Undo, and the row stays, marked.
  const BOOK_KIND: Record<string, 'crypto' | 'stock' | 'fx'> = { token: 'crypto', memecoin: 'crypto', coin: 'crypto', stock: 'stock', fx: 'fx' };
  let bookFor = $state<{ id: string; ticker: string; asset_type: 'crypto' | 'stock' | 'fx'; note: string } | null>(null);
  let bookOpen = $state(false);
  function addToBook(it: WatchItem) {
    bookFor = { id: it.subject_id, ticker: nameOf(it), asset_type: BOOK_KIND[it.kind] ?? 'crypto', note: it.idea?.why_line || it.idea?.reason || '' };
    bookOpen = true;
  }
  async function rejectIdea(it: WatchItem) {
    const n = nameOf(it);
    try {
      const t = await putSubjectStatus(it.subject_id, 'vetoed');
      toast(`Rejected ${n}. It stays on ${current?.name ?? 'the list'}, marked, and is not suggested again.`, {
        duration: Math.max(4000, t.undo_ms ?? 7000),
        action: { label: 'Undo', onClick: () => { if (!t.undo_token) return; postUndo(t.undo_token).then(() => { toast(`Undone. ${n} is not rejected.`); qc.invalidateQueries({ queryKey: ['watchlist'] }); }, (e) => toast(`Undo failed: ${apiWords((e as Error).message)}.`)); } },
      });
      setTimeout(() => qc.invalidateQueries({ queryKey: ['watchlist'] }), Math.max(1000, (t.undo_ms ?? 7000) + 500));
    } catch (e) { toast(`Could not reject ${n}: ${apiWords((e as Error).message)}.`); }
  }
  const researchItem = useResearchItem();
  let research = $state<{ item: WatchItem; title: string; body: string; confirm: string; waiting: boolean; later: string | null } | null>(null);
  let researchOpen = $state(false);
  let asking = $state<string | null>(null);
  async function askResearch(it: WatchItem) {
    if (asking) return;
    if (!canResearch(it)) { const why = researchWhy(it); if (why) toast(why); return; }
    asking = it.id;
    try {
      const p = await fetchResearchPreview(qc, it.id);
      const c = researchCopy(p);
      if (c.blocked) { toast(`${c.title}. ${c.body}`.replace(/\.\. /, '. ')); return; }
      research = { item: it, title: c.title, body: c.body, confirm: c.confirm, waiting: p.cost.all_off || p.cost.waiting || p.cost.kill_switch,
        later: c.waits ? (p.budget?.paused || p.budget?.halted ? 'until you resume' : `after the reset${p.budget?.until ? ` at ${p.budget.until}` : ''}`) : null };
      researchOpen = true;
    } catch (e) { toast(`Could not check ${nameOf(it)} for research: ${apiWords((e as Error).message)}.`); }
    finally { asking = null; }
  }
  async function confirmResearch() {
    const r = research!;
    const n = nameOf(r.item);
    await researchItem.mutateAsync({ item: r.item });
    toast(r.later ? `Queued a deep dive for ${n}. It starts ${r.later}.`
      : r.waiting ? `Queued a deep dive for ${n}. It waits in the queue until an AI service can run it.` : `Queued a deep dive for ${n}. Its card shows how it is going.`);
  }

  // Select to research: tick several cards, then one confirm queues a deep dive for each (the core answers per item).
  // the selection belongs to one list: turning to another list (or Done selecting) drops it
  let sel = $state<{ list: string; ids: string[] } | null>(null);
  const selecting = $derived(!!sel && sel.list === listId);
  const ticked = $derived(selecting ? sel!.ids : []);
  const setSelecting = (on: boolean) => { sel = on && listId ? { list: listId, ids: [] } : null; };
  const setTicked = (ids: string[]) => { if (sel) sel = { ...sel, ids }; };
  // a ticked card that left the list, or started a deep dive meanwhile, drops out of the selection
  const tickedRows = $derived(rows.filter((r) => ticked.includes(r.id) && canResearch(r) && !stageLive(r.research)));
  const pickable = $derived(shown.filter((r) => !r.pending && canResearch(r) && !stageLive(r.research)));
  function tick(it: WatchItem, on: boolean) { setTicked(on ? [...new Set([...ticked, it.id])] : ticked.filter((x) => x !== it.id)); }
  const researchBatch = useResearchBatch();
  let batch = $state<{ ids: string[]; title: string; body: string; rows: { label: string; value: string }[]; confirm: string } | null>(null);
  let batchOpen = $state(false);
  let askingBatch = $state(false);
  async function askBatch() {
    const l = current;
    if (!l || askingBatch || !tickedRows.length) return;
    askingBatch = true;
    try {
      const ids = tickedRows.map((r) => r.id);
      const bp = await fetchBatchPreview(qc, l.id, ids);
      const c = batchCopy(bp);
      if (c.blocked) { toast(`${c.title}. ${c.body}`); return; }
      batch = { ids: bp.items.filter((p) => p.researchable && !p.open).map((p) => p.item_id), title: c.title, body: c.body, rows: c.rows, confirm: c.confirm };
      batchOpen = true;
    } catch (e) { toast(`Could not check the ticked items for research: ${apiWords((e as Error).message)}.`); }
    finally { askingBatch = false; }
  }
  async function confirmBatch() {
    const l = current!;
    const b = batch!;
    const out = await researchBatch.mutateAsync({ listId: l.id, itemIds: b.ids });
    const refused = out.results.filter((r) => r.status !== 'queued');
    setSelecting(false);
    toast(`Queued ${out.queued} deep dive${out.queued === 1 ? '' : 's'}${refused.length ? `; ${refused.length} not queued (${refused.map((r) => r.name).join(', ')})` : ''}. Each card shows how it is going.`);
  }

  // The list switch: turning it on asks first (it spends money on every coin added later); turning it off is at once,
  // with Undo in the toast.
  const researchOnAdd = useResearchOnAdd();
  let onAdd = $state<{ id: string; name: string; body: string } | null>(null);
  let onAddOpen = $state(false);
  async function toggleResearch(on: boolean) {
    const l = current;
    if (!l || l.id.startsWith('pending:')) return;
    if (!on) {
      researchOnAdd.mutate({ id: l.id, on: false }, {
        onSuccess: () => toast(`Coins you add to ${l.name} are no longer researched.`, { duration: 8000, action: { label: 'Undo', onClick: () => researchOnAdd.mutate({ id: l.id, on: true }, { onSuccess: () => toast(`Undone. Coins you add to ${l.name} are researched again.`) }) } }),
        onError: (e) => toast(`Could not turn it off: ${apiWords((e as Error).message)}.`),
      });
      return;
    }
    try {
      const c = await fetchResearchCost(qc, l.id);
      const cost = costWords(c.usd);
      const ai = c.kill_switch ? ' The kill switch is on, so they wait until you resume.' : c.all_off ? ' No AI service is on, so they wait in the queue until you turn one on.' : '';
      onAdd = { id: l.id, name: l.name, body: `Each coin you add from now on gets one deep dive${cost ? `, ${cost} each${c.model ? ` with ${c.model}` : ''}` : ''}, only while today's budget has room and never twice at once. Coins already on the list are not researched.${ai}` };
      onAddOpen = true;
    } catch (e) { toast(`Could not read what research costs: ${apiWords((e as Error).message)}.`); }
  }
  async function confirmOnAdd() {
    const o = onAdd!;
    await researchOnAdd.mutateAsync({ id: o.id, on: true });
    toast(`Coins you add to ${o.name} are researched from now on.`, { duration: 8000, action: { label: 'Undo', onClick: () => researchOnAdd.mutate({ id: o.id, on: false }, { onSuccess: () => toast(`Undone. Coins you add to ${o.name} are not researched.`) }) } });
  }

  // Delete list: the confirm dialog (rung 2), because the core keeps nothing to undo it with.
  let deleteOpen = $state(false);
  async function confirmDelete() {
    const l = current!;
    const next = all.find((x) => x.id !== l.id && x.items > 0) ?? all.find((x) => x.id !== l.id) ?? null;
    await deleteList.mutateAsync({ id: l.id });
    if (next) pick(next.id, -1); else chosen = null;
    toast(`Deleted the list ${l.name}.`);
  }
  const cannotDelete = $derived(!current ? 'No list is open.' : current.owner === 'mandate' ? (current.purpose === 'portfolio_ideas' ? 'The desk keeps this list for the daily portfolio review\'s ideas, so it cannot be deleted.' : 'The desk keeps this list for its own picks, so it cannot be deleted.') : current.id.startsWith('pending:') ? 'This list is still being made.' : undefined);
  const errText = (q: { error: unknown }, path: string) => `GET ${path} returned ${(q.error as { status?: number })?.status ?? 'an error'}: ${(q.error as Error)?.message ?? 'no response'}.`;
  const pendingList = $derived(!!listId?.startsWith('pending:'));
</script>

<Screen id="watchlist" title="Watchlists" mastMeta={lists.data ? `${all.length} list${all.length === 1 ? '' : 's'}` : undefined}>
  {#snippet decision()}
    {#if lists.isError && !lists.data}
      <Banner kind="unavailable" heading="Mandate is not answering." text={errText(lists, '/api/watchlists')} action={{ label: 'Retry', onclick: () => lists.refetch() }} />
    {:else if lists.isPending}
      <Skeleton lines={3} />
    {:else}
      <div class="top">
        <div>
          <ListTabs lists={all} current={listId} panel="wl-coins" onpick={pick} oncreate={create} />
          {#if listError}<p class="t-caption err" role="alert">{listError}</p>{/if}
        </div>
        {#if current}
          <Columns>
            {#snippet main()}
              {#if lede}<Lede kicker={lede.kicker} figure={lede.figure} head={lede.head} detail={lede.detail} />{/if}
            {/snippet}
            {#snippet side()}
              <section class="alerts" aria-labelledby="wl-al-h">
                <BlockHead id="wl-al-h" label="Price alerts" meta={listAlerts.length ? `${listAlerts.length} open on this list` : 'none open on this list'} />
                <AlertRules rules={rules.data} list={{ id: current.id, name: current.name }} />
                {#if listAlerts.length}
                  <ul class="al">
                    {#each listAlerts.slice(0, 3) as a (a.id)}
                      <li class="al-li" data-alert={a.id} out:cardOut>
                        <button type="button" class="al-row fx-row" onclick={() => openBySubject(a.subject_id!)}><span>{alertWords(a, symbolOf(a.subject_id))}</span><span class="t-caption when" data-mask>{day(a.created_at)}</span></button>
                        <Button variant="ghost" size="sm" glyph="check" aria-label={`Mark done: ${alertWords(a, symbolOf(a.subject_id))}`} onclick={() => acknowledge(a)}>Mark done</Button>
                      </li>
                    {/each}
                  </ul>
                {/if}
              </section>
            {/snippet}
          </Columns>
          {#if rows.length && !pendingList}
            <section aria-labelledby="wl-sp-h">
              <BlockHead id="wl-sp-h" label="Move since added" meta={prices.dataUpdatedAt ? `each dot is a coin · prices checked ${hhmm(prices.dataUpdatedAt)}` : 'checking prices'} />
              <MoveStrip rows={order.map((r) => ({ id: r.it.id, name: nameOf(r.it), move: r.move }))} onopen={openById} label={`Move since added for ${order.length} coins on ${current.name}`} />
              <p class="t-secondary caption">{spreadCaption(order)}</p>
            </section>
          {/if}
        {:else}
          <Empty status="success" count={0} type="first-use" screen="watchlist.lists" heading="No lists yet." line="Make one with New list, then add coins to it by address or ticker." replacesHeading />
        {/if}
      </div>
    {/if}
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}
    {#if current}
      <div class="coins" id="wl-coins" role="tabpanel" aria-labelledby={`wl-tab-${current.id}`}>
        <BlockHead label={`On ${current.name}`} meta={`${rows.filter((r) => !r.pending && !isRejected(r)).length} watched${rejectedCount ? ` · ${rejectedCount} rejected` : ''} · prices every minute`} />
        <AddBar bind:error={addError} bind:text={addText} onadd={add} disabled={pendingList ? 'The list is still being made.' : undefined} />
        <Toolbar bind:sort group={groupNow} ongroup={setGroup} groups={choices} bind:showRejected {cannotDelete} ondelete={() => (deleteOpen = true)}
          research={pendingList ? undefined : (current.research_on_add ?? false)} onresearch={toggleResearch} rejected={rejectedCount}
          bind:selecting={() => (pendingList || !rows.length ? undefined : selecting), (v) => setSelecting(!!v)} />

        <div class="stack">
          {#key shownKey}
            <div class="view" in:viewIn={{ dir }} out:viewOut={{ dir }}>
              {#if items.isError}
                <Banner kind="unavailable" heading="This list is not answering." text={errText(items, `/api/watchlists/${listId}/items`)} action={{ label: 'Retry', onclick: () => items.refetch() }} />
              {:else if pendingList || (items.data && rows.length === 0)}
                <Empty status="success" count={0} type="first-use" screen="watchlist.coins" heading="Add the first coin." line="Paste a token address, or type a coin or stock ticker, above. Its price is noted the moment you add it." replacesHeading />
              {:else if items.isPending}
                <div class="grid" aria-busy="true"><Skeleton lines={4} /><Skeleton lines={4} /><Skeleton lines={4} /></div>
              {:else}
                {#if groupNow === 'none'}
                  <ul class="grid" aria-label={`On ${current.name}`}>
                    {#each sorted as it, i (it.id)}
                      <li animate:flip={{ duration: flipMs() }} out:cardOut>
                        <CoinCard item={it} quote={prices.data?.[it.id]} line={lines.isError ? null : lines.data?.[it.id]} alert={alertsBy.get(it.subject_id)?.[0]} {i} onopen={openItem} onremove={stopWatching} onresearch={askResearch}
                          {selecting} selected={ticked.includes(it.id)} onselect={tick} onaddbook={addToBook} onreject={rejectIdea} />
                      </li>
                    {/each}
                  </ul>
                {:else}
                  <div class="groups" data-grouped={groupNow} bind:clientWidth={groupsW} style:--cols={cols}>
                    {#each grouped as g (g.key)}
                      {@const gid = `wl-grp-${slug(g.key)}`}
                      {@const shut = !!closed[closedKey(g.key)]}
                      {@const span = Math.min(g.items.length, cols)}
                      <section class="grp" data-group={g.key} data-closed={shut ? 'true' : undefined} style:--span={span}>
                        <h3 class="gh-h">
                          <button type="button" class="gh fx-row" aria-expanded={!shut} aria-controls={gid} data-group-toggle={g.key} onclick={() => toggleGroup(g.key)}>
                            <span class="chev" aria-hidden="true"><Glyph name="chevron-down" /></span>
                            <span class="t-label gl">{g.label}</span>
                            <span class="t-data gn" data-count>{g.items.length}</span>
                            <span class="t-caption gw">{countWord(g.items)}</span>
                          </button>
                        </h3>
                        <ul class="grid" id={gid} aria-label={`${g.label} on ${current.name}`} hidden={shut}>
                          {#each g.items as it, i (it.id)}
                            <li animate:flip={{ duration: flipMs() }} out:cardOut>
                              <CoinCard item={it} quote={prices.data?.[it.id]} line={lines.isError ? null : lines.data?.[it.id]} alert={alertsBy.get(it.subject_id)?.[0]} {i} onopen={openItem} onremove={stopWatching} onresearch={askResearch}
                          {selecting} selected={ticked.includes(it.id)} onselect={tick} onaddbook={addToBook} onreject={rejectIdea} />
                            </li>
                          {/each}
                        </ul>
                      </section>
                    {/each}
                  </div>
                {/if}
                <p class="t-caption end">End of {current.name}. Tokens are priced from DexScreener, coins from CoinGecko, stocks from Yahoo Finance.</p>
              {/if}
            </div>
          {/key}
        </div>
        {#if selecting}
          <div class="pickbar" role="region" aria-label="Research the ticked items" data-pickbar>
            <p class="t-secondary pk-say" aria-live="polite">
              {#if tickedRows.length}<span class="t-data pk-n">{tickedRows.length}</span> ticked to research{:else}Tick the cards to research together{/if}
              <span class="pk-of">of {pickable.length} that can be researched now</span>
            </p>
            <div class="pk-do">
              {#if pickable.length && tickedRows.length < pickable.length}<Button variant="ghost" size="sm" onclick={() => setTicked(pickable.map((r) => r.id))}>Tick all</Button>{/if}
              {#if tickedRows.length}<Button variant="ghost" size="sm" onclick={() => setTicked([])}>Clear</Button>{/if}
              <Button variant="primary" size="sm" glyph="scan-search" data-research-ticked pending={askingBatch} pendingLabel="Checking..."
                unavailable={tickedRows.length ? undefined : 'Tick at least one card first.'} onclick={askBatch}>Research {tickedRows.length || ''}</Button>
            </div>
          </div>
        {/if}
      </div>
    {/if}
  {/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Coin" />{/snippet}
</Screen>

<CoinPanel bind:this={panel} list={current?.name ?? null} quotes={prices.data} alerts={alertsBy} onremove={stopWatching} onack={acknowledge}
  onresearch={(it) => { panel?.hide(true); askResearch(it); }} fresh={items.data ?? null} />
<BookSheet bind:open={bookOpen} subject={bookFor} note={bookFor?.note ?? ''} ondone={(t) => toast(`Logged ${t} in the book. Paper only.`)} />
{#if research && researchOpen}
  <ConfirmDialog bind:open={researchOpen} key="research" kind="DEEP DIVE" title={research.title} body={research.body}
    backOut="Not now" confirm={research.confirm} variant="primary" pendingLabel="Queueing..." onconfirm={confirmResearch} />
{/if}
{#if batch && batchOpen}
  <ConfirmDialog bind:open={batchOpen} key="research-batch" kind="DEEP DIVES" title={batch.title} body={batch.body} rows={batch.rows}
    backOut="Not now" confirm={batch.confirm} variant="primary" pendingLabel="Queueing..." onconfirm={confirmBatch} />
{/if}
{#if onAdd && onAddOpen}
  <ConfirmDialog bind:open={onAddOpen} key="research-on-add" kind="DEEP DIVE" title={`Research every coin you add to ${onAdd.name}?`} body={onAdd.body}
    backOut="Keep it off" confirm="Turn on" variant="primary" pendingLabel="Turning on..." onconfirm={confirmOnAdd} />
{/if}
{#if current && deleteOpen}
  <ConfirmDialog bind:open={deleteOpen} key="list-delete" kind="DELETE LIST" title={`Delete the list ${current.name}?`}
    body={`Its ${current.items} coin${current.items === 1 ? '' : 's'} and the prices you added them at go with it. The coins themselves stay in Research.`}
    backOut="Keep the list" confirm="Delete list" pendingLabel="Deleting..." onconfirm={confirmDelete} />
{/if}

<style>
  .top { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-6); }
  .err { margin: var(--size-1) 0 0; color: var(--fg-danger); }
  .alerts { display: grid; gap: var(--size-3); align-content: start; }
  .al { display: grid; margin: 0; padding: 0; list-style: none; }
  .al-li { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--size-2); align-items: center; border-bottom: 1px solid var(--border-subtle); }
  .al-row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--size-3); align-items: baseline; width: 100%; padding: var(--size-2) 0; border: 0; background: transparent; color: var(--fg); font: inherit; text-align: left; cursor: pointer; }
  .when { color: var(--fg-muted); }
  .caption { margin: 0; color: var(--fg-muted); }
  .coins { display: grid; gap: var(--size-4); }
  .stack { display: grid; overflow-x: clip; overflow-clip-margin: var(--size-2); }
  .view { grid-area: 1 / 1; min-width: 0; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr)); gap: var(--size-6); margin: 0; padding: 0; list-style: none; }
  .grid > li { display: grid; min-width: 0; }
  .grid[hidden] { display: none; }
  .groups { display: grid; grid-template-columns: repeat(var(--cols, 1), minmax(0, 1fr)); gap: var(--size-8) var(--size-6); align-items: start; }
  .grp { display: grid; gap: var(--size-4); grid-column: span var(--span, 1); min-width: 0; }
  .grp > .grid { grid-template-columns: repeat(var(--span, 1), minmax(0, 1fr)); }
  .gh-h { margin: 0; font: inherit; }
  .gh { display: flex; align-items: center; gap: var(--size-2); width: 100%; min-height: var(--size-8); padding: var(--size-2) 0 0; border: 0; border-top: 1px solid var(--fg); background: transparent; color: var(--fg); font: inherit; text-align: left; cursor: default; }
  .gh:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .chev { display: inline-flex; color: var(--fg-muted); }
  @media (prefers-reduced-motion: no-preference) { .chev { transition: rotate var(--motion-fast) var(--ease-in-place); } }
  [data-closed] .chev { rotate: -90deg; }
  .gn { margin-left: auto; font-weight: 500; }
  .gw { color: var(--fg-muted); }
  @media (width < 1024px) { .gh { min-height: var(--row-touch); } }
  .end { margin: var(--size-6) 0 0; color: var(--fg-muted); }
  /* after the cards, sticky to the bottom of the window while the list is on screen */
  .pickbar { position: sticky; bottom: var(--size-3); z-index: 2; display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between;
    gap: var(--size-2) var(--size-4); padding: var(--size-3) var(--size-4); border: 1px solid var(--fg); border-radius: var(--radius-md);
    background: var(--bg-app); box-shadow: 4px 4px 0 var(--card-shadow); }
  .pk-say { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--size-1) var(--size-2); margin: 0; }
  .pk-n { font-weight: 500; }
  .pk-of { color: var(--fg-muted); }
  .pk-do { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); }
  @media (prefers-reduced-motion: no-preference) { .pickbar { animation: wl-pick-in 200ms var(--ease-enter) both; } }
  @keyframes -global-wl-pick-in { from { opacity: 0; translate: 0 8px; } }
</style>
