<script lang="ts" module>
  export const meta = { title: 'Defaults', group: 'Foundations', note: 'the platform look with no brand: table, tips, menus, dialogs' };
</script>
<script lang="ts">
  /* The default look, with no brand file. Each value here comes from the platform tokens: neutral greys, the calm
     accent, radius.control and radius.card, shadow.card and shadow.dropdown, and the sans UI, figure and label roles.
     The content is placeholder text only. */
  import {
    Button, Sheet, StatusLozenge, Chip, ConfirmDialog, Tip, Menu, InfoTip, setHelp, type Status, type MenuEntry, type SheetColumn,
  } from '../src';
  import type { SortState } from '../src/table';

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
  // The copy file of an app holds these. The story uses placeholder sentences in its place.
  setHelp({
    'entries.status': { text: 'Where this entry is in review. Only approved entries count toward the budget.', term: 'Review' },
    'entries.amount': { text: 'What this entry costs, in US dollars, before any refund.' },
    'section.steps': { text: 'The menus and tips of a page, with no brand.' },
    'figure.budget': { text: 'Share of this month\'s budget already spent or promised.', term: 'Budget' },
    'entries.name': { text: 'The entry\'s title, as its owner wrote it.' },
    'figure.left': { text: 'What is left of this month\'s budget after every approved entry.' },
    'chart.legend': { text: 'Spent so far this month, by week.' },
  }, { onTerm: (slug) => (termOpened = slug) });

  let confirm = $state(false);
  let refused = $state(false);
  const wait = () => new Promise((r) => setTimeout(r, 500));
  const more: MenuEntry[] = [
    { heading: 'Learn' },
    { title: 'Guide', description: 'How the numbers are counted', href: '#story=defaults' },
    { title: 'Glossary', description: 'Every term in one place', href: '#story=defaults' },
    { separator: true },
    { title: 'Export', description: 'A file of this page', onselect: () => {} },
    { title: 'Archived reports', description: 'Nothing here yet', disabled: true },
  ];
</script>

<div class="page">
  <section class="card pad" aria-labelledby="d-table">
    <h2 class="t-heading" id="d-table">Recent entries</h2>
    <div class="table">
      <Sheet columns={cols} {rows} rowKey={(r) => r.id} bind:sort label="Recent entries">
        {#snippet cell(c, r)}
          {#if c.key === 'status'}<StatusLozenge status={r.status} word={r.word} />
          {:else if c.key === 'name'}<span class="strong">{r.name}</span>
          {:else}{r[c.key as keyof Row]}{/if}
        {/snippet}
      </Sheet>
    </div>
  </section>

  <div class="grid">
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
      <section class="card pad" aria-labelledby="d-chips">
        <h2 class="t-heading" id="d-chips">Chips and tips</h2>
        <div class="chips"><Chip tone="live" dot>Live</Chip><Chip tone="ok">Synced</Chip><Chip tone="warn">Stale</Chip><Chip tone="danger">Offline</Chip><Chip>Draft</Chip>
          <Tip text="Hover tips are a light card with a soft shadow" keys="mod+k">{#snippet trigger(p)}<button {...p} type="button" class="tipme t-body">Hover for a tip</button>{/snippet}</Tip>
        </div>
      </section>
    </div>

  </div>

  <section class="card pad" aria-labelledby="d-more">
    <h2 class="t-heading" id="d-more">Menus and tips<InfoTip label="Menus and tips" helpKey="section.steps" /></h2>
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
  </section>
</div>

<ConfirmDialog bind:open={refused} key="defaults-refused" kind="Pause" title="Pause this workspace?" body="Members can read it but not change it until you resume."
  confirm="Pause workspace" variant="primary" pendingLabel="Pausing..." onconfirm={async () => { await wait(); throw new Error('Sign in first.'); }} />
<ConfirmDialog bind:open={confirm} key="defaults-delete" kind="Delete report" title="Delete the weekly summary?" body="It leaves every member's list. Comments on it are deleted too."
  rows={[{ label: 'Entries', value: '18' }, { label: 'Last edited', value: 'Today, 09:12' }]} confirm="Delete report" pendingLabel="Deleting..." onconfirm={wait} />

<style>
  .page { display: grid; gap: var(--size-6); }
  .card { border: 1px solid var(--card-border); border-radius: var(--radius-card); background: var(--card-bg); box-shadow: var(--shadow-card); }
  .table { overflow: hidden; margin-top: var(--size-3); }
  .table :global(th:first-child), .table :global(td:first-child) { padding-left: var(--size-4); }
  .table :global(th) { border-top: 0; }
  .strong { font-weight: 500; }
  .pad { padding: var(--size-5); display: grid; gap: var(--size-3); align-content: start; }
  .pad h2 { margin: 0; }
  .lead { margin: -8px 0 0; }
  .muted { color: var(--fg-muted); }
  .grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--size-4); align-items: start; }
  .col { display: grid; gap: var(--size-4); }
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
  .chips { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); }
  .hero-figure { font-size: 32px; line-height: 40px; font-weight: 600; }
  .hero-row { align-items: end; }
  .stack { display: grid; }
  .sp { flex: 1; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); }
  .tipme { margin-left: auto; color: var(--fg-muted); text-decoration: underline; text-decoration-style: dotted; text-underline-offset: 3px; cursor: help; }
  @media (width < 1024px) { .grid { grid-template-columns: minmax(0, 1fr); } }
</style>
