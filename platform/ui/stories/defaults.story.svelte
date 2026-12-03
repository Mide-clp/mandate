<script lang="ts" module>
  export const meta = { title: 'Defaults', group: 'Foundations', note: 'the platform look with no brand: shell, form, table, dialog, empty state, sign-in' };
</script>
<script lang="ts">
  /* The default look, judged with no brand file: every value here comes from the platform tokens (neutral greys, the calm
     accent, radius.control and radius.card, shadow.card and shadow.dropdown, the sans UI, figure and label roles). The
     content is placeholder text only. */
  import {
    AppSwitcher, PlatformBell, Breadcrumbs, Button, Glyph, Screen, TileStrip, BlockHead, Sheet, StatusLozenge, Empty, Chip,
    TextField, ChoiceGroup, Checkbox, ConfirmDialog, WalletSignIn, SignInDialog, Tip, Menu, StageTabs, InfoTip, setHelp, type PlatformApps, type Status, type MenuEntry, type SheetColumn,
  } from '../src';
  import { SessionTerminal, type SessionLine } from '../src/charts';
  import type { SortState } from '../src/table';

  const apps: PlatformApps = {
    apps: [
      { id: 'research', name: 'Example app', line: 'a placeholder app', href: '#', state: 'running', reachable: true },
      { id: 'meme', name: 'Second app', line: 'another placeholder', href: '#', state: 'paper', reachable: true },
    ],
    services: [{ id: 'settings', name: 'Settings', href: '#' }],
    platform: { name: 'Platform', href: '#' },
    bell: { count: 2, by_app: { research: 2 } },
    kill: { stopped: false, since: null },
  };
  const nav = [
    { label: 'Overview', glyph: 'house', current: true },
    { label: 'Activity', glyph: 'activity' },
    { label: 'Reports', glyph: 'file-text' },
    { label: 'Archive', glyph: 'archive' },
    { label: 'Settings', glyph: 'sliders-horizontal' },
  ] as const;
  let tab = $state('overview');
  type Row = { id: string; name: string; owner: string; status: Status; word: string; amount: string; updated: string };
  const rows: Row[] = [
    { id: 'r1', name: 'Quarterly review', owner: '[Member name]', status: 'done', word: 'Approved', amount: '$12,480.00', updated: 'Today, 09:12' },
    { id: 'r2', name: 'Draft budget', owner: '[Member name]', status: 'waiting', word: 'Needs review', amount: '$3,215.50', updated: 'Yesterday' },
    { id: 'r3', name: 'Supplier renewal', owner: '[Member name]', status: 'running', word: 'In progress', amount: '$860.00', updated: 'Mon 2 Dec' },
    { id: 'r4', name: 'Expense report', owner: '[Member name]', status: 'failed', word: 'Rejected', amount: '$94.20', updated: 'Fri 29 Nov' },
  ];
  const cols: SheetColumn<Row>[] = [
    { key: 'name', label: 'Name', sortable: true, help: 'entries.name', helpForm: 'word' }, { key: 'owner', label: 'Owner' }, { key: 'status', label: 'Status', sortable: true, sortValue: (r) => r.word, help: 'entries.status' },
    { key: 'amount', label: 'Amount', align: 'right', figure: true, sortable: true, help: 'entries.amount', sortValue: (r) => Number(r.amount.replace(/[^0-9.]/g, '')) },
    { key: 'updated', label: 'Updated' },
  ];
  let sort = $state<SortState>(null);
  let termOpened = $state('');
  let hero = $state<HTMLElement | null>(null);
  // The app's copy file would hold these; the story stands in for it with placeholder sentences.
  setHelp({
    'entries.status': { text: 'Where this entry is in review. Only approved entries count toward the budget.', term: 'Review' },
    'entries.amount': { text: 'What this entry costs, in US dollars, before any refund.' },
    'section.steps': { text: 'Each step the assistant took for this report, newest last.' },
    'figure.budget': { text: 'Share of this month\'s budget already spent or promised.', term: 'Budget' },
    'entries.name': { text: 'The entry\'s title, as its owner wrote it.' },
    'figure.left': { text: 'What is left of this month\'s budget after every approved entry.' },
    'chart.legend': { text: 'Spent so far this month, by week.' },
  }, { onTerm: (slug) => (termOpened = slug) });

  let name = $state('Example workspace');
  let email = $state('');
  let period = $state('week');
  let notify = $state('important');
  let terms = $state(true);
  let confirm = $state(false);
  let refused = $state(false);
  let signin = $state(false);
  const wait = () => new Promise((r) => setTimeout(r, 500));
  const more: MenuEntry[] = [
    { heading: 'Learn' },
    { title: 'Guide', description: 'How the numbers are counted', href: '#story=defaults' },
    { title: 'Glossary', description: 'Every term in one place', href: '#story=defaults' },
    { separator: true },
    { title: 'Export', description: 'A file of this page', onselect: () => {} },
    { title: 'Archived reports', description: 'Nothing here yet', disabled: true },
  ];
  const views = [{ key: 'chart', name: 'Chart' }, { key: 'table', name: 'Table' }, { key: 'notes', name: 'Notes' }];
  let view = $state('chart');
  const steps: SessionLine[] = [
    { key: 's1', at: '2026-12-03T09:12:04Z', verb: 'Read', arg: 'the weekly summary', kind: 'start' },
    { key: 's2', at: '2026-12-03T09:12:09Z', verb: 'Compared', arg: 'last week', kind: 'tool' },
    { key: 's3', at: '2026-12-03T09:12:15Z', verb: 'Wrote', arg: 'a draft note', kind: 'tool' },
  ];
  let step = $state(2);
