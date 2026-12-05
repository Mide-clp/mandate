<!--
  ChatsLists: the approved and available chats of Meme Desk's Chats group (FRONTEND, the Chats group; decision D20; the
  M6 brief 5), drawn in place of the meme.tg.chats field. Nothing is approved until the operator approves it here.
  Approved chats: one row per entry of meme.tg.chats (model.ChatEntry) with its generic source id (from the available
  list), title, kind, role (changeable), the per chat AI may read text switch (D17), and who approved it and when.
  Remove opens a dialog with the "also delete its stored messages" checkbox; it sets removed_at, removed_by and purge
  and never deletes the entry, so a removed chat stays listed as removed and can be approved again. A seeded entry that
  names a chat by username only (ref, no chat_id) waits for the chat list to resolve it.
  Available chats: meme.tg.available (model.AvailableChat) as of its last write, read once by the sidecar when the
  operator presses Refresh available chats (a write of meme.tg.refresh_requested_at), each with Approve as source and
  Approve as context. Approving as a source also switches meme.sources.{id}.enabled on in the same dialog.
  Every change writes the whole meme.tg.chats list through PUT /api/platform/settings/meme.tg.chats. The internal keys
  meme.tg.available and meme.tg.notify_chat are never edited here; of the alert chat only whether it is set is shown.
  Chat ids are never shown. Props: field (the chat_list field), values and updated (the segment's), onchanged.
  Hooks: [data-field="meme.tg.chats"], [data-chats="approved|available"], [data-chat] with data-state
  (active|waiting|removed) and data-source, [data-available-as-of], [data-refresh-asked], [data-notify].
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import Button from '#lib/components/Button.svelte';
  import Toggle from '../controls/Toggle.svelte';
  import Segmented from '../controls/Segmented.svelte';
  import ChatsDialog from './ChatsDialog.svelte';
  import { ApiError } from '#lib/api/error';
  import { putSegmentKey, type SegmentField } from '#lib/api/platform-settings';

  type Kind = 'group' | 'channel' | 'saved';
  type Role = 'signal_source' | 'context_only';
  type ChatEntry = {
    chat_id: number | null; ref?: string; title?: string; kind?: Kind; role: Role; model_text: boolean; approved_by: string; approved_at: string;
    via?: string; removed_at?: string | null; removed_by?: string; purge?: boolean;
  };
  type AvailableChat = { chat_id: number; title: string; kind: Kind; username?: string; members_hint: number | null; source_id: string };

  let { field, values, updated, onchanged }: {
    field: SegmentField; values: Record<string, unknown>; updated: Record<string, { at: string; by: string | null }>; onchanged: () => Promise<unknown>;
  } = $props();

  const ACTOR = 'operator'; // the platform writes every Settings change as the operator
  const CHATS = 'meme.tg.chats';
  const REFRESH = 'meme.tg.refresh_requested_at';
  const switchKey = (sid: string) => `meme.sources.${sid}.enabled`;

  const chats = $derived(Array.isArray(values[CHATS]) ? (values[CHATS] as ChatEntry[]) : []);
  const available = $derived(Array.isArray(values['meme.tg.available']) ? (values['meme.tg.available'] as AvailableChat[]) : []);
  const availableAt = $derived(updated['meme.tg.available']?.at ?? null);
  const asked = $derived(typeof values[REFRESH] === 'string' ? (values[REFRESH] as string) : null);
  const waitingForList = $derived(asked !== null && (availableAt === null || Date.parse(asked) > Date.parse(availableAt)));
  const notifySet = $derived.by(() => {
    const n = values['meme.tg.notify_chat'] as { chat_id?: number | null; ref?: string } | null | undefined;
    return !!n && typeof n === 'object' && (typeof n.chat_id === 'number' || norm(n.ref ?? '') !== '');
  });
  const retentionZero = $derived(values['meme.chat_retention_days'] === 0);
  const modelOff = $derived(values['meme.tg.model_extract_enabled'] === false);

  function norm(s: string): string {
    let t = s.trim();
    for (const p of ['https://t.me/', 'http://t.me/', 't.me/', '@']) if (t.startsWith(p)) t = t.slice(p.length);
    return t.toLowerCase();
  }
  /** model.ChatEntry.Matches: by chat id, or for a seeded entry without one, by username. */
  function matches(e: ChatEntry, a: AvailableChat): boolean {
    if (typeof e.chat_id === 'number') return e.chat_id === a.chat_id;
    return !!e.ref && !!a.username && norm(e.ref) === norm(a.username);
  }
  const removed = (e: ChatEntry) => typeof e.removed_at === 'string' && e.removed_at !== '';
  const listed = (e: ChatEntry) => available.find((a) => matches(e, a)) ?? null;

  type Row = { i: number; e: ChatEntry; a: AvailableChat | null; sid: string | null; name: string; state: 'active' | 'waiting' | 'removed' };
  const rows = $derived.by<Row[]>(() => {
    const out = chats.map((e, i) => {
      const a = listed(e);
      const state: Row['state'] = removed(e) ? 'removed' : e.chat_id === null && !a ? 'waiting' : 'active';
      const name = e.title || a?.title || (e.ref ? `@${norm(e.ref)}` : 'Unnamed chat');
      return { i, e, a, sid: a?.source_id ?? null, name, state };
    });
    const rank = { active: 0, waiting: 1, removed: 2 } as const;
    return out.sort((x, y) => rank[x.state] - rank[y.state] || x.i - y.i);
  });
  const current = $derived(rows.filter((r) => r.state !== 'removed'));
  const gone = $derived(rows.filter((r) => r.state === 'removed'));
  /** Available chats no active entry already names; one a removed entry names is offered again. */
  const offered = $derived(available
    .map((a) => ({ a, prior: chats.findIndex((e) => matches(e, a)) }))
    .filter(({ prior }) => prior < 0 || removed(chats[prior])));

  const kindWord = (k: Kind | undefined) => (k === 'saved' ? 'saved messages' : k ?? 'kind unknown');
  const roleWord = (r: Role) => (r === 'signal_source' ? 'signal source' : 'context only');
  const fmt = (iso: string | null | undefined, withTime: boolean) => {
    if (!iso) return 'n/a';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return 'n/a';
    const day = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' }).format(d);
    if (!withTime) return day;
    return `${day} ${new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', hour12: false, timeZone: 'UTC' }).format(d)} UTC`;
  };
  const members = (n: number | null) => (n === null ? '' : ` · about ${new Intl.NumberFormat('en-GB').format(n)} members`);
  const message = (e: unknown) => (e instanceof ApiError ? e.message : 'Could not save. Check the connection and retry.');

  // Writes. The whole list always travels, built from the values the segment last read; nothing is ever dropped.
  const snapshot = (): ChatEntry[] => structuredClone($state.snapshot(chats)) as ChatEntry[];
  async function writeChats(next: ChatEntry[]) {
    await putSegmentKey(CHATS, next);
  }
  /** A signal source's switch, when the chat has an id and the switch is not on already. Its own request, after the list. */
  async function switchOn(sid: string | null): Promise<string | null> {
    if (!sid || values[switchKey(sid)] === true) return null;
    try { await putSegmentKey(switchKey(sid), true); return null; }
    catch (e) { return `The chat is saved, but its source switch was not: ${message(e)} Switch ${sid} on in the Sources group.`; }
  }

  // The approve dialog: from an available chat, or again for a removed entry.
  type Approving = { name: string; sid: string | null; index: number; avail: AvailableChat | null; again: boolean };
  let approving = $state<Approving | null>(null);
  let notice = $state(''); // a source switch that did not save after its chat did
  let approveOpen = $state(false);
  let approveRole = $state<Role>('signal_source');
  let approveText = $state(true);
  function openApprove(t: Approving, role: Role) {
    approving = t;
    approveRole = role;
    approveText = t.index >= 0 ? chats[t.index].model_text !== false : true;
    approveOpen = true;
  }
  async function approve() {
    const t = approving;
    if (!t) return;
    const next = snapshot();
    const now = new Date().toISOString();
    const base: ChatEntry = t.index >= 0 ? next[t.index] : { chat_id: t.avail!.chat_id, role: approveRole, model_text: approveText, approved_by: ACTOR, approved_at: now };
    const entry: ChatEntry = { ...base, role: approveRole, model_text: approveText, approved_by: ACTOR, approved_at: now };
    delete entry.removed_at; delete entry.removed_by; delete entry.purge; delete entry.via;
    if (t.avail) {
      entry.chat_id = t.avail.chat_id;
      entry.title = t.avail.title;
      entry.kind = t.avail.kind;
    }
    if (t.index >= 0) next[t.index] = entry; else next.push(entry);
    await writeChats(next);
    const warn = approveRole === 'signal_source' ? await switchOn(t.sid) : null;
    await onchanged();
    notice = warn ?? '';
    toast(`${t.again ? 'Approved again' : 'Approved'}: ${t.sid ?? t.name} as ${approveRole === 'signal_source' ? 'a signal source' : 'context only'}.`);
  }

  // The remove dialog.
  let removing = $state<Row | null>(null);
  let removeOpen = $state(false);
  let purge = $state(false);
  function openRemove(r: Row) { removing = r; purge = false; removeOpen = true; }
  async function remove() {
    const r = removing;
    if (!r) return;
    const next = snapshot();
    next[r.i] = { ...next[r.i], removed_at: new Date().toISOString(), removed_by: ACTOR, purge };
    await writeChats(next);
    await onchanged();
    toast(`Removed ${r.sid ?? r.name}. ${purge ? 'Its stored messages will be deleted.' : 'Its stored messages are kept until they expire.'}`);
  }

  // In-row edits: the role and the AI may read text switch. Each writes the list on its own.
  let rowError = $state<Record<number, string>>({});
  let rowBusy = $state<Record<number, boolean>>({});
  async function edit(r: Row, change: Partial<ChatEntry>, done: string) {
    rowError[r.i] = '';
    rowBusy[r.i] = true;
    try {
      const next = snapshot();
      next[r.i] = { ...next[r.i], ...change };
      await writeChats(next);
      const warn = change.role === 'signal_source' ? await switchOn(r.sid) : null;
      await onchanged();
      toast(done);
      if (warn) rowError[r.i] = warn;
    } catch (e) { rowError[r.i] = message(e); }
    finally { rowBusy[r.i] = false; }
  }

  // Refresh: one write of the time asked; the sidecar reads the chat list once when it sees it.
  let refreshBusy = $state(false);
  let refreshError = $state('');
  async function refresh() {
    refreshBusy = true; refreshError = '';
    try {
      await putSegmentKey(REFRESH, new Date().toISOString());
      await onchanged();
      toast('Asked for the chat list. It updates when the sidecar next reads your chats.');
    } catch (e) { refreshError = message(e); }
    finally { refreshBusy = false; }
  }

  const nonce = $props.id();
</script>

<div class="chats" data-field={field.key} data-component="ChatsLists">
  <div class="head">
    <h4 class="t-body name" id={`${nonce}-ap`}>{field.label}</h4>
    {#if field.help}<p class="t-secondary muted">{field.help}</p>{/if}
    {#if retentionZero}
      <p class="t-caption muted">Message text kept is 0 days, so no chat text reaches a model whatever the switches below say.</p>
    {:else if modelOff}
      <p class="t-caption muted">AI reads chat text is off, so the switches below wait until it is on again.</p>
    {/if}
  </div>

  <div class="list" data-chats="approved" aria-labelledby={`${nonce}-ap`} role="group">
    {#if current.length === 0}
      <p class="t-secondary muted empty">None approved yet. The sidecar reads no chat until you approve one below.</p>
    {/if}
    {#each current as r (r.i)}
      <div class="chat" data-chat data-state={r.state} data-source={r.sid ?? undefined}>
        <div class="who">
          <p class="t-body line"><span class="t-data sid">{r.sid ?? 'no id yet'}</span> <span class="title">{r.name}</span></p>
          <p class="t-caption muted">
            {#if r.state === 'waiting'}Waiting for the chat list: refresh it to resolve this chat.{:else}{kindWord(r.e.kind ?? r.a?.kind)}{/if}
            · approved {fmt(r.e.approved_at, false)} by {r.e.approved_by}{r.e.via ? ` (${r.e.via})` : ''}
          </p>
        </div>
        <div class="acts">
          <Segmented label={`Role of ${r.sid ?? r.name}`} value={r.e.role} options={[{ value: 'signal_source', label: 'Signal source' }, { value: 'context_only', label: 'Context only' }]}
            onchange={(v) => edit(r, { role: v }, `${r.sid ?? r.name} is now ${roleWord(v)}.`)} />
          <Toggle label={`AI may read text: ${r.sid ?? r.name}`} hideLabel checked={r.e.model_text !== false}
            unavailable={rowBusy[r.i] ? 'Saving the last change.' : undefined}
            onchange={(v) => edit(r, { model_text: v }, `AI may read text in ${r.sid ?? r.name}: ${v ? 'on' : 'off'}.`)} />
          <span class="t-caption muted" aria-hidden="true">AI may read text</span>
          <Button size="sm" variant="ghost" onclick={() => openRemove(r)}>Remove</Button>
        </div>
        {#if rowError[r.i]}<p class="t-caption err" role="alert">{rowError[r.i]}</p>{/if}
      </div>
    {/each}
    {#if notice}<p class="t-caption err notice" role="alert">{notice}</p>{/if}
    {#if gone.length}
      <h5 class="t-label muted sub">Removed</h5>
      {#each gone as r (r.i)}
        <div class="chat" data-chat data-state="removed" data-source={r.sid ?? undefined}>
          <div class="who">
            <p class="t-body line"><span class="t-data sid">{r.sid ?? 'no id yet'}</span> <span class="title">{r.name}</span> <span class="t-label tag">removed</span></p>
            <p class="t-caption muted">Removed {fmt(r.e.removed_at, false)}{r.e.removed_by ? ` by ${r.e.removed_by}` : ''} · {r.e.purge ? 'stored messages deleted' : 'stored messages kept until they expire'}</p>
          </div>
          <div class="acts">
            <Button size="sm" onclick={() => openApprove({ name: r.name, sid: r.sid, index: r.i, avail: r.a, again: true }, r.e.role)}>Approve again</Button>
          </div>
        </div>
      {/each}
    {/if}
  </div>

  <div class="head avail-head">
    <h4 class="t-body name" id={`${nonce}-av`}>Available chats</h4>
    <p class="t-secondary muted" data-available-as-of>
      {availableAt ? `Your chats as of ${fmt(availableAt, true)}. Read once per refresh, never continuously.` : 'No chat list yet. Refresh to have the sidecar read your chats once.'}
    </p>
    <div class="refresh">
      <Button size="sm" pending={refreshBusy} pendingLabel="Asking..." onclick={refresh}>Refresh available chats</Button>
      {#if waitingForList}<p class="t-caption muted" data-refresh-asked>Asked at {fmt(asked, true)}; the list updates when the sidecar reads it.</p>{/if}
    </div>
    {#if refreshError}<p class="t-caption err" role="alert">{refreshError}</p>{/if}
  </div>
  <div class="list" data-chats="available" aria-labelledby={`${nonce}-av`} role="group">
    {#if availableAt && offered.length === 0}
      <p class="t-secondary muted empty">Every chat on the list is approved.</p>
    {/if}
    {#each offered as { a, prior } (a.chat_id)}
      <div class="chat" data-chat data-state="available" data-source={a.source_id}>
        <div class="who">
          <p class="t-body line"><span class="t-data sid">{a.source_id}</span> <span class="title">{a.title}</span>{#if prior >= 0} <span class="t-label tag">removed earlier</span>{/if}</p>
          <p class="t-caption muted">{kindWord(a.kind)}{members(a.members_hint)}</p>
        </div>
        <div class="acts">
          <Button size="sm" onclick={() => openApprove({ name: a.title, sid: a.source_id, index: prior, avail: a, again: prior >= 0 }, 'signal_source')}>Approve as source</Button>
          <Button size="sm" onclick={() => openApprove({ name: a.title, sid: a.source_id, index: prior, avail: a, again: prior >= 0 }, 'context_only')}>Approve as context</Button>
        </div>
      </div>
    {/each}
  </div>

  <p class="t-caption muted" data-notify={notifySet ? 'set' : 'unset'}>
    {notifySet ? 'Alert chat: set at setup. It is changed outside Settings.' : 'Alert chat: not set. The desk sends no Telegram alerts.'}
  </p>
</div>

{#if approving}
  {@const t = approving}
  {@const switchState = t.sid ? values[switchKey(t.sid)] : undefined}
  <ChatsDialog bind:open={approveOpen} key="chat-approve" kind="APPROVE A CHAT" title={`${t.again ? 'Approve again' : 'Approve'} ${t.name}?`}
    body="The sidecar starts reading it within one poll and catches up on recent messages. You can change the role or remove it at any time."
    confirm="Approve" pendingLabel="Saving..." onconfirm={approve}>
    <Segmented label="Role" value={approveRole} onchange={(v) => (approveRole = v)}
      options={[{ value: 'signal_source', label: 'Signal source' }, { value: 'context_only', label: 'Context only' }]} />
    <p class="t-caption muted dlg-line">
      {#if approveRole === 'signal_source'}
        Its calls become signals.
        {#if !t.sid}Its source switch is turned on when the chat list gives it an id.
        {:else if switchState === true}Source {t.sid} is already switched on.
        {:else}This also switches source {t.sid} on{switchState === false ? ', which is off now' : ''}.{/if}
      {:else}
        Its coins only add attention; it raises no signals and its source switch is left as it is.
      {/if}
    </p>
    <Toggle label="AI may read text" checked={approveText} onchange={(v) => (approveText = v)} />
  </ChatsDialog>
{/if}

{#if removing}
  {@const r = removing}
  <ChatsDialog bind:open={removeOpen} key="chat-remove" kind="REMOVE A CHAT" title={`Remove ${r.name}?`}
    body="Reading stops at the sidecar's next poll. Its signals and readings stay, and it stays listed as removed so you can approve it again."
    confirm="Remove" variant="destructive-solid" pendingLabel="Removing..." onconfirm={remove}>
    <label class="check t-body">
      <input type="checkbox" bind:checked={purge} />
      <span>Also delete its stored messages</span>
    </label>
  </ChatsDialog>
{/if}

<style>
  .chats { display: grid; gap: var(--size-3); min-width: 0; padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); }
  .head { display: grid; gap: 2px; min-width: 0; }
  .head p, .head h4 { margin: 0; }
  .avail-head { margin-top: var(--size-3); }
  .name { font-weight: 500; }
  .muted { color: var(--fg-muted); }
  .list { display: grid; min-width: 0; border-top: 1px solid var(--border-subtle); }
  .empty { margin: 0; padding: var(--size-3) 0; }
  .sub { margin: var(--size-4) 0 0; padding-bottom: var(--size-2); border-bottom: 1px solid var(--border-subtle); }
  .chat { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--size-2) var(--size-4); align-items: center; padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); min-width: 0; }
  @media (width < 1024px) { .chat { grid-template-columns: minmax(0, 1fr); } }
  .chat[data-state="removed"] .title { color: var(--fg-muted); }
  .who { display: grid; gap: 2px; min-width: 0; }
  .who p { margin: 0; }
  .line { overflow-wrap: anywhere; }
  .sid { margin-right: var(--size-2); }
  .title { font-weight: 500; }
  .tag { margin-left: var(--size-2); color: var(--fg-muted); }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); min-width: 0; }
  .refresh { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); margin-top: var(--size-2); }
  .refresh p { margin: 0; }
  .err { margin: 0; grid-column: 1 / -1; color: var(--fg-danger); }
  .dlg-line { margin: 0; }
  .notice { padding: var(--size-2) 0; }
  .check { display: flex; align-items: center; gap: var(--size-2); cursor: pointer; }
  .check input { width: 18px; height: 18px; accent-color: var(--fg); }
</style>
