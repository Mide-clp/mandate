<!--
  CommandBar (headers skill): Bits UI Command inside a Dialog, label "Console commands", 560 wide at 12vh, opens at
  0 ms and fades out over motion.exit. Groups in order: Go to (every screen in the registry with a Go to value, its
  section named before it: "Research / New finds"), On a page (the in-page views from lib/nav/views.ts: "Money /
  Spend by day", which land on that heading), Search results (async over GET /api/search, 150 ms debounce, min 2
  chars, 8 hits, named with the screen labels: Asset, Deep dive, AI session, New find; navigates to the hit's href),
  Actions. The root does not filter (shouldFilter false, as the async group needs); Go to, On a page and Actions are
  matched here, every query token against the start of a word in the label or keywords; views show only once you
  type. Every item value is unique (go:home, view:money:day-h, subject:<id>, action:theme); labels are never values.
  The shortcut prints beside each Go to item. The chosen item flashes the accent once, then the bar closes.
  Props: open (bindable), actions (the Actions group, from the layout), ongo (navigate), onshortcuts, ontogglesidebar, rail.
-->
<script lang="ts">
  import { Command, Dialog } from 'bits-ui';
  import { createQuery } from '@tanstack/svelte-query';
  import { Debounced } from 'runed';
  import { navTree, screenById, lineage, screens } from '#lib/nav/screens';
  import { views } from '#lib/nav/views';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';
  import { keys } from '#lib/query/keys';
  import { search, type SearchHit } from '#lib/api';
  import Kbd from '#lib/components/Kbd.svelte';
  import { Spinner } from '#lib/components/ui/spinner';

  export type CommandAction = { label: string; value: string; keywords?: string[]; run: () => void };
  let { open = $bindable(false), actions, ongo, onshortcuts, ontogglesidebar, rail }:
    { open?: boolean; actions: CommandAction[]; ongo: (path: string) => void; onshortcuts: () => void; ontogglesidebar: () => void; rail: boolean } = $props();

  let q = $state('');
  let chosen = $state<string | null>(null);
  const debounced = new Debounced(() => q, 150);
  const hits = createQuery(() => ({
    queryKey: keys.search.q(debounced.current),
    queryFn: () => search(debounced.current),
    enabled: open && debounced.current.trim().length >= 2,
    retry: false,
    staleTime: 30_000,
  }));
  const searching = $derived(q.trim().length >= 2 && (hits.isFetching || debounced.current !== q));
  const subjectHits = $derived<SearchHit[]>(q.trim().length >= 2 && debounced.current.trim().length >= 2 ? (hits.data?.hits ?? []).slice(0, 8) : []);
  const words = (s: string) => s.toLowerCase().split(/[\s·]+/).filter(Boolean);
  const matches = (label: string, kw: string[] = []) => {
    const tokens = words(q);
    if (!tokens.length) return true;
    const hay = [label, ...kw].flatMap(words);
    return tokens.every((t) => hay.some((w) => w.startsWith(t)));
  };
  /** Each hit is named by the screen it opens (screens.ts labels), never the core's table names. */
  const KIND_SCREEN: Record<string, string> = { subject: 'subject', bundle: 'bundle', run: 'run', candidate: 'candidates' };
  const kindLabel = (k: string) => (k === 'candidate' ? 'Idea' : (screenById(KIND_SCREEN[k])?.label ?? k));
  const labelFor = (h: SearchHit) => h.kind === 'subject' ? `${h.label} · ${h.status} · ${h.detail}`
    : h.kind === 'bundle' ? `${kindLabel('bundle')} ${h.label} · ${h.subject} · ${h.status}`
    : h.kind === 'run' ? `${kindLabel('run')} ${h.label} · ${h.detail} · ${h.status}` : `${kindLabel('candidate')} ${h.subject} · ${h.status}`;

  $effect(() => { if (!open) { q = ''; chosen = null; return; } return shortcuts.block(); });

  /** Runs at once: the chosen item keeps its accent flash while the bar fades out, so the flash never delays the
   * action (component-interaction-catalogue: data and navigation never wait for motion). */
  function choose(value: string, run: () => void) {
    chosen = value;
    open = false;
    run();
  }
  /** "Research / New finds" for a page inside a section; a section's own page keeps its plain name. */
  const trailOf = (id: string) => lineage(id).map((x, i, all) => (i === all.length - 1 && i > 0 ? (x.navLabel ?? x.label) : x.label));
  // Sidebar order: each section, then its pages. With nothing typed only the sections show; typing reaches every page.
  // The platform's pages (D37) follow, under "Platform": they are not research sections but the bar reaches them.
  const go = [...navTree().flatMap(({ screen, children }) => [screen, ...children]).filter((s) => s.value).map((s) => ({ ...s, trail: trailOf(s.id) })),
    ...screens.filter((s) => s.platform && s.value).map((s) => ({ ...s, trail: s.id === 'platform' ? ['Platform'] : ['Platform', s.label] }))];
  const goItems = $derived(go.filter((s) => (q.trim() ? matches(s.trail.join(' '), s.keywords) : s.nav)));
  const viewItems = $derived(q.trim() ? views.filter((v) => !screenById(v.screen)?.path.includes('[')).map((v) => ({ ...v, value: `view:${v.screen}:${v.anchor}`, trail: [screenById(v.screen)?.label ?? v.screen, v.label], path: `${screenById(v.screen)?.path ?? '/'}#${v.anchor}` })).filter((v) => matches(v.trail.join(' '), v.keywords)) : []);
  const shortcutsItem = $derived(matches('Keyboard shortcuts', ['keys', 'help']));
  const sidebarItem = $derived(matches(rail ? 'Expand sidebar' : 'Collapse sidebar', ['sidebar']));
  const actionItems = $derived(actions.filter((a) => matches(a.label, a.keywords)));
  const none = $derived(!searching && !goItems.length && !viewItems.length && !shortcutsItem && !sidebarItem && !actionItems.length && !subjectHits.length);
</script>

<Dialog.Root bind:open>
  <Dialog.Portal>
    <Dialog.Overlay class="cmd-scrim" />
    <Dialog.Content class="cmd" data-motion="exit" aria-label="Console commands">
      <Dialog.Title class="sr-only">Console commands</Dialog.Title>
      <Command.Root label="Console commands" loop vimBindings shouldFilter={false}>
        <Command.Input class="cmd-input t-body" placeholder="Search assets and pages, or type an action" bind:value={q} data-command-input />
        <Command.List class="cmd-list" tabindex={0}>
          <Command.Viewport>
            {#if searching && !subjectHits.length}<div class="cmd-empty t-secondary" role="status"><Spinner aria-label="Searching" /> Searching assets and research</div>{/if}
            {#if none}<div class="cmd-empty t-secondary" role="status">No matches for "{q}"</div>{/if}
            {#if goItems.length || shortcutsItem || sidebarItem}
            <Command.Group value="go">
              <Command.GroupHeading class="cmd-heading t-label">Go to</Command.GroupHeading>
              <Command.GroupItems>
                {#each goItems as s (s.id)}
                  <Command.Item class="cmd-item t-body" value={s.value ?? `go:${s.id}`} keywords={[...s.trail, ...(s.keywords ?? [])]} data-chosen={chosen === s.value ? 'true' : undefined} data-path={s.path} onSelect={() => choose(s.value ?? s.id, () => ongo(s.path))}>
                    <span class="lbl">{#each s.trail as t, i (i)}{#if i < s.trail.length - 1}<span class="sec">{t}</span><span class="sep" aria-hidden="true">/</span>{:else}{t}{/if}{/each}</span>{#if s.chord && shortcuts.enabled}<Kbd keys={`g ${s.chord.toLowerCase()}`} />{/if}
                  </Command.Item>
                {/each}
                {#if shortcutsItem}
                <Command.Item class="cmd-item t-body" value="go:shortcuts" keywords={['Keyboard shortcuts', 'keys', 'help']} data-chosen={chosen === 'go:shortcuts' ? 'true' : undefined} onSelect={() => choose('go:shortcuts', onshortcuts)}>
                  <span class="lbl">Keyboard shortcuts</span>{#if shortcuts.enabled}<Kbd keys="?" />{/if}
                </Command.Item>
                {/if}
                {#if sidebarItem}
                <Command.Item class="cmd-item t-body" value="go:sidebar" keywords={[rail ? 'Expand sidebar' : 'Collapse sidebar', 'sidebar']} data-chosen={chosen === 'go:sidebar' ? 'true' : undefined} onSelect={() => choose('go:sidebar', ontogglesidebar)}>
                  <span class="lbl">{rail ? 'Expand sidebar' : 'Collapse sidebar'}</span><Kbd keys="mod+b" />
                </Command.Item>
                {/if}
              </Command.GroupItems>
            </Command.Group>
            {/if}
            {#if viewItems.length}
            <Command.Group value="views">
              <Command.GroupHeading class="cmd-heading t-label">On a page</Command.GroupHeading>
              <Command.GroupItems>
                {#each viewItems as v (v.value)}
                  <Command.Item class="cmd-item t-body" value={v.value} keywords={[...v.trail, ...(v.keywords ?? [])]} data-chosen={chosen === v.value ? 'true' : undefined} data-path={v.path} onSelect={() => choose(v.value, () => ongo(v.path))}>
                    <span class="lbl"><span class="sec">{v.trail[0]}</span><span class="sep" aria-hidden="true">/</span>{v.trail[1]}</span>
                  </Command.Item>
                {/each}
              </Command.GroupItems>
            </Command.Group>
            {/if}
            {#if subjectHits.length}
              <Command.Group value="subjects">
                <Command.GroupHeading class="cmd-heading t-label">Search results</Command.GroupHeading>
                <Command.GroupItems>
                  {#each subjectHits as h (`${h.kind}:${h.id}`)}
                    <Command.Item class="cmd-item t-body" value={`${h.kind}:${h.id}`} data-path={h.href} data-chosen={chosen === `${h.kind}:${h.id}` ? 'true' : undefined} onSelect={() => choose(`${h.kind}:${h.id}`, () => ongo(h.href))}>
                      <span class="lbl">{labelFor(h)}</span>
                    </Command.Item>
                  {/each}
                </Command.GroupItems>
              </Command.Group>
            {/if}
            {#if actionItems.length}
            <Command.Group value="actions">
              <Command.GroupHeading class="cmd-heading t-label">Actions</Command.GroupHeading>
              <Command.GroupItems>
                {#each actionItems as a (a.value)}
                  <Command.Item class="cmd-item t-body" value={a.value} keywords={[a.label, ...(a.keywords ?? [])]} data-chosen={chosen === a.value ? 'true' : undefined} onSelect={() => choose(a.value, a.run)}>
                    <span class="lbl">{a.label}</span>
                  </Command.Item>
                {/each}
              </Command.GroupItems>
            </Command.Group>
            {/if}
          </Command.Viewport>
        </Command.List>
      </Command.Root>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  :global(.cmd-scrim) { position: fixed; inset: 0; z-index: var(--z-popover); }
  :global(.cmd) { position: fixed; z-index: var(--z-popover); left: 50%; top: 12vh; transform: translateX(-50%); width: min(560px, calc(100vw - 2 * var(--size-4))); border-radius: var(--radius-lg); border: 1px solid var(--border-subtle); background: var(--bg-popover); box-shadow: var(--shadow-ambient); overflow: hidden; transition: opacity var(--motion-exit) var(--ease-exit); }
  :global(.cmd-input) { width: 100%; height: var(--size-12); padding: 0 var(--size-4); border-bottom: 1px solid var(--border-subtle); outline: none; }
  :global(.cmd-input::placeholder) { color: var(--fg-muted); }
  :global(.cmd-list) { max-height: 272px; overflow-y: auto; padding-bottom: var(--size-1); }
  :global(.cmd-heading) { position: sticky; top: 0; height: var(--size-6); padding: var(--size-1) var(--size-4); color: var(--fg-muted); background: var(--bg-popover); }
  :global(.cmd-item) { position: relative; display: flex; align-items: center; justify-content: space-between; gap: var(--size-3); height: var(--row-nav); padding: 0 var(--size-4); cursor: pointer; }
  :global(.cmd-item[data-selected]) { background: var(--bg-element-hover); }
  :global(.cmd-item[data-chosen="true"]) { background: var(--solid); color: var(--solid-contrast); animation: dim-in var(--motion-base) var(--ease-enter) both; }
  :global(.cmd-item .lbl) { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  :global(.cmd-item .sec) { color: var(--fg-muted); }
  :global(.cmd-item .sep) { margin: 0 var(--size-2); color: var(--fg-muted); }
  :global(.cmd-item[data-chosen="true"] .sec), :global(.cmd-item[data-chosen="true"] .sep) { color: inherit; }
  :global(.cmd-empty) { display: flex; align-items: center; gap: var(--size-2); padding: var(--size-3) var(--size-4); color: var(--fg-muted); }
</style>
