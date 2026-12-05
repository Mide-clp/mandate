<!--
  Table: the one data table (tables skill, component-table, component-table-cell; revamp/research, operator decision
  11 Oct 2026: "table is wack it looks dead"). TanStack Table 9 sorts; groups, notes, medians, row verbs, the filter
  bar and the batch bar come from the declaration.

  Desk (1024 and up): a filter bar (search, presets with counts, a count meta), then a grid-laid table: a sticky
  32 px header under a 2 px ink rule whose bottom rule darkens once stuck, column labels that explain themselves on
  hover (dotted underline, one-sentence tip), the name column first in ink 500 over a muted line, figures right-aligned
  in mono with tabular digits, evidence scores with a 48 x 2 score rule, statuses as glyph plus word. Groups collapse;
  each group header carries its count, one muted line naming what its rows lack (so cells there stay blank instead of
  printing n/a down the column), and the medians aligned under their columns. A column that is empty on every row is
  dropped. One cursor band (10 percent tint and a 2 px ink bar) glides 80 ms from row to row (the DecisionQueue
  pattern); hover lays an 8 percent tint; row verbs are quiet, appearing on hover, on the cursor row and on focus.
  Selection: X or Space on the cursor row, or the checkbox that appears on hover; while anything is selected every
  checkbox shows and a floating batch bar holds the count, the batch verbs and Clear. Keys (list scope): J and K or
  the arrows move, Home and End, Page Up and Down, Enter opens, X selects, Escape clears selection then the cursor.
  One tab stop: only the cursor row's controls are tabbable. Rows the operator acted on leave with rowOut and arrive
  in their new group with rowIn; nothing else animates (sort, filter, cursor jumps). A changed figure gets the
  highlighter pass.

  Hand (under 1024): stacked cards, never a squeezed table: the name over its line, the figure top right, the status
  and the meta line under it, an overflow menu for the verbs. A pressed card lifts onto a hard 4 px ink offset
  (effects studio). Groups stay as collapsible section heads.

  Props: decl, rows, cursor (bindable key), selected (bindable keys), query (bindable search text), preset (bindable
  index), onopen(row), onaction(action, rows), state { loading, error, stale }, pending (row key to the verb in flight),
  moving (row keys whose next move should animate, e.g. after an undo), label (accessible name);
  snippets cell (custom cell), expanded (inline content), empty (shown when there are no rows at all), tools (extra
  filter bar content on the right).