</script>

<div class="page">
  <section class="shell" aria-label="App shell">
    <nav class="side" aria-label="Main">
      <div class="brand"><AppSwitcher {apps} current="research" onkill={() => {}} /><span class="app">Example app</span></div>
      <ul class="nav">
        {#each nav as n (n.label)}
          <li><a href="#story=defaults" class="item" aria-current={'current' in n ? 'page' : undefined}><Glyph name={n.glyph} />{n.label}</a></li>
        {/each}
      </ul>
      <div class="side-foot"><span class="avatar" aria-hidden="true">EX</span><span class="who"><span class="t-body">[Member name]</span><span class="t-caption muted">member@example.com</span></span></div>
    </nav>
    <div class="content">
      <header class="top">
        <Breadcrumbs items={[{ label: 'Workspace', href: '#story=defaults' }, { label: 'Reports', href: '#story=defaults' }, { label: 'Weekly summary' }]} />
        <span class="sp"></span>
        <button type="button" class="search t-body"><Glyph name="search" /><span>Search</span><kbd>/</kbd></button>
        <PlatformBell bell={apps.bell} href="#story=defaults" />
        <Button variant="primary" glyph="plus">New report</Button>
      </header>
      <Screen id="defaults" title="Weekly summary" main={false} mastMeta={['Week 49', 'Updated 2 minutes ago']}
        tabs={{ pages: [{ id: 'overview', label: 'Overview' }, { id: 'activity', label: 'Activity', count: 12 }, { id: 'members', label: 'Members', count: 4 }], current: tab, onselect: (id) => (tab = id) }}>
        {#snippet header()}
          <TileStrip tiles={[
            { label: 'Revenue', value: '$48,210', sub: '+12.4% on last week', series: [3, 4, 4, 5, 4, 6, 7] },
            { label: 'Open items', value: 18, sub: '4 need review' },
            { label: 'Average time', value: '2.4 h', sub: 'from 3.1 h' },
            { label: 'Budget used', value: '62%', sub: 'of $80,000', meter: 0.62 },
          ]} />
        {/snippet}
        {#snippet list()}
          <BlockHead label="Recent entries" meta="4 of 18" />
          <div class="card table">
            <Sheet columns={cols} {rows} rowKey={(r) => r.id} bind:sort label="Recent entries">
              {#snippet cell(c, r)}
                {#if c.key === 'status'}<StatusLozenge status={r.status} word={r.word} />
                {:else if c.key === 'name'}<span class="strong">{r.name}</span>
                {:else}{r[c.key as keyof Row]}{/if}
              {/snippet}
            </Sheet>
          </div>
        {/snippet}
      </Screen>
    </div>
  </section>

  <div class="grid">
    <section class="card pad" aria-labelledby="d-form">
      <h2 class="t-heading" id="d-form">Workspace settings</h2>
      <p class="t-body muted lead">How this workspace looks to its members.</p>
      <div class="form">
        <TextField label="Workspace name" bind:value={name} hint="Shown in the sidebar and in emails." />
        <TextField label="Contact email" type="email" bind:value={email} placeholder="name@example.com" error={email && !email.includes('@') ? 'Enter an email address.' : undefined} />
        <ChoiceGroup label="Summary period" bind:value={period} options={[{ value: 'day', label: 'Day' }, { value: 'week', label: 'Week' }, { value: 'month', label: 'Month' }]} />
        <ChoiceGroup label="Notifications" variant="radio" bind:value={notify} options={[
          { value: 'all', label: 'Everything', hint: 'Every change, as it happens.' },
          { value: 'important', label: 'Important only', hint: 'Approvals, rejections and mentions.' },
          { value: 'none', label: 'Nothing' },
        ]} />
        <Checkbox label="Send a weekly summary" bind:checked={terms} hint="Every Monday morning." />
      </div>
      <div class="actions">
        <Button variant="ghost">Cancel</Button>
        <Button>Save draft</Button>
        <Button variant="primary">Save changes</Button>
      </div>
    </section>

    <div class="col">
      <section class="card pad" aria-labelledby="d-dialog">
        <h2 class="t-heading" id="d-dialog">Dialog</h2>
        <div class="dialog-preview" aria-hidden="true">
          <p class="t-label kind">Delete report</p>
          <p class="t-heading">Delete the weekly summary?</p>
          <p class="t-body muted">It leaves every member's list. Comments on it are deleted too.</p>
          <dl class="rows"><div class="r"><dt class="t-label">Entries</dt><dd class="t-data">18</dd></div><div class="r"><dt class="t-label">Last edited</dt><dd class="t-data">Today, 09:12</dd></div></dl>
          <div class="buttons"><Button tabindex={-1}>Cancel</Button><Button tabindex={-1} variant="destructive-solid">Delete report</Button></div>
        </div>
        <div class="actions start"><Button onclick={() => (confirm = true)}>Open the dialog</Button><Button onclick={() => (refused = true)}>Try a refused action</Button></div>
      </section>
      <section class="card pad" aria-labelledby="d-empty">
        <h2 class="t-heading" id="d-empty">Empty state</h2>
        <div class="well">
          <Empty type="first-use" screen="defaults" heading="No reports yet" line="Reports you create show here, newest first." link={{ label: 'Create a report', href: '#story=defaults' }} />
        </div>
        <div class="chips"><Chip tone="live" dot>Live</Chip><Chip tone="ok">Synced</Chip><Chip tone="warn">Stale</Chip><Chip tone="danger">Offline</Chip><Chip>Draft</Chip>
          <Tip text="Hover tips are a light card with a soft shadow" keys="mod+k">{#snippet trigger(p)}<button {...p} type="button" class="tipme t-body">Hover for a tip</button>{/snippet}</Tip>
        </div>
      </section>
    </div>

    <div class="col">
      <WalletSignIn title="Sign in" why="Connect your wallet and sign one message. Nothing is sent from the wallet but the signature."
        connect={async () => { await wait(); return 'ExAmPLe1111111111111111111111111111111111'; }} fetchNonce={async () => { await wait(); return { message: 'Sign in to the example app' }; }}
        signMessage={async () => { await wait(); return 'signature'; }} verify={async () => { await wait(); }} />
      <section class="card pad" aria-labelledby="d-token">
        <h2 class="t-heading" id="d-token">Token sign-in</h2>
        <p class="t-body muted">The console sign-in dialog, with its picture.</p>
        <div class="actions start"><Button variant="primary" onclick={() => (signin = true)}>Sign in</Button></div>
      </section>
    </div>
  </div>

  <section class="card pad" aria-labelledby="d-more">
    <h2 class="t-heading" id="d-more">Menus, tabs and steps<InfoTip label="Menus, tabs and steps" helpKey="section.steps" /></h2>
    <p class="t-body muted lead"><InfoTip label="Budget used" helpKey="figure.budget">Budget used</InfoTip> is 62% this month. <StatusLozenge status="waiting" word="Needs review" /><InfoTip label="Needs review" helpKey="entries.status" /></p>
    <div class="row hero-row">
      <div class="stack"><span class="hero-figure num" bind:this={hero} data-hero>$30,400 left</span><span class="muted">Spent by week<InfoTip label="Spent by week" helpKey="chart.legend" protect={hero} /></span></div>
      <span class="muted" data-row-status>Row status: <InfoTip label="In review" helpKey="entries.status" tabbable={false}>In review</InfoTip></span>
      <span class="muted">Closes on scroll<InfoTip label="Left this month" helpKey="figure.left" closeOnScroll /></span>
      <span class="muted" data-term-opened>{termOpened ? `Opened in place: ${termOpened}` : ''}</span>
    </div>
    <div class="row">
      <Menu label="More" items={more} />
      <Menu label="Report actions" align="end" items={[{ title: 'Rename' }, { title: 'Duplicate' }, { separator: true }, { title: 'Delete report', danger: true }]} />
      <span class="sp"></span>
      <Button size="sm">Neutral</Button>
      <Button size="sm" variant="primary">Primary</Button>
      <Button size="sm" variant="accent">Accent</Button>
    </div>
    <div class="row"><StageTabs look="segmented" items={views} selected={view} label="View (segmented)" onselect={(k) => (view = k)} /></div>
    <div class="row"><StageTabs look="underline" items={views} selected={view} label="View (underline)" onselect={(k) => (view = k)} /></div>
    <SessionTerminal lines={steps} bind:current={step} live label="Steps (rows)" />
  </section>
</div>

<ConfirmDialog bind:open={refused} key="defaults-refused" kind="Pause" title="Pause this workspace?" body="Members can read it but not change it until you resume."
  confirm="Pause workspace" variant="primary" pendingLabel="Pausing..." onconfirm={async () => { await wait(); throw new Error('Sign in first.'); }} />
<ConfirmDialog bind:open={confirm} key="defaults-delete" kind="Delete report" title="Delete the weekly summary?" body="It leaves every member's list. Comments on it are deleted too."
  rows={[{ label: 'Entries', value: '18' }, { label: 'Last edited', value: 'Today, 09:12' }]} confirm="Delete report" pendingLabel="Deleting..." onconfirm={wait} />
<SignInDialog open={signin} signIn={() => wait()} onclose={() => (signin = false)} />

<style>
  .page { display: grid; gap: var(--size-6); }
  .shell { display: grid; grid-template-columns: 232px minmax(0, 1fr); min-height: 560px; border: 1px solid var(--border-subtle); border-radius: var(--radius-card); background: var(--bg-muted); box-shadow: var(--shadow-card); overflow: hidden; }
  .side { display: flex; flex-direction: column; gap: var(--size-4); padding: var(--size-3); }
  .brand { display: flex; align-items: center; gap: var(--size-2); padding: var(--size-1); }
  .app { font-weight: 600; }
  .nav { display: grid; gap: 2px; margin: 0; padding: 0; list-style: none; }
  .item { display: flex; align-items: center; gap: var(--size-2); height: var(--row-nav); padding: 0 10px; border-radius: var(--radius-control); color: var(--fg-muted); font-weight: 500; }
  @media (hover: hover) { .item:hover { color: var(--fg); background: var(--bg-element); } }
  .item[aria-current="page"] { color: var(--fg); background: var(--bg-surface); box-shadow: var(--shadow-xs), inset 0 0 0 1px var(--border-subtle); }
  .side-foot { margin-top: auto; display: flex; align-items: center; gap: var(--size-2); padding: var(--size-2); border-top: 1px solid var(--border-subtle); }
  .avatar { display: grid; place-items: center; width: 32px; height: 32px; border-radius: var(--radius-pill); background: var(--bg-element); color: var(--fg-muted); font-size: var(--text-label); font-weight: 600; }
  .who { display: grid; min-width: 0; }
  .content { display: grid; grid-template-rows: auto 1fr; min-width: 0; margin: var(--size-2) var(--size-2) var(--size-2) 0; border: 1px solid var(--border-subtle); border-radius: var(--radius-card); background: var(--bg-surface); box-shadow: var(--shadow-card); }
  .top { display: flex; align-items: center; gap: var(--size-2); height: 56px; padding: 0 var(--size-6); border-bottom: 1px solid var(--border-subtle); }
  .sp { flex: 1; }
  .search { display: inline-flex; align-items: center; gap: var(--size-2); width: 220px; height: var(--control-md); padding: 0 6px 0 10px; border-radius: var(--radius-control); background: var(--bg-element); color: var(--fg-muted); cursor: pointer; }
  .search span { flex: 1; text-align: left; }
  .search kbd { background: var(--bg-surface); }
  .card { border: 1px solid var(--card-border); border-radius: var(--radius-card); background: var(--card-bg); box-shadow: var(--shadow-card); }
  .table { overflow: hidden; margin-top: var(--size-3); }
  .table :global(th:first-child), .table :global(td:first-child) { padding-left: var(--size-4); }
  .table :global(th) { border-top: 0; }
  .strong { font-weight: 500; }
  .pad { padding: var(--size-5); display: grid; gap: var(--size-3); align-content: start; }
  .pad h2 { margin: 0; }
  .lead { margin: -8px 0 0; }
  .muted { color: var(--fg-muted); }
  .grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-4); align-items: start; }
  .col { display: grid; gap: var(--size-4); }
  .col > :global([data-component="WalletSignIn"]) { max-width: none; }
  .form { display: grid; gap: var(--size-5); }
  .actions { display: flex; justify-content: flex-end; gap: var(--size-2); padding-top: var(--size-4); border-top: 1px solid var(--border-subtle); }
  .actions.start { justify-content: flex-start; padding-top: 0; border-top: 0; }
  .dialog-preview { display: grid; gap: var(--size-2); padding: var(--size-5); border: 1px solid var(--border-subtle); border-radius: var(--radius-card); background: var(--bg-popover); box-shadow: var(--shadow-dialog); }
  .dialog-preview p { margin: 0; }
  .kind { color: var(--fg-danger); }
  .rows { display: grid; margin: var(--size-1) 0 0; padding: var(--size-1) var(--size-3); border-radius: var(--radius-control); background: var(--bg-muted); }
  .r { display: flex; justify-content: space-between; align-items: center; min-height: var(--row-data); }
  .r + .r { border-top: 1px solid var(--border-subtle); }
  .r dt { color: var(--fg-muted); }
  .buttons { display: flex; justify-content: flex-end; gap: var(--size-2); margin-top: var(--size-3); }
  .well { padding: 0 var(--size-4); border-radius: var(--radius-control); background: var(--bg-muted); }
  .chips { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); }
  .hero-figure { font-size: 32px; line-height: 40px; font-weight: 600; }
  .hero-row { align-items: end; }
  .stack { display: grid; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); }
  .tipme { margin-left: auto; color: var(--fg-muted); text-decoration: underline; text-decoration-style: dotted; text-underline-offset: 3px; cursor: help; }
  @media (width < 1280px) { .grid { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); } }
  @media (width < 1024px) { .shell { grid-template-columns: minmax(0, 1fr); } .side { display: none; } .content { margin: 0; border: 0; border-radius: 0; } .grid { grid-template-columns: minmax(0, 1fr); } .search { display: none; } .top { padding: 0 var(--size-4); } }
</style>
