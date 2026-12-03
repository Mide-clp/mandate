<script lang="ts" module>
  export const meta = { title: 'Guide parts and PlateStepper', group: 'Guide', note: '@platform/ui/guide, every word passed in' };
</script>
<script lang="ts">
  import { CoinGeckoAttribution, motion } from '../src';
  import { GuideBody, PlateStepper, Feature, Tour, Glossary, Keys, LiveFigures, fill, type GuidePart, type Plate, type GuideFeature, type TourPage, type GuideTerm } from '../src/guide';

  // A fictional app, "Example Desk": one request traced from arrival to answer.
  const plates: Plate[] = [
    { id: 'sheet', title: 'The sheet', note: 'An empty drawing sheet: border, grid, title block and the datum line everything is built on.' },
    { id: 'source', title: 'A data source', note: 'Where each request comes from. It is read on a schedule, never pushed.' },
    { id: 'store', title: 'The store', note: 'Every request is written down once, with the time it arrived.' },
    { id: 'check', title: 'The check', note: 'Each request is checked against the rules you wrote. A failed check stops it here.' },
    { id: 'life', title: 'One request, start to end', note: 'Arrived, stored, checked, answered: each station is caused by the part above it.' },
  ];
  let at = $state(0);

  const figures = { cap: '$4.00 a day', every: 'every 10 minutes' };
  const fallback = { cap: 'the cap you set in Settings', every: 'on its own schedule' };
  const features: GuideFeature[] = [
    { id: 'switch', kicker: 'Controls', title: 'A switch for every step', line: 'Each step has its own switch, and the whole app stops within {cap}.',
      body: ['Pausing a step stops new work there; anything already running finishes.'], points: [{ label: 'Pause', text: 'Stops new work.' }, { label: 'Stop', text: 'Cancels what is running.' }],
      where: [{ label: 'Controls', href: '#story=guide' }], words: [{ slug: 'check', label: 'Check' }] },
    { id: 'schedule', kicker: 'Sources', title: 'Read on a schedule', line: 'The source is read {every}.', where: [], words: [] },
  ];
  const pages: TourPage[] = [
    { id: 'home', name: 'Home', line: 'What needs you today.', shows: 'The requests waiting on a decision.', todo: ['Answer or pass each request.'], words: ['check'], href: '#story=guide', chord: 'g h' },
    { id: 'rules', name: 'Rules', line: 'The rules each request is checked against.', shows: 'Every rule, its state and its last check.', todo: ['Write a rule.', 'Pause one.'], href: '#story=guide' },
    { id: 'request', name: 'Request', line: 'One request in full.', detail: true, href: '#story=guide' },
  ];
  const terms: GuideTerm[] = [
    { term: 'Check', def: 'A rule applied to one request; it passes or it stops the request.', group: 'work', where: [{ label: 'Rules', href: '#story=guide' }] },
    { term: 'Store', def: 'Where every request is written down once.', also: ['Ledger'], group: 'work' },
    { term: 'Pause', def: 'Stops new work on one step; work already running finishes.', group: 'control' },
    { term: 'Stop', def: 'Cancels what is running, everywhere.', group: 'control' },
  ];
  const groups = [{ id: 'work', label: 'The work', line: 'What the app does with a request.' }, { id: 'control', label: 'Your controls', line: 'What you can switch.' }];
  let q = $state('');
  let view = $state<'topic' | 'az'>('topic');
  const keyRows = [
    { group: 'Move', label: 'Next plate', keys: ['ArrowRight'] }, { group: 'Move', label: 'Previous plate', keys: ['ArrowLeft'] },
    { group: 'Anywhere', label: 'Search', keys: ['/', 'mod+k'] }, { group: 'Anywhere', label: 'Go home', keys: ['g h'] },
  ];

  const parts: GuidePart[] = [
    { n: '01', id: 'built', title: 'How it is built', line: 'The app drawn from an empty sheet, one part at a time.', body: built },
    { n: '02', id: 'in-charge', title: 'You stay in charge', line: 'What the app never does without you.', body: charge },
    { n: '03', id: 'tour', title: 'A tour of the pages', line: 'Every screen and its one job.', body: tour },
    { n: '04', id: 'words', title: 'Words you will see', line: 'Every term the app shows, in plain words.', body: words },
    { n: '05', id: 'data', title: 'Where the data comes from', line: 'Prices are read from a public market data service.', body: data },
    { n: '06', id: 'keys', title: 'Keys', line: 'The keyboard shortcuts.', body: keys },
  ];
</script>