-->
<script lang="ts" generics="T">
  import type { Snippet } from 'svelte';
  import { onMount, untrack } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { createTable } from '@tanstack/svelte-table';
  import { DropdownMenu } from 'bits-ui';
  import { features } from '#lib/table/features';
  import { type Decl, type Col, type RowAction, isNumeric, isData, absentValue, median, formatUsd, chanceCell, pct, compactUsd } from '#lib/table/types';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';
  import { rowIn, rowOut } from '#lib/motion/list';
  import { flashOnChange } from '#lib/motion/flash';
  import Banner from '#lib/shell/Banner.svelte';
  import Button from '../Button.svelte';
  import Glyph from '../Glyph.svelte';
  import StatusLozenge, { isStatus, stageWord, type Status } from '../StatusLozenge.svelte';
  import RelativeTime from '../RelativeTime.svelte';
  import Skeleton from '../Skeleton.svelte';
  import Tip from '../tips/Tip.svelte';

  let {
    decl, rows, cursor = $bindable(null), selected = $bindable([]), query = $bindable(''), preset = $bindable(0),
    onopen, onaction, state: view = {}, pending = {}, moving = [], label: tableLabel, cell, expanded, empty, tools,
  }: {
    decl: Decl<T>; rows: T[]; cursor?: string | null; selected?: string[]; query?: string; preset?: number;
    onopen?: (row: T) => void; onaction?: (action: string, rows: T[]) => void;
    state?: { loading?: boolean; error?: string | null; stale?: boolean }; pending?: Record<string, string>; moving?: string[];
    label?: string; cell?: Snippet<[{ row: T; col: Col<T> }]>; expanded?: Snippet<[T]>; empty?: Snippet; tools?: Snippet;
  } = $props();

  const desk = new MediaQuery('(width >= 1024px)', true);
  const uid = $props.id();
  const label = (r: T) => decl.rowLabel?.(r) ?? decl.rowKey(r);
  const noun = $derived(decl.search?.noun ?? 'rows');

  // Filter: the preset (a record or a test), then the search text.
  const passes = (r: T, i: number) => {
    const p = decl.presets?.[i];
    if (!p) return true;
    if (p.test) return p.test(r);
    return Object.entries(p.filter).every(([k, v]) => (r as Record<string, unknown>)[k] === v);
  };
  const needle = $derived(query.trim().toLowerCase());
  const filtered = $derived.by(() => {
    const out = rows.filter((r) => passes(r, preset));
    if (!needle || !decl.search) return out;
    return out.filter((r) => decl.search!.text(r).toLowerCase().includes(needle));
  });
  const presetCounts = $derived((decl.presets ?? []).map((_, i) => rows.filter((r) => passes(r, i)).length));
  const filteredOut = $derived(rows.length > 0 && filtered.length === 0);

  // Columns: the hand frame renders cards from every column; the desk drops select and actions when the declaration
  // has no selection or verbs, and any data column with no value on any row (component-table-cell).
  const populated = $derived(decl.columns.filter((c) => isData(c.kind) && rows.some((r) => !absentValue(c.accessor(r)))).map((c) => c.id));
  const cols = $derived(decl.columns.filter((c) => {
    if (c.desk === false) return false;
    if (c.kind === 'select') return !!decl.select;
    if (c.kind === 'actions') return !!decl.actions;
    if (!isData(c.kind) || c.keep || c.kind === 'name' || !rows.length) return true;
    return populated.includes(c.id);
  }));
  // The verbs column is an overlay at the row's right edge (it appears on hover and on the cursor row), so it takes
  // no width from the figures at rest.
  const gridCols = $derived(cols.filter((c) => c.kind !== 'actions'));
  const template = $derived(gridCols.map((c) => (c.width === 'fill' ? `minmax(${c.min ?? 0}px, 1fr)` : `${c.width}px`)).join(' '));
  const actionsWidth = $derived(cols.find((c) => c.kind === 'actions')?.width ?? 0);

  // svelte-ignore state_referenced_locally
  let sorting = $state(decl.sort ? [{ id: decl.sort.id, desc: decl.sort.desc }] : []);
  // svelte-ignore state_referenced_locally
  const table = createTable({
    _features: features,
    features,
    get data() { return filtered; },
    columns: decl.columns.filter((c) => isData(c.kind)).map((c) => ({
      id: c.id, accessorFn: (r: T) => { const v = c.accessor(r); return absentValue(v) ? undefined : v; },
      enableSorting: !!c.sortable, sortFn: isNumeric(c.kind) ? 'basic' : 'alphanumeric', sortUndefined: 'last',
    })),
    getRowId: (r: T) => decl.rowKey(r),
    state: { get sorting() { return sorting; } },
    onSortingChange: (u: unknown) => { sorting = typeof u === 'function' ? (u as (s: typeof sorting) => typeof sorting)(sorting) : (u as typeof sorting); },
  } as never) as unknown as { getRowModel: () => { rows: { id: string; original: T }[] } };
  const ordered = $derived(table.getRowModel().rows.map((r) => r.original));

  // Groups: fixed order, then first appearance, then `last` (unknowns sort last).
  const groupOf = (r: T): string => { const g = decl.group!; return typeof g.by === 'function' ? g.by(r) : String(r[g.by] ?? ''); };
  const groupLabel = (k: string) => decl.group?.labels?.[k] ?? stageWord[k] ?? (k || 'Unknown');
  type Section = { key: string; label: string; rows: T[]; note?: string; blank: string[] };
  const sections = $derived.by<Section[]>(() => {
    const g = decl.group;
    if (!g) return [{ key: '', label: '', rows: ordered, blank: [] }];
    const by: Record<string, T[]> = {};
    const seen: string[] = [];
    for (const r of ordered) { const k = groupOf(r); if (!by[k]) { by[k] = []; seen.push(k); } by[k].push(r); }
    const last = g.last ?? [];
    const order = g.order ?? [];
    const keys = [...order.filter((k) => by[k] && !last.includes(k)), ...seen.filter((k) => !order.includes(k) && !last.includes(k)), ...last.filter((k) => by[k])];
    return keys.map((key) => {
      const members = by[key];
      const note = typeof g.notes === 'function' ? g.notes(key, members) : g.notes?.[key];
      // A group with a note leaves blank the columns none of its rows can have yet; the note says why, once.
      const blank = note ? cols.filter((c) => isData(c.kind) && c.kind !== 'name' && members.every((r) => absentValue(c.accessor(r)))).map((c) => c.id) : [];
      return { key, label: groupLabel(key), rows: members, note, blank };
    });
  });
  // Collapsed: the declaration's list plus every group past collapseAfter; searching opens every group.
  let collapsedSet = $state<string[] | null>(null);
  const collapsed = $derived.by(() => {
    if (collapsedSet) return collapsedSet;
    const g = decl.group;
    if (!g) return [];
    const after = g.collapseAfter;
    return [...g.collapsed, ...(after !== undefined ? sections.slice(after).map((s) => s.key) : [])];
  });
  const isCollapsed = (k: string) => !needle && collapsed.includes(k);
  function toggleGroup(k: string) {
    const cur = collapsed;
    collapsedSet = cur.includes(k) ? cur.filter((x) => x !== k) : [...cur, k];
  }
  const visibleRows = $derived(sections.flatMap((s) => (isCollapsed(s.key) ? [] : s.rows)));
  const allSelected = $derived(visibleRows.length > 0 && visibleRows.every((r) => selected.includes(decl.rowKey(r))));
  const someSelected = $derived(!allSelected && visibleRows.some((r) => selected.includes(decl.rowKey(r))));
  const batch = $derived(selected.length > 0 && !!decl.select);
  const cursorRow = $derived(visibleRows.find((r) => decl.rowKey(r) === cursor));

  function toggleRow(r: T) { const k = decl.rowKey(r); selected = selected.includes(k) ? selected.filter((x) => x !== k) : [...selected, k]; }
  function toggleAll() { selected = allSelected ? [] : visibleRows.map(decl.rowKey); }
  let announce = $state('');
  function toggleSort(c: Col<T>) {
    const cur = sorting[0];
    if (!cur || cur.id !== c.id) sorting = [{ id: c.id, desc: isNumeric(c.kind) }];
    else if (cur.desc === isNumeric(c.kind)) sorting = [{ id: c.id, desc: !cur.desc }];
    else sorting = decl.sort ? [{ ...decl.sort }] : [];
    const s = sorting[0];
    const col = decl.columns.find((x) => x.id === s?.id);
    announce = s && col ? `Sorted by ${col.label}, ${s.desc ? 'descending' : 'ascending'}.` : '';
    setTimeout(() => (announce = ''), 1000);
  }
  let openRow = $state<string | null>(null);
  /** Enter: inline tables toggle the row's detail; every other table opens the record ('both' shows the detail on click). */
  function open(r: T) {
    if (decl.expand === 'inline') openRow = openRow === decl.rowKey(r) ? null : decl.rowKey(r);
    else onopen?.(r);
  }
  function clickRow(r: T) {
    const k = decl.rowKey(r);
    cursor = k;
    if (decl.expand === 'navigate') onopen?.(r);
    else if ((decl.expand === 'both' || decl.expand === 'inline') && expanded) openRow = openRow === k ? null : k;
  }

  // Rows the operator acted on animate their next move (out of one group, into another); nothing else does.
  let acted = $state<string[]>([]);
  const animates = (k: string) => acted.includes(k) || moving.includes(k);
  function act(a: RowAction<T>, targets: T[]) {
    const keys = targets.map(decl.rowKey);
    acted = [...acted, ...keys];
    setTimeout(() => { acted = acted.filter((k) => !keys.includes(k)); }, 6000);
    onaction?.(a.action, targets);
  }
  const leave = (node: Element, k: string) => (animates(k) ? rowOut(node) : { duration: 0 });
  const arrive = (node: Element, k: string) => (animates(k) ? rowIn(node) : { duration: 0 });
  const applies = (a: RowAction<T>, r: T) => !a.when || a.when(r);

  // The cursor band: placed from the cursor row's box inside the body, gliding only from one row to another.
  let body = $state<HTMLElement>();
  let layout = $state(0);
  let band = $state<{ y: number; h: number } | null>(null);
  let glide = $state(false);
  $effect(() => {
    void layout; void sections; void collapsed;
    if (!cursor || !body || !desk.current) { untrack(() => { band = null; glide = false; }); return; }
    const el = body.querySelector<HTMLElement>(`tr[data-row="${CSS.escape(cursor)}"]`);
    if (!el) { untrack(() => { band = null; }); return; }
    const next = { y: el.offsetTop, h: el.offsetHeight };
    glide = untrack(() => band) !== null;
    band = next;
  });
  $effect(() => {
    if (!body) return;
    const ro = new ResizeObserver(() => { layout += 1; });
    ro.observe(body);
    return () => ro.disconnect();
  });
  function scrollToCursor() {
    queueMicrotask(() => {
      const el = (desk.current ? body : cards)?.querySelector<HTMLElement>(`[data-row="${CSS.escape(cursor ?? '')}"]`);
      el?.scrollIntoView({ block: 'nearest' });
    });
  }
  function move(d: number) {
    if (!visibleRows.length) return;
    const i = visibleRows.findIndex((r) => decl.rowKey(r) === cursor);
    const next = visibleRows[Math.min(visibleRows.length - 1, Math.max(0, i < 0 ? 0 : i + d))];
    cursor = decl.rowKey(next);
    scrollToCursor();
  }
  function jump(to: 'first' | 'last') {
    if (!visibleRows.length) return;
    cursor = decl.rowKey(to === 'first' ? visibleRows[0] : visibleRows[visibleRows.length - 1]);
    scrollToCursor();
  }
  function gridKeys(e: KeyboardEvent) {
    const page = Math.max(1, Math.floor((innerHeight - 160) / 40));
    const map: Record<string, () => void> = { ArrowDown: () => move(1), ArrowUp: () => move(-1), Home: () => jump('first'), End: () => jump('last'), PageDown: () => move(page), PageUp: () => move(-page) };
    const run = map[e.key];
    if (run && !(e.target as HTMLElement).closest('input, [role="menu"]')) { e.preventDefault(); run(); }
  }

  // Sticky header: a sentinel above the table says when the header is stuck under the top bar.
  let sentinel = $state<HTMLElement>();
  let stuck = $state(false);
  $effect(() => {
    if (!sentinel) return;
    const io = new IntersectionObserver(([e]) => { stuck = !e.isIntersecting && e.boundingClientRect.top < 60; }, { rootMargin: '-49px 0px 0px 0px' });
    io.observe(sentinel);
    return () => io.disconnect();
  });

  let cards = $state<HTMLElement>();
  let search = $state<HTMLInputElement>();

  const pad = (n: number) => String(n).padStart(2, '0');
  const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
  const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  function fmt(c: Col<T>, v: unknown): string {
    if (absentValue(v)) return 'n/a';
    switch (c.kind) {
      case 'usd': return formatUsd(v as string | number);
      case 'big-usd': return compactUsd(v as number);
      case 'delta': { const n = Number(v); return n > 0 ? `+${n}` : n === 0 ? ' 0' : String(n); }
      case 'pct': return pct(Number(v));
      case 'chance': return chanceCell(Number(v));
      case 'score': { const n = Number(v); return Number.isInteger(n) ? String(n) : n.toFixed(1); }
      case 'time': {
        const d = new Date(String(v)); if (Number.isNaN(d.getTime())) return 'n/a';
        const now = new Date();
        const today = d.getUTCFullYear() === now.getUTCFullYear() && d.getUTCMonth() === now.getUTCMonth() && d.getUTCDate() === now.getUTCDate();
        return today ? `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}` : `${DAYS[d.getUTCDay()]} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]} ${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`;
      }
      case 'date': return String(v).slice(0, 10);
      default: return String(v);
    }
  }
  const nameCol = $derived(decl.columns.find((c) => c.kind === 'name') ?? decl.columns.find((c) => isData(c.kind)));
  const figureCol = $derived(decl.columns.find((c) => c.card === 'figure') ?? decl.columns.find((c) => c.kind === 'score'));
  const statusCol = $derived(decl.columns.find((c) => c.card === 'status') ?? decl.columns.find((c) => c.kind === 'lozenge'));
  const metaCols = $derived(decl.columns.filter((c) => isData(c.kind) && c !== nameCol && c !== figureCol && c !== statusCol && (c.card === 'meta' || (c.hand && !c.card))));

  onMount(() => {
    const offs = [
      shortcuts.pushScope('list'),
      shortcuts.register({ key: 'j', scope: 'list', run: () => move(1) }),
      shortcuts.register({ key: 'k', scope: 'list', run: () => move(-1) }),
      shortcuts.register({ key: 'x', scope: 'list', run: () => { if (cursorRow && decl.select) toggleRow(cursorRow); } }),
      shortcuts.register({ key: ' ', scope: 'list', run: () => { if (cursorRow && decl.select) toggleRow(cursorRow); } }),
      shortcuts.register({ key: 'Enter', scope: 'list', run: () => { if (cursorRow) open(cursorRow); } }),
      shortcuts.register({ key: 'Escape', scope: 'list', run: () => { if (selected.length) selected = []; else cursor = null; } }),
    ];
    return () => offs.forEach((f) => f());
  });
