<script lang="ts">
  /*
    The Notification Center (decision D37, 8 Nov 2026; operator: "notifications are platform wide: one Notification
    Center for the whole platform, grouped by app inside the page, with per app filters"). A platform page under
    /platform with the platform layout; every app's bell opens it. The app tiles above the filters are the per app
    filter (All apps, Research, Meme Desk, Platform), each with its unread count from GET /api/notifications/count
    ?app=all (by_app); the choice rides the address as ?app= (the old /notifications?app=meme lands on Meme Desk's).
    Under All apps the list is grouped by app, in that order, each group under its own head and mark. Platform holds
    the research core's rows of a platform kind (the kill switch, the daily cap, AI services, the ledger). Everything
    below is as it was on the research app's page.
    Notifications (15 Oct 2026; operator: "could we add in App notification section, and also the alert section isn't
    robust, this keeps us updated till we implement other notification channel"). Under Activity. Everything the
    mandate told you, newest first, from core/internal/notify: every alert, the events that used to stay silent (a
    failed job, a finished deep dive, a restart), and the conditions it checks every minute (finds waiting for your
    sign-off, a thesis out of date, a feed failing). The bell counts only what needs you or is worth knowing; FYI items
    live here only. It opens on what is unread, so Mark read or Mark done takes a row off the list at once (operator:
    "when I mark the notification read/done, it doesn't clear"); Everything keeps the read, done and cleared ones.
    Filters: severity, kind, unread or everything, asset and date; the filters ride the address so a
    filtered view can be bookmarked. A grouped row (a burst folded into one) opens into its newest entries. Each row
    links to where it happened and offers Mark read and Mark done; Mark all read applies to what the filters show.
    Nothing here goes outside the console: no outside channel is connected yet (Settings, Alerts, Notify me).
    Selection (22 Oct 2026; operator: "notification should be able to have multiple marks as read or mark as all as
    read"): every row has a checkbox; the list head has Select this page (checked, mixed or clear) and, once the whole
    page is ticked and more match, Select all N matching, which takes every page under the filters, pinned to the rows
    that existed when it was chosen. While anything is selected the selection bar (NoteSelectBar) says how many and
    offers Mark read, Mark done and Clear selection, through POST /api/notifications/bulk; the rows leave the Unread
    view at once and the bell drops, and an error puts them back. Keys (list scope): X ticks the row that holds focus,
    Shift with a click ticks the range from the last box ticked, Escape clears. A new filter or page clears it.
    Mark all read stays: it reaches every unread row under the filters on every page, and asks first, with the
    number, when that is more than 20.
    Hooks: [data-note={id}], [data-notes-filter], [data-notes-older], [data-notes-newer], [data-notes-select-page],
    [data-notes-select-matching], [data-notes-read-all].
  */
  import { page } from '$app/state';
  import { replaceState } from '$app/navigation';
  import { toast } from 'svelte-sonner';
  import { onMount } from 'svelte';
  import { Screen, Inspector, Lede, BlockHead, Empty, Skeleton, Button, ConfirmDialog } from '#lib/components';
  import AppMark from '@platform/ui/shell/AppMark.svelte';
  import { NOTE_SCOPES } from '@platform/ui/shell/platform';
  import Banner from '#lib/shell/Banner.svelte';
  import Segmented from '#lib/screens/settings/controls/Segmented.svelte';
  import NoteRow from '#lib/screens/notifications/NoteRow.svelte';
  import NoteSelectBar from '#lib/screens/notifications/NoteSelectBar.svelte';
  import { useNotes, usePlatformNoteCount, useNotePrefs, useMarkRead, useMarkDone, useMarkAllRead, useBulk, usePromptDecision } from '#lib/screens/notifications/query';
  import { isUnread, isClosed } from '#lib/screens/notifications/words';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';
  import { SEVERITY_WORD } from '#lib/screens/notifications/words';
  import type { Note, NoteFilter, Severity, BulkAction, NoteScope } from '#lib/screens/notifications/api';
  import { rowOut } from '#lib/motion/list';

  type Sev = 'all' | Severity;
  const q = page.url.searchParams;
  let severity = $state<Sev>((['needs_you', 'worth_knowing', 'fyi'] as const).find((s) => s === q.get('severity')) ?? 'all');
  let unreadOnly = $state<'unread' | 'all'>(q.get('state') === 'all' ? 'all' : 'unread');
  let kind = $state(q.get('kind') ?? '');
  let subject = $state(q.get('subject') ?? '');
  let from = $state(q.get('from') ?? '');
  let to = $state(q.get('to') ?? '');
  type AppPick = 'all' | NoteScope;
  const scopeIds = NOTE_SCOPES.map((x) => x.id) as NoteScope[];
  let app = $state<AppPick>(scopeIds.find((x) => x === (q.get('app') ?? q.get('scope'))) ?? 'all');
  let cursor = $state<number | undefined>(undefined);
  let stack = $state<(number | undefined)[]>([]);

  const filter = $derived<NoteFilter>({
    severity: severity === 'all' ? undefined : [severity], kind: kind ? [kind] : undefined, state: unreadOnly, subject: subject || undefined,
    from: from || undefined, to: to || undefined, before: cursor, limit: 50, scope: app === 'all' ? scopeIds : [app],
  });
  const notes = useNotes(() => filter);
  const count = usePlatformNoteCount();
  const prefs = useNotePrefs();
  const markRead = useMarkRead();
  const markDone = useMarkDone();
  const markAll = useMarkAllRead();
  const promptDecision = usePromptDecision();
  const bulk = useBulk();

  // The filters ride the address (replaceState: no history entry per click).
  $effect(() => {
    const u = new URL(page.url.href);
    for (const [k, v] of [['app', app === 'all' ? '' : app], ['severity', severity === 'all' ? '' : severity], ['state', unreadOnly === 'all' ? 'all' : ''], ['kind', kind], ['subject', subject], ['from', from], ['to', to]] as const) {
      if (v) u.searchParams.set(k, v); else u.searchParams.delete(k);
    }
    if (u.href !== page.url.href) replaceState(u, {});
  });
  // A new filter starts from the newest page, with nothing selected.
  const reset = () => { cursor = undefined; stack = []; clearSelection(); };

  const rows = $derived(notes.data?.rows ?? []);
  const kinds = $derived(prefs.data?.kinds ?? []);
  // Assets: the ones on this page plus the chosen one, so the select never loses its value.
  const assets = $derived.by(() => {
    // eslint-disable-next-line svelte/prefer-svelte-reactivity
    const m = new Map<string, string>();
    for (const r of rows) if (r.subject_id && r.subject_label) m.set(r.subject_id, r.subject_label);
    if (subject && !m.has(subject)) m.set(subject, 'This asset');
    return [...m].sort((a, b) => a[1].localeCompare(b[1]));
  });
  const filtered = $derived(severity !== 'all' || !!kind || !!subject || !!from || !!to);
  const byApp = $derived(count.data?.by_app ?? {});
  const pickApp = (a: AppPick) => { if (app === a) return; app = a; reset(); };
  // Under All apps the rows are grouped by app, newest first inside each group; one app's rows need no group head.
  const groups = $derived(app === 'all'
    ? NOTE_SCOPES.map((g) => ({ ...g, rows: rows.filter((r) => (r.scope ?? 'research') === g.id) })).filter((g) => g.rows.length)
    : [{ ...NOTE_SCOPES.find((g) => g.id === app)!, rows }]);
  const c = $derived(count.data);
  const figure = $derived(c ? String(c.unread) : null);
  const head = $derived(!c ? 'Everything every app told you.' : c.needs_you ? `${c.needs_you} ${c.needs_you === 1 ? 'action item' : 'action items'} for you.` : c.unread ? 'No action items; some news is worth knowing.' : 'Nothing unread.');
  const split = $derived(NOTE_SCOPES.filter((g) => (byApp[g.id] ?? 0) > 0).map((g) => `${byApp[g.id]} ${g.name}`).join(', '));
  const detail = $derived(!c ? '' : `${c.worth_knowing} worth knowing and ${c.fyi} FYI unread across every app${split ? ` (${split} on the bell)` : ''}. FYI stays off the bell; nothing leaves the platform yet.`);
  const fail = (what: string) => (e: unknown) => toast(`Could not ${what}: ${(e as Error)?.message ?? 'no answer'}.`);
  const read = (n: Note) => markRead.mutate(n.id, { onError: fail('mark it read') });
  const done = (n: Note) => markDone.mutate(n.id, { onError: fail('mark it done') });
  const decide = (n: Note, decision: 'accept' | 'dismiss') => promptDecision.mutate({ note: n, decision }, {
    onSuccess: () => toast(decision === 'accept' ? 'Accepted: the buy runs through your own policy check.' : 'Dismissed: nothing is bought.'),
    onError: fail(decision === 'accept' ? 'accept it' : 'dismiss it'),
  });
  // Mark all read: every unread row under the filters on every page (the core drops the page cursor). More than 20 asks.
  const allFilter = $derived<NoteFilter>({ severity: filter.severity, kind: filter.kind, subject: filter.subject, from: filter.from, to: filter.to, scope: filter.scope });
  const matching = $derived(notes.data?.matching);
  const unreadMatching = $derived(matching?.unread ?? rows.filter(isUnread).length);
  let confirmAll = $state(false);
  const runReadAll = () => markAll.mutateAsync(allFilter).then((r) => { toast(r.read ? `${r.read} marked read.` : 'Nothing unread under these filters.'); clearSelection(); });
  const readAll = () => { if (unreadMatching > 20) confirmAll = true; else runReadAll().catch(fail('mark them read')); };
  const allBody = $derived(`Every unread notification under ${filtered ? 'these filters' : 'Unread and Everything'}, on every page, not only the ${rows.length} shown here. Done and cleared ones stay as they are.`);

  // Selection: ids, or every row matching the filters (pinned to the newest seq when chosen).
  // picked is what the operator ticked; selected is the part still on the list, so a row that leaves (marked on its own,
  // or optimistically by a bulk write) leaves the selection, and comes back ticked if an error puts it back.
  let picked = $state<string[]>([]);
  let anchor = $state<string | null>(null);
  let allMatching = $state<{ filter: NoteFilter; total: number } | null>(null);
  function clearSelection() { picked = []; anchor = null; allMatching = null; }
  const pageIds = $derived(rows.map((r) => r.id));
  const selected = $derived(picked.filter((id) => pageIds.includes(id)));
  const pageAll = $derived(pageIds.length > 0 && pageIds.every((id) => selected.includes(id)));
  const pageSome = $derived(!pageAll && pageIds.some((id) => selected.includes(id)));
  const selCount = $derived(allMatching ? allMatching.total : selected.length);
  const isSel = (id: string) => !!allMatching || selected.includes(id);
  function toggle(n: Note, range: boolean) {
    const on = !isSel(n.id);
    if (allMatching) { picked = pageIds.filter((id) => id !== n.id); allMatching = null; anchor = n.id; return; }
    const a = anchor ? pageIds.indexOf(anchor) : -1;
    const b = pageIds.indexOf(n.id);
    const span = range && a >= 0 && b >= 0 ? pageIds.slice(Math.min(a, b), Math.max(a, b) + 1) : [n.id];
    picked = on ? [...new Set([...selected, ...span])] : selected.filter((id) => !span.includes(id));
    anchor = n.id;
  }
  function togglePage() {
    if (allMatching) { clearSelection(); return; }
    picked = pageAll ? [] : [...pageIds];
  }
  const selectMatching = () => { if (matching) allMatching = { filter: { ...allFilter, state: unreadOnly, before: matching.max_seq + 1 }, total: matching.total }; };
  const selRows = $derived(rows.filter((r) => selected.includes(r.id)));
  const noRead = $derived((allMatching ? matching?.unread === 0 : selRows.length > 0 && !selRows.some(isUnread)) ? 'Nothing selected is unread.' : undefined);
  const noDone = $derived((allMatching ? matching?.open === 0 : selRows.length > 0 && selRows.every(isClosed)) ? 'Everything selected is done or cleared.' : undefined);
  function bulkMark(action: BulkAction) {
    const word = action === 'read' ? 'read' : 'done';
    const body = allMatching ? { action, filter: allMatching.filter } : { action, ids: [...selected] };
    bulk.mutate(body, {
      onSuccess: (r) => { toast(r.count ? `${r.count} marked ${word}.` : `Nothing to mark ${word}; they already were.`); clearSelection(); },
      onError: fail(`mark them ${word}`),
    });
  }

  onMount(() => {
    const offs = [
      shortcuts.pushScope('list'),
      shortcuts.register({ key: 'x', scope: 'list', run: () => {
        const el = (document.activeElement as HTMLElement | null)?.closest<HTMLElement>('[data-note]');
        const n = el && rows.find((r) => r.id === el.dataset.note);
        if (n) toggle(n, false);
      } }),
      shortcuts.register({ key: 'Escape', scope: 'list', run: () => { if (selCount) clearSelection(); } }),
    ];
    return () => offs.forEach((f) => f());
  });
  // The selection is this page's (or every page's, through Select all matching); turning the page clears it.
  const older = () => { if (notes.data?.next_before) { clearSelection(); stack = [...stack, cursor]; cursor = notes.data.next_before; } };
  const newer = () => { clearSelection(); const s = [...stack]; cursor = s.pop(); stack = s; };
  const errorOf = (x: { error: unknown }) => `GET /api/notifications returned ${(x.error as { status?: number })?.status ?? 'an error'}: ${(x.error as Error)?.message ?? 'no response'}.`;
  const sevOptions: { value: Sev; label: string }[] = [{ value: 'all', label: 'All' }, { value: 'needs_you', label: SEVERITY_WORD.needs_you }, { value: 'worth_knowing', label: SEVERITY_WORD.worth_knowing }, { value: 'fyi', label: SEVERITY_WORD.fyi }];