{#snippet drawing(p: Plate, i: number)}
  <svg class="plate" viewBox="0 0 480 240" aria-hidden="true" focusable="false" data-i={i}>
    <rect x="8" y="8" width="464" height="224" class="rule" />
    {#each [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11] as g (g)}<line x1={g * 40} y1="8" x2={g * 40} y2="232" class="grid" />{/each}
    <line x1="8" y1="180" x2="472" y2="180" class="datum" />
    <rect x="352" y="196" width="112" height="28" class="rule" /><text x="360" y="214">EXAMPLE DESK</text>
    {#if i >= 1}<rect x="40" y="100" width="80" height="48" class="part" /><text x="50" y="128">SOURCE</text>{/if}
    {#if i >= 2}<line x1="120" y1="124" x2="200" y2="124" class="link" /><rect x="200" y="100" width="80" height="48" class="part" /><text x="214" y="128">STORE</text>{/if}
    {#if i >= 3}<line x1="280" y1="124" x2="360" y2="124" class="link" /><rect x="360" y="100" width="80" height="48" class="part" /><text x="374" y="128">CHECK</text>{/if}
    {#if i >= 4}{#each [80, 240, 400] as x (x)}<circle cx={x} cy="60" r="6" class="station" />{/each}<line x1="80" y1="60" x2="400" y2="60" class="link" /><text x="60" y="44">ARRIVED</text><text x="222" y="44">STORED</text><text x="380" y="44">CHECKED</text>{/if}
    <text x="16" y="28">PLATE {i} · {p.title.toUpperCase()}</text>
  </svg>
{/snippet}
{#snippet sheetAll()}{@render drawing(plates[plates.length - 1], plates.length - 1)}{/snippet}

{#snippet built()}
  <PlateStepper {plates} bind:index={at} label="How Example Desk is built" plate={drawing} sheet={sheetAll} />
{/snippet}
{#snippet charge()}
  {#each features as f, i (f.id)}
    <Feature {f} {i} live={figures} openLabel={(l) => `Open ${l}`}>
      {#snippet picture()}<div class="pic" aria-hidden="true">{@render drawing(plates[Math.min(i + 2, 4)], Math.min(i + 2, 4))}</div>{/snippet}
      {#snippet liveBlock()}<LiveFigures ready={true} source="read live from Example Desk" rows={i === 0 ? [{ k: 'Daily cap', v: figures.cap }, { k: 'Check step', v: 'Paused', tone: 'off' }] : []} />{/snippet}
    </Feature>
  {/each}
  <p class="t-secondary muted">Before a read answers, a sentence says where its figure lives: "{fill('The cap is {cap}.', {}, fallback)}"</p>
{/snippet}
{#snippet tour()}<Tour {pages} named={{ check: 'Check' }} />{/snippet}
{#snippet words()}<Glossary {terms} {groups} bind:q bind:view placeholder="Find a word, such as check" />{/snippet}
{#snippet data()}
  <div class="data"><p class="t-body">Prices and market figures come from a public market data service.</p><CoinGeckoAttribution /></div>
{/snippet}
{#snippet keys()}<Keys rows={keyRows} groups={[{ id: 'Move', line: 'On the drawing.' }, { id: 'Anywhere', line: 'Work on every page.' }]} note="Letter keys do nothing while you type in a field." />{/snippet}

<p class="t-secondary muted">Motion is {motion.reduced ? 'reduced: every plate shows at once as one sheet' : 'full: step through the plates with Next and Back or the arrow keys'}.</p>
<GuideBody {parts} onterm={() => { q = ''; }} />

<style>
  .plate { display: block; width: 100%; height: auto; color: var(--fg); }
  .plate text { fill: currentColor; font-family: var(--font-mono); font-size: 9px; letter-spacing: 0.08em; }
  .plate .rule { fill: none; stroke: currentColor; stroke-width: 1; }
  .plate .grid { stroke: var(--border-subtle); stroke-width: 0.5; }
  .plate .datum { stroke: currentColor; stroke-width: 1; stroke-dasharray: 8 3 2 3; }
  .plate .part { fill: var(--bg-app); stroke: currentColor; stroke-width: 1.5; }
  .plate .link { stroke: currentColor; stroke-width: 1; }
  .plate .station { fill: var(--bg-app); stroke: currentColor; stroke-width: 1.5; }
  .pic { border: 1px solid var(--border-subtle); border-radius: var(--radius-md); }
  .data { display: grid; gap: var(--size-3); justify-items: start; }
  .muted { color: var(--fg-muted); }
</style>
