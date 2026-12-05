<!--
  AppSegment: one app's segment of the platform Settings (FRONTEND 4.4, decision D14), drawn from the schema the app
  serves (GET /api/platform/settings/schema?app=) with its values (GET /api/platform/settings?app=). One generic
  renderer: it knows no app's keys. The versioned block (an app's risk limits) edits as one draft and saves as the next
  rule set with one button; every plain field saves on its own. A mode_switch field (D32) is the app's paper or live
  switch: ModeSwitch runs the app's own switch and never writes the key. A raise of a field the schema marks with confirm asks
  for the app's confirm token first and names the change in the dialog the server composes; a cut writes at once. A
  boolean the schema gives an off_confirm (a stop rule) asks before it is switched off, in the schema's own words of
  what turning it off then means; backing out leaves it on and writes nothing.
  Visibly separate from the other segments: a thick rule, the segment title, the app chip and a neutral tint.
  Finding a setting (the operator's note of 9 Nov 2026: as easy as in the research segment): the schema's sections
  group every field by what you are trying to do (sectionsOf: whole groups, single keys through a section's parts, the
  rails in one; every key once). A lede counts them and the ones changed from their defaults; a search box filters by
  name, description and key and marks the words it matched; SegmentIndex maps the sections (a sticky numbered rail on
  desk, a jump menu on a phone). Each section is an anchor, #<app>-<section id> (#meme-limits, #meme-sources), with a
  number, its one line, its count and its changed count; each field that differs from its default says so and names
  the default. A hash on arrival or a later hash change lands on its section once the schema is drawn.
  Props: app (the segment's app id), chip (the app chip's words, e.g. "Meme Desk · paper"), extra (an app's own block
  drawn at the end of the section it belongs to, given the section id, such as Meme Desk's sources in "sources", D30),
  extraWords (per section id, the words the search matches the extra block by; a section without words gets no block).
-->
<script lang="ts">
  import { untrack, type Snippet } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { createQuery, useQueryClient } from '@tanstack/svelte-query';
  import { toast } from 'svelte-sonner';
  import Button from '#lib/components/Button.svelte';
  import Chip from '#lib/components/Chip.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import Skeleton from '#lib/components/Skeleton.svelte';
  import Lede from '#lib/components/Lede.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import { reveal } from '#lib/motion/reveal';
  import { jumpTo } from '#lib/nav/jump';
  import SegmentIndex, { type IndexEntry, type Tick } from './SegmentIndex.svelte';
  import Toggle from '../controls/Toggle.svelte';
  import ChatsLists from './ChatsLists.svelte';
  import ChatsRetentionNote from './ChatsRetentionNote.svelte';
  import ModeSwitch from './ModeSwitch.svelte';
  import { ApiError } from '#lib/api/error';
  import {
    getSegmentSchema, getSegmentValues, getRaiseToken, putSegmentKey, postRuleSet, raises, readPath, writePath, sectionsOf, changedFromDefault,
    type SegmentField, type SegmentSection,
  } from '#lib/api/platform-settings';

  let { app, chip, extra, extraWords = {} }: { app: string; chip: string; extra?: Snippet<[string]>; extraWords?: Record<string, string> } = $props();
  const desk = new MediaQuery('(width >= 1024px)', true);
  const qc = useQueryClient();
  const schemaQ = createQuery(() => ({ queryKey: ['platform-settings', app, 'schema'], queryFn: () => getSegmentSchema(app), staleTime: 300_000 }));
  const valuesQ = createQuery(() => ({ queryKey: ['platform-settings', app, 'values'], queryFn: () => getSegmentValues(app) }));
  const refresh = () => qc.invalidateQueries({ queryKey: ['platform-settings', app, 'values'] });

  const schema = $derived(schemaQ.data ?? null);
  const values = $derived(valuesQ.data?.values ?? {});
  const versioned = $derived(valuesQ.data?.versioned ?? null);
  const active = $derived(versioned?.active ?? null);
  const nextVersion = $derived((active?.version ?? 0) + 1);

  // Sections, search and the changed-from-default marks.
  const sections = $derived<SegmentSection[]>(schema ? sectionsOf(schema) : []);
  const anchor = (s: SegmentSection) => `${app}-${s.id}`;
  const fieldsOf = (s: SegmentSection): SegmentField[] => [...(s.versioned ? (schema?.versioned?.fields ?? []) : []), ...s.blocks.flatMap((b) => b.fields)];
  const isChanged = (f: SegmentField) => changedFromDefault(f, values[f.key]);
  let query = $state('');
  const terms = $derived(query.trim().toLowerCase().split(/\s+/).filter(Boolean));
  const searching = $derived(terms.length > 0);
  const hay = (f: SegmentField, s: SegmentSection) => `${f.label} ${f.help ?? ''} ${f.key} ${s.title}`.toLowerCase();
  const hit = (f: SegmentField, s: SegmentSection) => !searching || terms.every((t) => hay(f, s).includes(t));
  const extraHit = (s: SegmentSection) => !!extra && extraWords[s.id] !== undefined && searching && terms.every((t) => `${extraWords[s.id]} ${s.title}`.toLowerCase().includes(t));
  const hitsOf = (s: SegmentSection) => fieldsOf(s).filter((f) => hit(f, s)).length;
  const total = $derived(sections.reduce((n, s) => n + fieldsOf(s).length, 0));
  const changedTotal = $derived(sections.reduce((n, s) => n + fieldsOf(s).filter(isChanged).length, 0));
  const found = $derived(searching ? sections.reduce((n, s) => n + hitsOf(s), 0) : total);
  const sectionShown = (s: SegmentSection) => !searching || hitsOf(s) > 0 || extraHit(s);
  const entries = $derived<IndexEntry[]>(sections.map((s, i) => {
    const fs = fieldsOf(s);
    const ticks: Tick[] = fs.map((f) => (searching ? (hit(f, s) ? 'hit' : 'dim') : isChanged(f) ? 'changed' : 'same'));
    return { anchor: anchor(s), n: i + 1, title: s.title, count: fs.length, changed: fs.filter(isChanged).length, ticks, hidden: !sectionShown(s), matches: searching ? hitsOf(s) : null };
  }));
  const shownSections = $derived(sections.filter(sectionShown).length);
  /** The text split around the search's words, for <mark>. */
  function parts(text: string): { t: string; m: boolean }[] {
    if (!searching) return [{ t: text, m: false }];
    const re = new RegExp(`(${terms.map((t) => t.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|')})`, 'gi');
    return text.split(re).filter(Boolean).map((t) => ({ t, m: terms.includes(t.toLowerCase()) }));
  }
  const shortJson = (v: unknown) => { const t = JSON.stringify(v); return t.length > 48 ? `${t.slice(0, 46)}...` : t; };
  const sayDefault = (f: SegmentField): string => {
    const v = f.default;
    if (v === null || v === undefined) return 'not set';
    if (f.type === 'json' || f.type === 'chat_list') return shortJson(v);
    return say(f, v);
  };

  // A hash names a section (#meme-limits; the older #meme-sources, #meme-mode and #meme-chats are sections too): land on
  // it once the sections are drawn, and again whenever the hash changes.
  let landed = '';
  $effect(() => {
    if (!sections.length) return;
    const go = () => {
      const h = decodeURIComponent(location.hash.slice(1));
      if (!h.startsWith(`${app}-`) || h === landed) return;
      if (!sections.some((s) => anchor(s) === h)) return;
      landed = h;
      query = '';
      requestAnimationFrame(() => void jumpTo(h, { focus: false }));
    };
    go();
    const onHash = () => { landed = ''; go(); };
    addEventListener('hashchange', onHash);
    return () => removeEventListener('hashchange', onHash);
  });

  const day = (iso: string | null | undefined) => {
    if (!iso) return 'n/a';
    const d = new Date(iso);
    return Number.isNaN(d.getTime()) ? 'n/a' : new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' }).format(d);
  };
  const shownValue = (f: SegmentField, v: unknown): string => {
    if (v === null || v === undefined) return '';
    if (f.type === 'json' || f.type === 'chat_list') return JSON.stringify(v, null, 1);
    return String(v);
  };
  const say = (f: SegmentField, v: unknown): string => {
    if (v === null || v === undefined) return 'not set';
    if (f.type === 'boolean') return v ? 'on' : 'off';
    if (f.type === 'choice') return f.options?.find((o) => o.value === v)?.label ?? String(v);
    if (f.type === 'json' || f.type === 'chat_list') return 'the new value';
    return `${v}${f.unit ? ` ${f.unit}` : ''}`;
  };
  /** The typed value of a field's text, or an error sentence. */
  function parse(f: SegmentField, text: string): { ok: true; value: unknown } | { ok: false; error: string } {
    const t = text.trim();
    if (f.type === 'number' || f.type === 'integer') {
      const n = Number(t.replace(/[,\s]/g, ''));
      if (t === '' || Number.isNaN(n)) return { ok: false, error: `${f.label} must be a number.` };
      if (f.type === 'integer' && !Number.isInteger(n)) return { ok: false, error: `${f.label} must be a whole number.` };
      if (f.min !== undefined && n < f.min) return { ok: false, error: `${f.label} must be at least ${f.min}${f.unit ? ` ${f.unit}` : ''}.` };
      if (f.max !== undefined && n > f.max) return { ok: false, error: `${f.label} must be at most ${f.max}${f.unit ? ` ${f.unit}` : ''}.` };
      return { ok: true, value: n };
    }
    if (f.type === 'json') { try { return { ok: true, value: JSON.parse(t) }; } catch { return { ok: false, error: `${f.label} must be valid JSON.` }; } }
    return { ok: true, value: t };
  }

  // The confirm dialog: the server composes the sentence that names the money; the write carries its token.
  type Pending = { title: string; body: string; confirm: string; backOut: string; run: () => Promise<unknown> };
  let pending = $state<Pending | null>(null);
  let dialogOpen = $state(false);
  async function guarded(action: string | undefined, key: string, value: unknown, needs: boolean, write: (token?: string) => Promise<unknown>) {
    if (!needs || !action) return write();
    const t = await getRaiseToken(action, key, value);
    pending = { title: t.title, body: t.body, confirm: t.confirm || 'Confirm', backOut: t.back_out || 'Cancel', run: () => write(t.token) };
    dialogOpen = true;
  }
  const message = (e: unknown) => (e instanceof ApiError ? e.message : 'Could not save. Check the connection and retry.');

  // Plain keys: one at a time.
  let drafts = $state<Record<string, string>>({});
  let errors = $state<Record<string, string>>({});
  let busy = $state<Record<string, boolean>>({});
  const plainText = (f: SegmentField) => drafts[f.key] ?? shownValue(f, values[f.key]);
  const plainDirty = (f: SegmentField) => f.key in drafts && drafts[f.key] !== shownValue(f, values[f.key]);
  async function savePlain(f: SegmentField, value: unknown) {
    errors[f.key] = '';
    const from = values[f.key];
    const write = async (token?: string) => {
      busy[f.key] = true;
      try {
        await putSegmentKey(f.key, value, token);
        delete drafts[f.key];
        await refresh();
        toast(`${f.label}: ${say(f, value)}.`);
      } finally { busy[f.key] = false; }
    };
    try { await guarded(f.confirm, f.key, value, raises(f, from, value), write); }
    catch (e) { errors[f.key] = message(e); }
  }
  // A switch whose off needs saying first: the schema's words in a dialog; backing out puts the switch back.
  let offField = $state<SegmentField | null>(null);
  let offOpen = $state(false);
  let toggleKeys = $state<Record<string, number>>({});
  function switchTo(f: SegmentField, v: boolean) {
    if (!v && f.off_confirm && values[f.key] !== false) { offField = f; offOpen = true; return; }
    void savePlain(f, v);
  }
  $effect(() => {
    if (offOpen || !offField) return;
    // closed without the write landing: the switch goes back to what is saved
    const k = offField.key;
    untrack(() => { toggleKeys[k] = (toggleKeys[k] ?? 0) + 1; offField = null; });
  });
  async function confirmOff() {
    const f = offField;
    if (!f) return;
    await putSegmentKey(f.key, false);
    await refresh();
    toast(`${f.label}: off.`);
  }

  function submitPlain(f: SegmentField) {
    const p = parse(f, plainText(f));
    if (!p.ok) { errors[f.key] = p.error; return; }
    void savePlain(f, p.value);
  }

  // The versioned block: one draft over every field, saved as the next rule set.
  let rails = $state<Record<string, string>>({});
  let railsNote = $state('');
  let railsError = $state('');
  let railsBusy = $state(false);
  const railText = (f: SegmentField) => rails[f.key] ?? shownValue(f, readPath(active?.value, f.key));
  const railsDirty = $derived(Object.entries(rails).some(([k, t]) => {
    const f = schema?.versioned?.fields.find((x) => x.key === k);
    return f ? t !== shownValue(f, readPath(active?.value, k)) : false;
  }));
  async function saveRules() {
    const block = schema?.versioned;
    if (!block) return;
    railsError = '';
    const next: Record<string, unknown> = structuredClone($state.snapshot(active?.value ?? {})) as Record<string, unknown>;
    let raised = false;
    let action: string | undefined;
    for (const f of block.fields) {
      if (!(f.key in rails)) continue;
      const p = parse(f, rails[f.key]);
      if (!p.ok) { railsError = p.error; return; }
      if (raises(f, readPath(active?.value, f.key), p.value)) { raised = true; action = f.confirm; }
      writePath(next, f.key, p.value);
    }
    const note = railsNote.trim() || `Rule set v${nextVersion}`;
    const write = async (token?: string) => {
      railsBusy = true;
      try {
        const r = await postRuleSet(block.key, next, note, token);
        rails = {};
        railsNote = '';
        await refresh();
        toast(`Saved rule set v${r.version}. It applies from the next decision.`);
      } finally { railsBusy = false; }
    };
    try { await guarded(action, block.key, next, raised, write); }
    catch (e) { railsError = message(e); }
  }

  const nonce = $props.id();
  const fid = (key: string) => `${nonce}-${key.replace(/[^A-Za-z0-9_-]/g, '_')}`;
</script>

<section class="segment" id={app} data-segment={app} data-component="AppSegment" aria-labelledby={`${nonce}-title`}>
  <header class="seg-head">
    <h2 class="t-heading seg-title" id={`${nonce}-title`}>{schema?.title ?? 'Settings'}</h2>
    <Chip>{chip}</Chip>
  </header>

  {#if schemaQ.isError || valuesQ.isError}
    <p class="t-body err" role="alert">This segment is not answering: {message(schemaQ.error ?? valuesQ.error)}</p>
  {:else if !schema || !valuesQ.data}
    <Skeleton lines={4} />
  {:else}
    <div class="lede">
      <Lede kicker={`${schema.title} settings`} figure={total} head={`settings in ${sections.length} sections, grouped by what you are doing.`}
        detail={`${changedTotal === 0 ? 'Every one is at its default' : `${changedTotal} changed from ${changedTotal === 1 ? 'its default' : 'their defaults'}`}${active ? `; the risk limits are rule set v${active.version}` : ''}. Find one by name, description or key, or jump to a section.`} />
    </div>

    <div class="find" role="search" aria-label={`Find a ${schema.title} setting`}>
      <div class="find-box">
        <Glyph name="search" size={16} />
        <label class="sr-only" for={fid('find')}>Find a setting</label>
        <input id={fid('find')} class="find-in" type="search" autocomplete="off" spellcheck="false" placeholder="Find a setting: name, description or key"
          bind:value={query} onkeydown={(e) => { if (e.key === 'Escape') query = ''; }} data-find />
        {#if searching}<button type="button" class="clear" aria-label="Clear the search" onclick={() => (query = '')}><Glyph name="x" size={16} /></button>{/if}
      </div>
      <p class="t-caption muted found" aria-live="polite" data-found={found}>
        {#if searching}{found === 0 ? 'No setting matches.' : `${found} of ${total} settings match, in ${shownSections} ${shownSections === 1 ? 'section' : 'sections'}.`}{:else}{total} settings · {changedTotal} changed from default{/if}
      </p>
    </div>

    {#snippet hl(text: string)}{#each parts(text) as p, i (i)}{#if p.m}<mark class="hit">{p.t}</mark>{:else}{p.t}{/if}{/each}{/snippet}
    {#snippet changedMark(f: SegmentField)}
      {#if isChanged(f)}<span class="t-caption chg" data-changed title={`Default: ${sayDefault(f)}`}><span class="dot" aria-hidden="true"></span>Changed<span class="def">{` · default ${sayDefault(f)}`}</span></span>{/if}
    {/snippet}

    <div class="body" class:desk={desk.current}>
      <SegmentIndex label={`${schema.title} sections`} {entries} desk={desk.current} />
      <div class="sections">
        {#if searching && found === 0 && !sections.some(extraHit)}
          <div class="none" data-no-match>
            <p class="t-body">Nothing in {schema.title} matches "{query.trim()}".</p>
            <p class="t-secondary muted">Try a shorter word, or a key such as {app}.ai_line_usd. <button type="button" class="link" onclick={() => (query = '')}>Clear the search</button></p>
          </div>
        {/if}
        {#each sections as s, si (s.id)}
          {@const fs = fieldsOf(s)}
          {@const ch = fs.filter(isChanged).length}
          <section class="sec ui-reveal" id={anchor(s)} data-section={s.id} aria-labelledby={fid(`sec-${s.id}`)} hidden={!sectionShown(s)} {@attach reveal(Math.min(si, 3))}>
            <header class="sec-head">
              <span class="t-micro num" aria-hidden="true">{String(si + 1).padStart(2, '0')}</span>
              <div class="sec-text">
                <h3 class="t-heading sec-title" id={fid(`sec-${s.id}`)}>{@render hl(s.title)}</h3>
                <p class="t-secondary muted sec-note">{s.note}</p>
              </div>
              <p class="t-caption sec-meta">
                <span data-count={fs.length}>{searching ? `${hitsOf(s)} of ${fs.length}` : fs.length} {fs.length === 1 ? 'setting' : 'settings'}</span>
                {#if ch}<span class="sec-chg" data-section-changed={ch}><span class="dot" aria-hidden="true"></span>{ch} changed</span>{/if}
                {#if s.versioned && active}<span>rule set v{active.version}</span>{/if}
              </p>
            </header>

            {#if s.versioned && schema.versioned}
              {@const block = schema.versioned}
              <div class="group rules" data-versioned={block.key} hidden={searching && !block.fields.some((f) => hit(f, s))}>
                <div class="g-head">
                  <h4 class="t-label g-title">{block.label}</h4>
                  <p class="t-secondary muted">{active ? `rule set v${active.version} · active since ${day(active.created_at)} · a change saves v${nextVersion}` : `no rule set yet · a save makes v${nextVersion}`}</p>
                </div>
                {#if block.note}<p class="t-secondary muted note">{block.note}</p>{/if}
                <div class="grid">
                  {#each block.fields as f (f.key)}
                    <div class="cell fx-row" data-field={f.key} hidden={!hit(f, s)}>
                      <label class="t-body name" for={fid(`rails-${f.key}`)}>{@render hl(f.label)}</label>
                      <div class="field">
                        <input id={fid(`rails-${f.key}`)} class="in t-data short" inputmode="decimal" aria-describedby={f.help ? fid(`rails-${f.key}-h`) : undefined}
                          value={railText(f)} oninput={(e) => (rails[f.key] = e.currentTarget.value)} />
                        {#if f.unit}<span class="t-secondary unit">{f.unit}</span>{/if}
                      </div>
                      {#if f.help}<p class="t-caption muted help" id={fid(`rails-${f.key}-h`)}>{@render hl(f.help)}</p>{/if}
                      <code class="t-caption key">{@render hl(`${block.key}.${f.key}`)}</code>
                    </div>
                  {/each}
                </div>
                <div class="save-row">
                  <label class="sr-only" for={fid('rails-note')}>Note for this rule set</label>
                  <input id={fid('rails-note')} class="in" placeholder="Why this change (kept with the rule set)" bind:value={railsNote} />
                  <Button variant="primary" pending={railsBusy} pendingLabel="Saving..." unavailable={railsDirty ? undefined : 'Change a limit first.'} onclick={saveRules}>{`Save as rule set v${nextVersion}`}</Button>
                </div>
                {#if railsError}<p class="t-caption err" role="alert">{railsError}</p>{/if}

                <h5 class="t-label g-title sub">Rule set history</h5>
                {#if versioned?.versions.length}
                  <table class="history" data-history>
                    <thead><tr><th scope="col">Version</th><th scope="col">State</th><th scope="col">Saved</th><th scope="col">By</th><th scope="col">Note</th></tr></thead>
                    <tbody>
                      {#each versioned.versions as v (v.version)}
                        <tr data-version={v.version}><td class="t-data">v{v.version}</td><td>{v.active ? 'active' : 'superseded'}</td><td>{day(v.created_at)}</td><td>{v.author}</td><td>{v.note ?? ''}</td></tr>
                      {/each}
                    </tbody>
                  </table>
                {:else}
                  <p class="t-secondary muted">No rule set has been saved yet.</p>
                {/if}
              </div>
            {/if}

            {#each s.blocks as b (b.id)}
              <div class="group" data-group={b.kind === 'group' ? b.id : undefined} data-part={b.kind === 'part' ? b.id : undefined} hidden={searching && !b.fields.some((f) => hit(f, s))}>
                <div class="g-head">
                  <h4 class="t-label g-title">{b.title}</h4>
                  {#if b.note}<p class="t-secondary muted">{b.note}</p>{/if}
                </div>
                {#each b.fields as f (f.key)}
                  {#if f.type === 'chat_list'}
                    <div class="cl" hidden={!hit(f, s)}>
                      {@render changedMark(f)}
                      <ChatsLists field={f} {values} updated={valuesQ.data.updated} onchanged={refresh} />
                    </div>
                  {:else}
                  <div class="row fx-row" data-field={f.key} data-changed-row={isChanged(f) ? 'true' : undefined} hidden={!hit(f, s)}>
                    <div class="text">
                      {#if f.type === 'number' || f.type === 'integer' || f.type === 'text' || f.type === 'json'}
                        <label class="t-body name" for={fid(f.key)}>{@render hl(f.label)}</label>
                      {:else}
                        <span class="t-body name" id={fid(`${f.key}-l`)}>{@render hl(f.label)}</span>
                      {/if}
                      {#if f.help}<p class="t-secondary muted help" id={fid(`${f.key}-h`)}>{@render hl(f.help)}</p>{/if}
                      <p class="t-caption muted meta-line">
                        <code class="key">{@render hl(f.key)}</code>
                        {#if valuesQ.data.updated[f.key]}<span>Changed {day(valuesQ.data.updated[f.key].at)}{valuesQ.data.updated[f.key].by ? ` by ${valuesQ.data.updated[f.key].by}` : ''}</span>{/if}
                      </p>
                      {@render changedMark(f)}
                    </div>
                    <div class="ctl">
                      {#if f.type === 'boolean'}
                        {#key toggleKeys[f.key] ?? 0}<Toggle label={f.label} hideLabel checked={Boolean(values[f.key])} onchange={(v) => switchTo(f, v)} />{/key}
                      {:else if f.type === 'choice'}
                        <select class="in sel" aria-labelledby={fid(`${f.key}-l`)} value={String(values[f.key] ?? '')} onchange={(e) => savePlain(f, e.currentTarget.value)}>
                          {#if values[f.key] === undefined || values[f.key] === null}<option value="">Not set</option>{/if}
                          {#each f.options ?? [] as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
                        </select>
                      {:else if f.type === 'mode_switch'}
                        <ModeSwitch {app} field={f} />
                      {:else}
                        <div class="field">
                          {#if f.type === 'json'}
                            <textarea id={fid(f.key)} class="in area t-data" rows="4" aria-describedby={f.help ? fid(`${f.key}-h`) : undefined}
                              value={plainText(f)} oninput={(e) => (drafts[f.key] = e.currentTarget.value)}></textarea>
                          {:else}
                            <input id={fid(f.key)} class="in t-data" class:short={f.type !== 'text'} inputmode={f.type === 'text' ? undefined : 'decimal'}
                              aria-describedby={f.help ? fid(`${f.key}-h`) : undefined}
                              placeholder={f.default !== undefined && f.default !== null ? `default ${String(f.default)}` : undefined}
                              value={plainText(f)} oninput={(e) => (drafts[f.key] = e.currentTarget.value)} onkeydown={(e) => { if (e.key === 'Enter' && plainDirty(f)) submitPlain(f); }} />
                            {#if f.unit}<span class="t-secondary unit">{f.unit}</span>{/if}
                          {/if}
                          {#if plainDirty(f)}<Button size="sm" pending={busy[f.key]} pendingLabel="Saving..." onclick={() => submitPlain(f)}>Save</Button>{/if}
                        </div>
                      {/if}
                      {#if errors[f.key]}<p class="t-caption err" role="alert">{errors[f.key]}</p>{/if}
                      {#if f.key === 'meme.chat_retention_days'}<ChatsRetentionNote saved={values[f.key]} draft={drafts[f.key]} />{/if}
                    </div>
                  </div>
                  {/if}
                {/each}
              </div>
            {/each}
            {#if extra && extraWords[s.id] !== undefined}
              <div class="extra" hidden={searching && !extraHit(s)}>{@render extra(s.id)}</div>
            {/if}
          </section>
        {/each}
      </div>
    </div>
  {/if}
</section>

{#if pending}
  <ConfirmDialog bind:open={dialogOpen} key="segment-raise" kind="RAISE A LIMIT" title={pending.title} body={pending.body} confirm={pending.confirm}
    backOut={pending.backOut} variant="neutral" pendingLabel="Saving..." onconfirm={() => pending!.run()} />
{/if}

{#if offField?.off_confirm}
  <ConfirmDialog bind:open={offOpen} key="segment-off" kind="TURN OFF A STOP RULE" title={offField.off_confirm.title} body={offField.off_confirm.body}
    confirm={offField.off_confirm.confirm ?? 'Turn it off'} backOut={offField.off_confirm.back_out ?? 'Keep it on'} variant="destructive-solid" pendingLabel="Saving..."
    onconfirm={confirmOff} />
{/if}

<style>
  .segment { display: grid; gap: var(--size-6); padding: var(--size-5); border-top: 4px solid var(--fg); background: var(--bg-subtle); border-radius: 0 0 var(--radius-md) var(--radius-md); min-width: 0; scroll-margin-top: var(--size-8); }
  .seg-head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-3); }
  .seg-title { margin: 0; }
  .lede { display: grid; min-width: 0; }

  /* Find: one box over every field's name, description and key; the count below says what it found. */
  .find { display: grid; gap: var(--size-1); min-width: 0; }
  .find-box { position: relative; display: flex; align-items: center; gap: var(--size-2); max-width: 560px; min-height: var(--size-10); padding: 0 var(--size-2) 0 var(--size-3); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg-muted); }
  .find-box:focus-within { border-color: var(--fg); color: var(--fg); }
  .find-box::after { content: ""; position: absolute; left: var(--size-3); right: var(--size-3); bottom: -1px; height: 2px; background: var(--fg); scale: 0 1; transform-origin: left; pointer-events: none; }
  .find-box:focus-within::after { scale: 1 1; }
  .find-in { flex: 1; min-width: 0; height: var(--size-10); border: 0; background: transparent; appearance: none; color: var(--fg); font: inherit; outline: none; }
  .find-in::-webkit-search-cancel-button { display: none; }
  /* The box carries the focus (its border turns ink and the rule draws in under it), so the field draws no ring of its own. */
  .find-in:focus-visible { outline: none; box-shadow: none; }
  .clear { display: inline-grid; place-items: center; width: var(--size-8); height: var(--size-8); border: 0; border-radius: var(--radius-pill); background: none; color: var(--fg-muted); cursor: pointer; }
  .clear:focus-visible { outline: 2px solid var(--ring); }
  @media (hover: hover) { .clear:hover { color: var(--fg); } }
  .found { margin: 0; }
  @media (width < 1024px) { .find-box, .find-in { min-height: var(--row-touch); height: auto; } }

  /* The desk: the index rail beside the sections; one column in the hand with the jump menu stuck under the bar. */
  .body { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-4); min-width: 0; }
  .body.desk { grid-template-columns: minmax(0, 248px) minmax(0, 1fr); gap: var(--size-8); align-items: start; }
  .body:not(.desk) :global([data-component="SegmentIndex"]) { margin-inline: calc(var(--size-5) * -1); padding-inline: var(--size-5); }
  .sections { display: grid; gap: var(--size-10); min-width: 0; }
  .none { display: grid; gap: var(--size-1); padding: var(--size-4) var(--size-5); border-left: 2px solid var(--fg); }
  .none p { margin: 0; }
  .link { padding: 0; border: 0; background: none; color: var(--fg); font: inherit; text-decoration: underline 1px; text-underline-offset: 3px; cursor: pointer; }

  .sec { display: grid; gap: var(--size-3); min-width: 0; scroll-margin-top: calc(var(--layout-topbar) + var(--size-16)); }
  .sec[hidden], .group[hidden], .row[hidden], .cell[hidden], .cl[hidden], .extra[hidden] { display: none; }
  .sec-head { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: var(--size-1) var(--size-3); align-items: baseline; padding-bottom: var(--size-2); border-bottom: 2px solid var(--fg); }
  .num { color: var(--fg-muted); font-variant-numeric: tabular-nums; }
  .sec-text { display: grid; gap: 2px; min-width: 0; }
  .sec-title, .sec-note { margin: 0; }
  .sec-meta { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--size-1) var(--size-3); margin: 0; color: var(--fg-muted); white-space: nowrap; font-variant-numeric: tabular-nums; }
  @media (width < 640px) { .sec-head { grid-template-columns: auto minmax(0, 1fr); } .sec-meta { grid-column: 2; justify-content: flex-start; } }
  .sec-chg { display: inline-flex; align-items: center; gap: 6px; color: var(--fg); font-weight: 500; }
  .dot { display: inline-block; flex: none; width: 8px; height: 8px; border-radius: var(--radius-pill); background: var(--fg); }

  .group { display: grid; gap: var(--size-2); min-width: 0; padding: var(--size-4); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--bg-app); }
  .g-head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: var(--size-1) var(--size-4); }
  .g-head p, .note, .help { margin: 0; }
  .g-title { margin: 0; }
  .sub { margin-top: var(--size-4); }
  .muted { color: var(--fg-muted); }
  .grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--size-3) var(--size-6); }
  @media (width < 1024px) { .grid { grid-template-columns: minmax(0, 1fr); } }
  .cell { display: grid; gap: 2px; min-width: 0; padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .row { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: var(--size-2) var(--size-6); padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); align-items: start; }
  @media (width < 1024px) { .row { grid-template-columns: minmax(0, 1fr); } }
  .text { display: grid; gap: 2px; min-width: 0; justify-items: start; }
  .text p { margin: 0; }
  .name { font-weight: 500; }
  .meta-line { display: flex; flex-wrap: wrap; gap: 0 var(--size-3); }
  .key { font-family: var(--font-mono); font-size: var(--text-micro); color: var(--fg-muted); overflow-wrap: anywhere; }
  .chg { display: inline-flex; align-items: center; gap: 6px; margin-top: 2px; padding: 1px var(--size-2) 1px 6px; border-radius: var(--radius-pill); background: var(--bg-element); color: var(--fg); font-weight: 500; max-width: 100%; }
  .chg .def { font-weight: 400; color: var(--fg-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ctl { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); min-width: 0; }
  .ctl p { margin: 0; }
  .field { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); min-width: 0; width: 100%; }
  .in { height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; min-width: 0; width: 100%; max-width: 420px; }
  .in.short { max-width: 140px; }
  .area { height: auto; padding: var(--size-2); resize: vertical; }
  .sel { cursor: pointer; max-width: 320px; }
  .in:focus-visible { outline: 2px solid var(--ring); outline-offset: 1px; }
  @media (width < 1024px) { .in:not(.area) { height: var(--row-touch); } }
  .unit { color: var(--fg-muted); }
  .save-row { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--size-3); padding-top: var(--size-3); }
  .save-row .in { max-width: 360px; }
  .history { width: 100%; border-collapse: collapse; }
  .history th, .history td { padding: var(--size-2) var(--size-3) var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); text-align: left; vertical-align: top; }
  .history th { color: var(--fg-muted); font-weight: 500; }
  .cl { display: grid; gap: var(--size-1); min-width: 0; }
  .err { margin: 0; width: 100%; color: var(--fg-danger); }

  /* Motion: sections rise as they are first seen (reveal); a changed mark and a search match each arrive with a short
     stroke; the find box's ink rule draws in on focus. Reduced motion: all still, all there from the first frame. */
  @media (prefers-reduced-motion: no-preference) {
    .find-box::after { transition: scale var(--motion-fill) var(--ease-studio); }
    .sec:global([data-reveal="in"]) .sec-head { animation: segsec-rule 520ms var(--ease-studio) backwards; animation-delay: calc(var(--i, 0) * 60ms); }
    .chg .dot, .sec-chg .dot { animation: segsec-dot 320ms var(--ease-spring) backwards; }
    .hit { animation: segsec-hit 300ms var(--ease-enter) backwards; }
  }
  @keyframes -global-segsec-rule { from { border-bottom-color: transparent; clip-path: inset(0 100% 0 0); } }
  @keyframes -global-segsec-dot { from { scale: 0; } }
  @keyframes -global-segsec-hit { from { background-size: 0 100%; } }
  .hit { background-repeat: no-repeat; background-size: 100% 100%; }
</style>