</script>

<Screen id="notifications" title="Notifications" platform>
  {#snippet decision()}
    {#if notes.isError && !notes.data}
      <Banner kind="unavailable" heading="The notifications are not answering." text={errorOf(notes)} action={{ label: 'Retry', onclick: () => notes.refetch() }} />
    {:else}
      <Lede kicker="Every app" {figure} {head} {detail} />
    {/if}
  {/snippet}
  {#snippet note()}
    <div class="apps" role="group" aria-label="Show notifications from" data-notes-apps>
      <button type="button" class="app" aria-pressed={app === 'all'} data-notes-app="all" onclick={() => pickApp('all')}>
        <span class="app-head"><AppMark app="platform" size={16} /><span class="app-name">All apps</span><span class="app-n t-data" data-count>{c?.unread ?? 0}</span></span>
        <span class="app-line t-secondary">grouped by app, newest first in each</span>
      </button>
      {#each NOTE_SCOPES as g (g.id)}
        <button type="button" class="app" aria-pressed={app === g.id} data-notes-app={g.id} onclick={() => pickApp(g.id)}>
          <span class="app-head"><AppMark app={g.id} size={16} /><span class="app-name">{g.name}</span><span class="app-n t-data" data-count>{byApp[g.id] ?? 0}</span></span>
          <span class="app-line t-secondary">{g.line}</span>
        </button>
      {/each}
    </div>
    <div class="filters" data-notes-filter>
      <Segmented options={sevOptions} bind:value={severity} label="Severity" onchange={reset} />
      <Segmented options={[{ value: 'unread', label: 'Unread' }, { value: 'all', label: 'Everything' }]} bind:value={unreadOnly} label="Read or unread" onchange={reset} />
      <label class="f"><span class="t-label lab">Kind</span>
        <select class="sel" bind:value={kind} onchange={reset} data-notes-kind>
          <option value="">Every kind</option>
          {#each kinds as k (k.kind)}<option value={k.kind}>{k.label}</option>{/each}
        </select>
      </label>
      <label class="f"><span class="t-label lab">Asset</span>
        <select class="sel" bind:value={subject} onchange={reset} data-notes-asset>
          <option value="">Every asset</option>
          {#each assets as [id, name] (id)}<option value={id}>{name}</option>{/each}
        </select>
      </label>
      <label class="f"><span class="t-label lab">From</span><input class="sel" type="date" bind:value={from} onchange={reset} data-notes-from /></label>
      <label class="f"><span class="t-label lab">To</span><input class="sel" type="date" bind:value={to} onchange={reset} data-notes-to /></label>
      {#if filtered}<Button variant="link" size="sm" onclick={() => { severity = 'all'; unreadOnly = 'unread'; kind = ''; subject = ''; from = ''; to = ''; reset(); }}>Clear filters</Button>{/if}
    </div>
  {/snippet}
  {#snippet list()}
    <section aria-labelledby="notes-h" class="block">
      <BlockHead id="notes-h" label="Notifications" meta={notes.data ? `${rows.length}${notes.data.next_before ? '+' : ''} shown · newest first` : 'loading'} />
      <div class="tools">
        <div class="sel-tools">
          {#if rows.length}
            <label class="pick-page t-secondary" data-notes-select-page>
              <input type="checkbox" checked={pageAll || !!allMatching} indeterminate={pageSome && !allMatching} onchange={togglePage} />
              Select this page
            </label>
            {#if (pageAll || allMatching) && matching && matching.total > rows.length}
              {#if allMatching}
                <span class="t-secondary">All {allMatching.total} matching are selected.</span>
              {:else}
                <Button variant="link" size="sm" onclick={selectMatching} data-notes-select-matching>Select all {matching.total} matching</Button>
              {/if}
            {/if}
          {/if}
          <Button variant="ghost" size="sm" glyph="check" pending={markAll.isPending} pendingLabel="Marking..." unavailable={!unreadMatching ? 'Nothing unread under these filters.' : undefined} onclick={readAll} data-notes-read-all>Mark all read</Button>
        </div>
        <a class="u t-secondary" href="/research/platform/settings#alerts">Choose what notifies you</a>
      </div>
      {#if !notes.data && !notes.isError}<Skeleton lines={6} />
      {:else if notes.data && !rows.length}
        {#if filtered}
          <Empty status="success" count={0} type="no-results" screen="notifications.filtered" replacesHeading heading="Nothing under these filters."
            line="Clear a filter, or widen the dates; done and cleared items stay listed under Everything." />
        {:else if unreadOnly === 'unread'}
          <Empty status="success" count={0} type="cleared" screen="notifications.caught-up" replacesHeading heading="Nothing unread."
            line="You are caught up. What you read, marked done or saw clear stays under Everything." />
        {:else}
          <Empty status="success" count={0} type="first-use" screen="notifications.none" replacesHeading heading="Nothing yet."
            line="Alerts, failed jobs, finished deep dives and what waits for you will collect here as they happen." />
        {/if}
      {:else}
        {#each groups as g (g.id)}
          <section class="group" data-notes-group={g.id} aria-labelledby="notes-g-{g.id}">
            {#if app === 'all'}
              <h3 class="group-head" id="notes-g-{g.id}"><AppMark app={g.id} size={16} /><span class="t-label">{g.name}</span><span class="t-secondary group-meta">{g.rows.length} shown · {byApp[g.id] ?? 0} unread on the bell</span></h3>
            {:else}
              <h3 class="sr-only" id="notes-g-{g.id}">{g.name}</h3>
            {/if}
            <ul class="list">
              {#each g.rows as n (n.id)}
                <li out:rowOut><NoteRow note={n} onread={read} ondone={done} onprompt={decide} pending={(markRead.isPending && markRead.variables === n.id) || (markDone.isPending && markDone.variables === n.id) || (promptDecision.isPending && promptDecision.variables?.note.id === n.id)}
                  selectable selected={isSel(n.id)} onselect={toggle} /></li>
              {/each}
            </ul>
          </section>
        {/each}
        {#if stack.length || notes.data?.next_before}
          <nav class="pager" aria-label="Pages">
            <Button size="sm" variant="neutral" unavailable={!stack.length ? 'This is the newest page.' : undefined} onclick={newer} data-notes-newer>Newer</Button>
            <Button size="sm" variant="neutral" unavailable={!notes.data?.next_before ? 'Nothing older.' : undefined} onclick={older} data-notes-older>Older</Button>
          </nav>
        {/if}
      {/if}
      <NoteSelectBar count={selCount} all={!!allMatching} pending={bulk.isPending ? bulk.variables?.action ?? null : null} {noRead} {noDone}
        onread={() => bulkMark('read')} ondone={() => bulkMark('done')} onclear={clearSelection} />
    </section>
    <ConfirmDialog bind:open={confirmAll} key="notes-read-all" kind="NOTIFICATIONS" title={`Mark ${unreadMatching} notifications read?`} body={allBody}
      confirm={`Mark ${unreadMatching} read`} variant="primary" pendingLabel="Marking..." onconfirm={runReadAll} />
  {/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Notification" />{/snippet}
</Screen>

<style>
  .filters { display: flex; flex-wrap: wrap; align-items: end; gap: var(--size-3) var(--size-4); }
  .f { display: grid; gap: var(--size-1); }
  .lab { color: var(--fg-muted); }
  .sel { max-width: 280px; height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; }
  .sel:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .block { display: grid; gap: var(--size-2); min-width: 0; }
  .sel-tools { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-4); }
  .pick-page { display: inline-flex; align-items: center; gap: var(--size-2); min-height: var(--size-6); color: var(--fg); cursor: pointer; }
  .pick-page input { width: var(--size-4); height: var(--size-4); margin: 0; accent-color: var(--fg); cursor: pointer; }
  .pick-page input:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .tools { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-2) var(--size-4); }
  .u { color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; }
  .u:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .list { margin: 0; padding: 0; list-style: none; }
  .apps { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--size-2); margin-bottom: var(--size-4); }
  @media (width < 1024px) { .apps { display: flex; overflow-x: auto; scrollbar-width: none; margin-bottom: var(--size-3); } .app { flex: none; min-width: 136px; padding: var(--size-2) var(--size-3); } }
  .app { display: grid; align-content: start; gap: var(--size-1); padding: var(--size-3); text-align: left; border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; cursor: pointer; min-width: 0; }
  @media (hover: hover) { .app:hover { border-color: var(--border-hover); } }
  @media (prefers-reduced-motion: no-preference) { .app { transition: translate var(--motion-fast) var(--ease-enter); } .app:active { translate: 0 1px; } }
  .app:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .app[aria-pressed='true'] { border-color: var(--fg); box-shadow: inset 0 -2px 0 var(--fg); background: var(--bg-element); }
  .app-head { display: flex; align-items: center; gap: var(--size-2); font-weight: 500; }
  .app-name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .app-n { font-variant-numeric: tabular-nums; }
  .app-line { color: var(--fg-muted); overflow: hidden; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; }
  @media (width < 1024px) { .app-line { display: none; } }
  .group + .group { margin-top: var(--size-4); }
  .group-head { display: flex; align-items: center; gap: var(--size-2); margin: 0; padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); font-weight: 500; }
  .group-meta { margin-left: auto; color: var(--fg-muted); font-weight: 400; }
  .pager { display: flex; gap: var(--size-2); justify-content: flex-end; padding-top: var(--size-3); }
</style>