</script>

{#snippet value(row: T, c: Col<T>, blank: boolean)}
  {@const v = c.accessor(row)}
  {#if cell}{@render cell({ row, col: c })}
  {:else if c.kind === 'name'}
    {@const sub = c.sub?.(row)}
    {@const href = c.href?.(row)}
    <span class="nm">
      {#if href}<a class="nm-main" {href} tabindex={cursor === decl.rowKey(row) ? 0 : -1}>{absentValue(v) ? label(row) : String(v)}</a>
      {:else}<span class="nm-main">{absentValue(v) ? label(row) : String(v)}</span>{/if}
      {#if sub}<span class="nm-sub t-secondary">{sub}</span>{/if}
    </span>
  {:else if absentValue(v) && blank}<span class="sr-only">{c.absent?.notYet ?? c.absent?.na ?? 'not yet'}</span>
  {:else if absentValue(v) && c.absent?.missing}
    <span class="na t-secondary" data-absent="missing">n/a <Tip text={c.absent.missing}>{#snippet trigger(tp)}<span {...tp} class="miss" tabindex="-1"><Glyph name="circle-help" /></span>{/snippet}</Tip></span>
  {:else if absentValue(v)}<span class="na t-secondary" data-absent="na" aria-label="not applicable">n/a</span>
  {:else if c.kind === 'lozenge' && typeof v === 'string' && isStatus(v)}<span use:flashOnChange={v}><StatusLozenge status={v as Status} word={c.word?.(row)} /></span>
  {:else if c.kind === 'lozenge'}<span class="stage">{stageWord[String(v)] ?? String(v)}</span>
  {:else if c.kind === 'ago' && typeof v === 'string'}<RelativeTime at={v} compact />
  {:else if c.kind === 'score'}
    {@const n = Math.max(0, Math.min(100, Number(v)))}
    <span class="score" use:flashOnChange={v}><span class="rule" aria-hidden="true"><i style:width={`${n}%`}></i></span><span class="t-data fig">{fmt(c, v)}</span></span>
  {:else if c.kind === 'text'}<span class="txt">{fmt(c, v)}</span>
  {:else}<span class="t-data" class:id={c.kind === 'hash'} class:neg={(c.kind === 'pct' || c.kind === 'delta') && Number(v) < 0} use:flashOnChange={v}>{fmt(c, v)}</span>{/if}
{/snippet}

{#snippet menu(row: T, list: RowAction<T>[], kind: 'icon' | 'card')}
  {@const rowLabel = label(row)}
  <DropdownMenu.Root>
    <Tip text="More actions">
      {#snippet trigger(tp)}
        <DropdownMenu.Trigger>
          {#snippet child({ props })}<Button {...tp} {...props} size={kind === 'card' ? 'md' : 'sm'} glyph="ellipsis" iconOnly tabindex={kind === 'card' || cursor === decl.rowKey(row) ? 0 : -1} aria-label={`More actions for ${rowLabel}`}>More actions</Button>{/snippet}
        </DropdownMenu.Trigger>
      {/snippet}
    </Tip>
    <DropdownMenu.Portal>
      <DropdownMenu.Content align="end" sideOffset={6} class="menu" data-motion="exit">
        {#each list.filter((a) => !a.destructive) as a (a.action)}
          <DropdownMenu.Item class="menu-item t-secondary" onSelect={() => act(a, [row])}>{a.label}</DropdownMenu.Item>
        {/each}
        {#if list.some((a) => a.destructive)}
          <DropdownMenu.Separator class="menu-sep" />
          {#each list.filter((a) => a.destructive) as a (a.action)}
            <DropdownMenu.Item class="menu-item danger t-secondary" onSelect={() => act(a, [row])}>{a.label}</DropdownMenu.Item>
          {/each}
        {/if}
      </DropdownMenu.Content>
    </DropdownMenu.Portal>
  </DropdownMenu.Root>
{/snippet}

{#snippet actionsCell(row: T)}
  {@const key = decl.rowKey(row)}
  {@const verbs = (decl.actions?.visible ?? []).filter((a) => applies(a, row)).slice(0, 2)}
  {@const more = (decl.actions?.overflow ?? []).filter((a) => applies(a, row))}
  <div class="row-actions">
    {#each verbs as a (a.action)}
      <Button size="sm" variant={a.destructive ? 'destructive' : a.primary && cursor === key ? 'primary' : 'neutral'} data-action={a.action}
        tabindex={cursor === key ? 0 : -1} pending={pending[key] === a.action} pendingLabel={`${a.label}...`}
        unavailable={batch ? 'Clear the selection to act on one row.' : pending[key] && pending[key] !== a.action ? `Waiting for ${pending[key]}.` : undefined}
        onclick={() => act(a, [row])}>{a.label}</Button>
    {/each}
    {#if more.length}{@render menu(row, more, 'icon')}{/if}
  </div>
{/snippet}

{#snippet filterBar()}
  {#if decl.search || decl.presets || decl.unitLine || tools}
    <div class="bar" role="search" aria-label={`Filter ${noun}`}>
      {#if decl.search}
        <label class="find">
          <Glyph name="search" />
          <span class="sr-only">Search {noun}</span>
          <input bind:this={search} type="search" class="find-input t-secondary" placeholder={decl.search.placeholder} bind:value={query} autocomplete="off" spellcheck="false"
            onkeydown={(e) => { if (e.key === 'Escape' && query) { e.stopPropagation(); query = ''; } else if (e.key === 'ArrowDown' || e.key === 'Enter') { e.preventDefault(); search?.blur(); move(cursor ? 0 : 1); } }} />
          {#if query}<button type="button" class="find-clear" aria-label="Clear search" onclick={() => { query = ''; search?.focus(); }}><Glyph name="x" /></button>{/if}
        </label>
      {/if}
      {#if decl.presets}
        <div class="presets" role="group" aria-label="Show">
          {#each decl.presets as p, i (p.label)}
            {#if i === 0 || preset === i || presetCounts[i] > 0}
            <button type="button" class="preset t-secondary" aria-pressed={preset === i} onclick={() => (preset = i)}>
              {p.label}<span class="t-data pn">{presetCounts[i]}</span>
            </button>
            {/if}
          {/each}
        </div>
      {/if}
      <span class="spacer"></span>
      {#if tools}{@render tools()}{/if}
      <span class="t-secondary count" aria-live="polite">{#if needle || preset}{filtered.length} of {rows.length} {noun}{:else}{rows.length} {noun}{/if}</span>
      {#if decl.unitLine}<span class="t-caption unit">{decl.unitLine}</span>{/if}
    </div>
  {/if}
{/snippet}

{#snippet batchBar()}
  {#if batch}
    <div class="batch" role="toolbar" aria-label="Batch actions" data-batch>
      <span class="t-data bn">{selected.length}</span><span class="t-secondary">selected</span>
      <span class="bsep" aria-hidden="true"></span>
      {#each decl.select?.batch ?? [] as b (b.action)}
        <Button size="sm" variant={b.destructive ? 'destructive' : 'neutral'} data-action={b.action} onclick={() => act({ label: b.label, action: b.action }, rows.filter((r) => selected.includes(decl.rowKey(r))))}>{b.label}</Button>
      {/each}
      <span class="spacer"></span>
      <Button size="sm" variant="link" onclick={() => (selected = [])}>Clear</Button>
      <kbd class="t-data bk" aria-hidden="true">esc</kbd>
    </div>
  {/if}
{/snippet}

{#snippet noResults()}
  <div class="none" data-empty="no-results" role="status">
    <p class="t-body none-h">No {noun} match{#if needle} "{query.trim()}"{/if}{#if decl.presets?.[preset] && preset} in {decl.presets[preset].label}{/if}.</p>
    <Button size="sm" variant="link" onclick={() => { query = ''; preset = 0; }}>Clear filters</Button>
  </div>
{/snippet}

<div class="wrap" data-component="Table" data-table-wrap={decl.id} data-frame={desk.current ? 'desk' : 'hand'}>
  {@render filterBar()}
  {#if view.error}
    <div class="err"><Banner kind="unavailable" heading="The core API is not answering." text={rows.length ? `${view.error}. These rows are from the last answer.` : `${view.error}.`} /></div>
  {/if}

  {#if desk.current}
    <div class="sentinel" bind:this={sentinel} aria-hidden="true"></div>
    <table role="grid" data-table={decl.id} data-row-height={decl.rowHeight} data-stuck={stuck ? '' : undefined} aria-label={tableLabel ?? noun}
      aria-rowcount={rows.length} aria-busy={view.loading ? 'true' : undefined} tabindex="0" style:--cols={template} style:--actions-w={actionsWidth ? `${actionsWidth}px` : undefined}
      onkeydown={gridKeys} onfocus={() => { if (!cursor && visibleRows.length && document.documentElement.dataset.input === 'keyboard') move(0); }}>
      <!-- svelte-ignore a11y_no_redundant_roles -->
      <thead role="rowgroup">
        <!-- svelte-ignore a11y_no_redundant_roles -->
        <tr role="row">
          {#each cols as c (c.id)}
            {@const sorted = sorting[0]?.id === c.id ? (sorting[0].desc ? 'descending' : 'ascending') : undefined}
            <th role="columnheader" scope="col" data-kind={c.kind} aria-sort={c.sortable && sorted ? sorted : undefined}>
              {#if c.kind === 'select'}
                <input type="checkbox" class="check" class:shown={batch} tabindex="-1" aria-label={`Select all ${visibleRows.length} rows`} checked={allSelected} indeterminate={someSelected} onchange={toggleAll} />
              {:else if c.kind === 'actions' || c.kind === 'expand'}
                <span class="sr-only">{c.label}</span>
              {:else if c.sortable}
                <button type="button" class="sort" class:on={!!sorted} tabindex="-1" onclick={() => toggleSort(c)}>
                  {#if c.definition}<Tip text={c.definition}>{#snippet trigger(tp)}<span {...tp} class="def">{c.label}</span>{/snippet}</Tip>{:else}<span>{c.label}</span>{/if}
                  <span class="sg" aria-hidden="true">{#if sorted}<Glyph name={sorted === 'ascending' ? 'arrow-up' : 'arrow-down'} />{/if}</span>
                </button>
              {:else if c.definition}
                <Tip text={c.definition}>{#snippet trigger(tp)}<span {...tp} class="def" tabindex="-1">{c.label}</span>{/snippet}</Tip>
              {:else}{c.label}{/if}
            </th>
          {/each}
        </tr>
      </thead>
      <!-- svelte-ignore a11y_no_redundant_roles -->
      <tbody role="rowgroup" bind:this={body} data-has-cursor={band ? '' : undefined} data-glide={glide ? '' : undefined}
        style:--cursor-y={band ? `${band.y}px` : undefined} style:--cursor-h={band ? `${band.h}px` : undefined}>
        {#if view.loading && !rows.length}
          {#each Array.from({ length: 6 }) as _, i (i)}
            <!-- svelte-ignore a11y_no_redundant_roles -->
            <tr role="row" data-skeleton-row>{#each cols as c (c.id)}<td role="gridcell" data-kind={c.kind}>{#if isData(c.kind)}<Skeleton width={isNumeric(c.kind) ? '40%' : '60%'} height="var(--size-3)" />{/if}</td>{/each}</tr>
          {/each}
        {:else}
          {#each sections as s (s.key)}
            {#if decl.group}
              {@const shut = isCollapsed(s.key)}
              {@const firstSum = gridCols.findIndex((c) => decl.group?.summarise?.includes(c.id) && median(s.rows.map(c.accessor), c.kind) !== 'n/a')}
              {@const span = firstSum > 0 ? firstSum : gridCols.length}
              <!-- svelte-ignore a11y_no_redundant_roles -->
              <tr role="row" data-group={s.key} data-collapsed={shut ? '' : undefined}>
                <td role="gridcell" class="gcell" style:grid-column={`1 / span ${span}`}>
                  <button type="button" class="group" aria-expanded={!shut} tabindex="-1" onclick={() => toggleGroup(s.key)}>
                    <Glyph name={shut ? 'plus' : 'minus'} />
                    <span class={decl.group?.names ? "gl gname" : "t-label gl"}>{s.label}</span>
                    <span class="t-data gn">{s.rows.length}</span>
                    {#if s.note}<span class="t-secondary gnote">{s.note}</span>{/if}
                  </button>
                </td>
                {#if span < gridCols.length}
                  {#each gridCols.slice(span) as c (c.id)}
                    <td role="gridcell" data-kind={c.kind}>
                      {#if decl.group?.summarise?.includes(c.id)}{@const m = median(s.rows.map(c.accessor), c.kind)}{#if m !== 'n/a'}<span class="gmed"><span class="t-caption">median</span> <span class="t-data">{m}</span></span>{/if}{/if}
                    </td>
                  {/each}
                {/if}
              </tr>
            {/if}
            {#if !isCollapsed(s.key)}
              {#each s.rows as row (`${s.key}:${decl.rowKey(row)}`)}
                {@const key = decl.rowKey(row)}
                <!-- svelte-ignore a11y_no_redundant_roles -->
                <tr role="row" data-row={key} data-cursor={cursor === key ? 'true' : undefined} data-selected={selected.includes(key) ? 'true' : undefined}
                  data-pending={pending[key] ? 'true' : undefined} data-expanded={openRow === key ? 'true' : undefined} aria-selected={decl.select ? selected.includes(key) : undefined}
                  class:navigates={decl.expand === 'navigate'} class:expands={(decl.expand === 'both' || decl.expand === 'inline') && !!expanded} in:arrive={key} out:leave={key}
                  onclick={(e) => { if ((e.target as HTMLElement).closest('button, a, input, [role="menuitem"]')) return; clickRow(row); }}
                  ondblclick={(e) => { if ((e.target as HTMLElement).closest('button, a, input')) return; if (decl.expand === 'both') onopen?.(row); }}>
                  {#each cols as c (c.id)}
                    <td role="gridcell" data-kind={c.kind} data-col={c.id}>
                      {#if c.kind === 'select'}
                        <input type="checkbox" class="check" class:shown={batch} aria-label={`Select ${label(row)}`} tabindex={cursor === key ? 0 : -1} checked={selected.includes(key)} onchange={() => toggleRow(row)} />
                      {:else if c.kind === 'actions'}{@render actionsCell(row)}
                      {:else if c.kind === 'expand'}
                        <Button size="sm" glyph="chevron-right" iconOnly class={openRow === key ? 'rot' : ''} tabindex={cursor === key ? 0 : -1} aria-label={`${openRow === key ? 'Hide' : 'Show'} details for ${label(row)}`} aria-expanded={openRow === key} onclick={() => (openRow = openRow === key ? null : key)}>Details</Button>
                      {:else}{@render value(row, c, s.blank.includes(c.id))}{/if}
                    </td>
                  {/each}
                </tr>
                {#if openRow === key && expanded}
                  <!-- svelte-ignore a11y_no_redundant_roles -->
                  <tr role="row" data-expanded-content><td role="gridcell" style:grid-column="1 / -1">{@render expanded(row)}</td></tr>
                {/if}
              {/each}
            {/if}
          {/each}
        {/if}
      </tbody>
    </table>
  {:else}
    <div class="cards" bind:this={cards} aria-label={tableLabel ?? noun} role="region" aria-busy={view.loading ? 'true' : undefined}>
      {#if view.loading && !rows.length}
        {#each Array.from({ length: 4 }) as _, i (i)}<div class="card skel" data-skeleton-row><Skeleton lines={2} /></div>{/each}
      {:else}
        {#each sections as s (s.key)}
          <section class="csec" aria-label={s.label || noun}>
            {#if decl.group}
              {@const shut = isCollapsed(s.key)}
              <h3 class="chead">
                <button type="button" class="group" aria-expanded={!shut} onclick={() => toggleGroup(s.key)}>
                  <Glyph name={shut ? 'plus' : 'minus'} /><span class={decl.group?.names ? "gl gname" : "t-label gl"}>{s.label}</span><span class="t-data gn">{s.rows.length}</span>
                </button>
              </h3>
              {#if s.note && !shut}<p class="t-secondary cnote">{s.note}</p>{/if}
            {/if}
            {#if !isCollapsed(s.key)}
              <ul class="clist">
                {#each s.rows as row (`${s.key}:${decl.rowKey(row)}`)}
                  {@const key = decl.rowKey(row)}
                  {@const href = nameCol?.href?.(row)}
                  {@const fig = figureCol ? figureCol.accessor(row) : null}
                  {@const st = statusCol ? statusCol.accessor(row) : null}
                  {@const more = [...(decl.actions?.visible ?? []), ...(decl.actions?.overflow ?? [])].filter((a) => applies(a, row))}
                  <li class="card" data-row={key} data-cursor={cursor === key ? 'true' : undefined} in:arrive={key} out:leave={key}>
                    {#if href}
                      <a class="copen" {href} onclick={() => (cursor = key)}><span class="sr-only">Open {label(row)}</span></a>
                    {:else}
                      <button type="button" class="copen" onclick={() => { cursor = key; open(row); }}><span class="sr-only">Open {label(row)}</span></button>
                    {/if}
                    <span class="ctitle">{nameCol ? (absentValue(nameCol.accessor(row)) ? label(row) : String(nameCol.accessor(row))) : label(row)}</span>
                    {#if figureCol && !absentValue(fig)}
                      <span class="cfig">{#if figureCol.kind === 'score'}{@render value(row, figureCol, false)}{:else}<span class="t-data">{fmt(figureCol, fig)}</span>{/if}</span>
                    {/if}
                    {#if nameCol?.sub?.(row)}<span class="csub t-secondary">{nameCol.sub(row)}</span>{/if}
                    <span class="cmeta">
                      {#if statusCol && statusCol.desk !== false && typeof st === 'string' && isStatus(st)}<StatusLozenge status={st as Status} word={statusCol.word?.(row)} />{/if}
                      {#each metaCols.filter((c) => !absentValue(c.accessor(row))) as c (c.id)}
                        <span class="cm"><span class="cml t-caption">{c.label}</span> {#if c.kind === 'ago'}<RelativeTime at={String(c.accessor(row))} compact />{:else}<span class="t-data">{fmt(c, c.accessor(row))}</span>{/if}</span>
                      {/each}
                    </span>
                    {#if more.length}<span class="cact">{@render menu(row, more, 'card')}</span>{/if}
                  </li>
                {/each}
              </ul>
            {/if}
          </section>
        {/each}
      {/if}
    </div>
  {/if}

  {#if filteredOut}{@render noResults()}{/if}
  {#if !view.loading && !rows.length && empty}{@render empty()}{/if}
  {@render batchBar()}
  <p class="sr-only" role="status" id={`${uid}-sort`}>{announce}</p>
</div>

<style>
  .wrap { position: relative; min-width: 0; }

  /* Filter bar: search, presets with counts, the count meta. */
  .bar { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-4); min-height: var(--row-action); margin-bottom: var(--size-2); }
  .find { position: relative; display: inline-flex; align-items: center; gap: var(--size-2); flex: 0 1 280px; min-width: 180px; height: var(--size-8); padding: 0 var(--size-2); border-bottom: 1px solid var(--border-subtle); color: var(--fg-muted); }
  .find:focus-within { border-bottom-color: var(--fg); color: var(--fg); }
  .find-input { flex: 1; min-width: 0; height: 100%; border: 0; background: none; color: var(--fg); outline: none; }
  .find-input::placeholder { color: var(--fg-muted); }
  .find-input::-webkit-search-cancel-button { display: none; }
  .find-clear { display: inline-grid; place-items: center; width: var(--size-6); height: var(--size-6); border: 0; border-radius: var(--radius-md); background: none; color: var(--fg-muted); cursor: pointer; }
  .find-clear:hover { color: var(--fg); background: var(--bg-element-hover); }
  .presets { display: inline-flex; flex-wrap: wrap; gap: var(--size-1); }
  .preset { display: inline-flex; align-items: center; gap: 6px; height: var(--size-6); padding: 0 var(--size-2); border: 1px solid transparent; border-radius: var(--radius-pill); background: none; color: var(--fg-muted); cursor: pointer; }
  .preset:hover { color: var(--fg); border-color: var(--border-subtle); }
  .preset[aria-pressed="true"] { color: var(--bg-app); background: var(--fg); border-color: var(--fg); }
  .pn { font-weight: 500; }
  .spacer { flex: 1; }
  .count, .unit { color: var(--fg-muted); }
  .err { margin-bottom: var(--size-2); }
  .err :global(.banner) { padding: 0 var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); }

  /* The table, laid out as a grid so rows can collapse, band and become cards. */
  .sentinel { height: 1px; margin-bottom: -1px; }
  table { display: block; width: 100%; border-collapse: collapse; background: var(--bg-app); outline: none; }
  table:focus-visible { box-shadow: 0 0 0 2px var(--bg-app), 0 0 0 4px var(--ring); border-radius: 2px; }
  thead, tbody { display: block; }
  tr { display: grid; grid-template-columns: var(--cols); column-gap: var(--space-cell); align-items: center; }
  thead { position: sticky; top: var(--layout-topbar); z-index: 2; background: var(--bg-app); }
  thead tr { height: var(--row-data); border-top: 2px solid var(--fg); border-bottom: 1px solid var(--border-subtle); }
  table[data-stuck] thead tr { border-bottom-color: var(--border-strong); }
  th { display: flex; align-items: center; min-width: 0; height: 100%; color: var(--fg-muted); white-space: nowrap; overflow: hidden; }
  th[data-kind="num"], th[data-kind="delta"], th[data-kind="usd"], th[data-kind="score"], th[data-kind="chance"], th[data-kind="pct"], th[data-kind="big-usd"], th[data-kind="actions"] { justify-content: flex-end; }
  .sort { display: inline-flex; align-items: center; gap: 2px; min-width: 0; height: var(--size-6); padding: 0; border: 0; background: none; font: inherit; text-transform: inherit; letter-spacing: var(--tracking-label); color: inherit; cursor: pointer; }
  th[data-kind="num"] .sort, th[data-kind="delta"] .sort, th[data-kind="usd"] .sort, th[data-kind="score"] .sort, th[data-kind="chance"] .sort, th[data-kind="pct"] .sort, th[data-kind="big-usd"] .sort { flex-direction: row-reverse; }
  .sort:hover, .sort.on { color: var(--fg); }
  .sg { display: inline-flex; width: var(--size-4); justify-content: center; }
  .def { text-decoration: underline dotted 1px; text-decoration-color: var(--fg-muted); text-underline-offset: 3px; }
  .def:hover { text-decoration-color: var(--fg); }

  tbody { position: relative; }
  td { position: relative; display: flex; align-items: center; min-width: 0; height: var(--row-data); overflow: hidden; white-space: nowrap; }
  td[data-kind="num"], td[data-kind="delta"], td[data-kind="usd"], td[data-kind="score"], td[data-kind="chance"], td[data-kind="pct"], td[data-kind="big-usd"], td[data-kind="actions"] { justify-content: flex-end; }
  td[data-kind="num"], td[data-kind="delta"], td[data-kind="usd"], td[data-kind="chance"], td[data-kind="pct"], td[data-kind="big-usd"] { font-family: var(--font-mono); font-size: var(--text-secondary); font-variant-numeric: tabular-nums; }
  tr[data-row] { position: relative; border-bottom: 1px solid var(--border-subtle); }
  tr[data-row] td { height: var(--row-data); }
  table[data-row-height="action"] tr[data-row] td { height: var(--row-action); }
  table[data-row-height="double"] tr[data-row] td { height: var(--row-decision); }
  tr[data-skeleton-row] { border-bottom: 1px solid var(--border-subtle); }
  tr[data-skeleton-row] td { height: var(--row-action); }

  /* Layers: hover 8, cursor 10 (drawn by the band on desk), selected 12, selected and hover 20. */
  tr[data-row]::after { content: ""; position: absolute; inset: 0; background: var(--fg); opacity: 0; pointer-events: none; }
  @media (hover: hover) { tr[data-row]:hover::after { opacity: var(--layer-hover); } }
  tr[data-selected="true"]::after { opacity: var(--layer-selected); }
  @media (hover: hover) { tr[data-selected="true"]:hover::after { opacity: var(--layer-selected-active); } }
  tbody::before, tbody::after { content: ""; position: absolute; z-index: 1; top: 0; left: 0; height: var(--cursor-h, 0px); pointer-events: none; opacity: 0; translate: 0 var(--cursor-y, 0px); }
  tbody::before { right: 0; background: var(--fg); }
  tbody::after { width: 2px; background: var(--fg); }
  tbody[data-has-cursor]::before { opacity: var(--layer-focus); }
  tbody[data-has-cursor]::after { opacity: 1; }
  @media (prefers-reduced-motion: no-preference) {
    tbody[data-glide]::before, tbody[data-glide]::after { transition: translate var(--motion-fast) var(--ease-in-place); }
  }
  tr.navigates { cursor: pointer; }
  tr[data-pending="true"] td:not([data-kind="actions"]) { opacity: .64; }

  /* Cells. */
  .nm { display: grid; min-width: 0; line-height: var(--text-body-lh); }
  .nm-main { min-width: 0; overflow: hidden; text-overflow: ellipsis; font-weight: 500; color: var(--fg); text-decoration: none; }
  a.nm-main:hover { text-decoration: underline 1px; text-underline-offset: 3px; }
  .nm-sub { min-width: 0; overflow: hidden; text-overflow: ellipsis; color: var(--fg-muted); }
  .txt { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .score { display: inline-flex; align-items: center; gap: var(--size-2); }
  .rule { position: relative; width: 48px; height: 2px; background: var(--border-subtle); }
  .rule i { position: absolute; inset: 0 auto 0 0; background: var(--fg); }
  .fig { min-width: 4ch; text-align: right; font-weight: 500; color: var(--fg); }
  .na, .miss { color: var(--fg-muted); }
  .miss { display: inline-flex; color: var(--fg-warning); }
  .neg { color: var(--fg); }
  .stage { color: var(--fg); }
  .check { width: var(--size-4); height: var(--size-4); margin: 0; accent-color: var(--fg); opacity: 0; }
  .check.shown, .check:checked, .check:focus-visible, tr[data-cursor="true"] .check, thead .check:indeterminate { opacity: 1; }
  @media (hover: hover) { tr:hover .check { opacity: 1; } }

  /* The verbs cell sits over the row's right end, on the row's own background, faded in from the left. */
  th[data-kind="actions"] { position: absolute; right: 0; width: 1px; }
  td[data-kind="actions"], table[data-row-height] tr[data-row] td[data-kind="actions"] { position: absolute; top: 0; right: 0; bottom: 0; width: var(--actions-w, 176px); height: auto; overflow: visible; pointer-events: none; }
  td[data-kind="actions"] .row-actions { pointer-events: auto; padding-left: var(--size-8); background: linear-gradient(90deg, transparent, var(--bg-app) var(--size-6)); }
  /* Quiet verbs: hidden at rest, shown on hover, on the cursor row and when a verb has focus. */
  .row-actions { position: relative; z-index: 2; display: inline-flex; align-items: center; justify-content: flex-end; gap: var(--size-2); width: 100%; height: 100%; opacity: 0; }
  @media (prefers-reduced-motion: no-preference) { .row-actions { transition: opacity var(--motion-fast) var(--ease-in-place); } }
  @media (hover: hover) { tr[data-row]:hover .row-actions { opacity: 1; } }
  @media (hover: none) { .row-actions { opacity: 1; } }
  tr[data-cursor="true"] .row-actions, tr[data-pending="true"] .row-actions, .row-actions:focus-within { opacity: 1; }

  /* Group header: label, count, the one note, medians under their columns. */
  tr[data-group] { min-height: var(--row-action); border-bottom: 1px solid var(--border-subtle); background: var(--bg-app); }
  tr[data-group] + tr[data-row] { border-top: 0; }
  tr[data-group]:not(:first-child) { margin-top: var(--size-4); border-top: 1px solid var(--fg); }
  tr[data-group] td { height: var(--row-action); overflow: visible; }
  .gcell { overflow: hidden; }
  .group { display: inline-flex; align-items: center; gap: var(--size-2); min-width: 0; max-width: 100%; min-height: var(--size-6); padding: 0; border: 0; background: none; color: var(--fg); cursor: pointer; }
  .group:hover .gl { text-decoration: underline 1px; text-underline-offset: 3px; }
  .gl { white-space: nowrap; }
  .gname { font-weight: 500; }
  .gn { color: var(--fg-muted); }
  .gnote { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--fg-muted); padding-left: var(--size-2); border-left: 1px solid var(--border-subtle); }
  .gmed { color: var(--fg-muted); white-space: nowrap; }
  tr[data-collapsed] { opacity: .92; }
  tr[data-expanded-content] td { height: auto; padding: var(--size-2) var(--size-4) var(--size-3); white-space: normal; }
  :global(.rot .glyph) { transform: rotate(90deg); }

  /* No results inside the table frame. */
  .none { display: flex; align-items: baseline; gap: var(--size-3); padding: var(--size-5) 0; border-bottom: 1px solid var(--border-subtle); }
  .none-h { margin: 0; }

  /* Batch bar: floats at the bottom of the viewport while the table is in view. */
  .batch { position: sticky; bottom: var(--size-4); z-index: 3; display: flex; align-items: center; gap: var(--size-2); width: min(100%, 560px); height: var(--size-12); margin: var(--size-4) auto 0; padding: 0 var(--size-2) 0 var(--size-4);
    border: 1px solid var(--fg); border-radius: var(--radius-lg); background: var(--bg-popover); box-shadow: var(--shadow-ambient); }
  @media (prefers-reduced-motion: no-preference) { .batch { animation: batch-in 180ms var(--ease-enter) both; } }
  @keyframes -global-batch-in { from { opacity: 0; translate: 0 8px; } }
  .bn { font-weight: 500; }
  .bsep { width: 1px; height: var(--size-5); margin: 0 var(--size-2); background: var(--border-subtle); }
  .bk { padding: 0 var(--size-1); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); color: var(--fg-muted); font-size: var(--text-micro); }

  /* Hand: stacked cards. */
  .cards { display: grid; gap: var(--size-6); }
  .csec { display: grid; gap: var(--size-2); }
  .chead { margin: 0; padding-top: var(--size-3); border-top: 2px solid var(--fg); }
  .chead .group { min-height: var(--row-touch); }
  .cnote { margin: 0; color: var(--fg-muted); }
  .clist { display: grid; gap: var(--size-2); margin: 0; padding: 0; list-style: none; }
  .card { position: relative; display: grid; grid-template-columns: minmax(0, 1fr) auto; grid-template-areas: "title fig" "sub sub" "meta act"; column-gap: var(--size-3); row-gap: var(--size-1);
    min-height: var(--row-touch); padding: var(--size-3); border: 1px solid var(--border-subtle); background: var(--bg-app); }
  .card.skel { display: block; }
  /* Pressed: the card lifts onto a hard 4 px ink offset (effects studio); the lift glides, the shadow snaps. */
  .card:has(.copen:active) { translate: -2px -2px; border-color: var(--fg); box-shadow: 4px 4px 0 0 var(--fg); }
  @media (prefers-reduced-motion: no-preference) { .card { transition: translate 60ms var(--ease-exit); } }
  .card[data-cursor="true"] { border-color: var(--fg); }
  .copen { position: absolute; inset: 0; z-index: 1; border: 0; background: none; cursor: pointer; -webkit-tap-highlight-color: transparent; }
  .copen:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .ctitle { grid-area: title; min-width: 0; font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .cfig { grid-area: fig; justify-self: end; }
  .csub { grid-area: sub; color: var(--fg-muted); display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  .cmeta { grid-area: meta; display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-1) var(--size-3); min-width: 0; color: var(--fg-muted); }
  .cm { display: inline-flex; align-items: baseline; gap: var(--size-1); }
  .cml { color: var(--fg-muted); }
  .cact { grid-area: act; position: relative; z-index: 2; align-self: end; }

  :global(.menu) { z-index: var(--z-popover); min-width: 160px; padding: var(--size-1); border: 1px solid var(--border-subtle); border-radius: var(--radius-lg); background: var(--bg-popover); box-shadow: var(--shadow-ambient); }
  :global(.menu-item) { display: flex; align-items: center; min-height: var(--row-nav); padding: 0 var(--size-2); border-radius: var(--radius-md); cursor: pointer; outline: none; }
  :global(.menu-item[data-highlighted]) { background: var(--bg-element-hover); }
  :global(.menu-item.danger) { color: var(--fg-danger); }
  :global(.menu-sep) { height: 1px; margin: var(--size-1) 0; background: var(--border-subtle); }
</style>
