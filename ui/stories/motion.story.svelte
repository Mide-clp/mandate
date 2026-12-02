<script lang="ts" module>
  export const meta = { title: 'Motion modules', group: 'Motion', note: 'flash, tilt, page turns, rows, view switch, press' };
</script>
<script lang="ts">
  import { flashOnChange, tilt, reveal, rise, turnIn, turnOut, staggerIn, rowIn, rowOut, viewIn, viewOut, swapIn, swapOut, armPress, runEntrance, BlockHead, Button, Columns } from '../src';

  let price = $state(0.04213);
  const bump = () => { price = +(price * (1 + (Math.random() - 0.45) * 0.08)).toFixed(5); };

  const subjects = [
    { sym: 'WOOF', line: 'Exit value 0.042 SOL, 1 of 3 invalidations hit.' },
    { sym: 'PIXEL', line: 'Exit value 0.031 SOL, marked near entry.' },
    { sym: 'MOTH', line: 'Exit value 0.018 SOL, a large sell in the last hour.' },
  ];
  let at = $state(0);
  let dir = $state(1);
  const turn = (d: number) => { dir = d; at = (at + d + subjects.length) % subjects.length; };

  let rows = $state(['Bought WOOF 0.020 SOL', 'Trimmed PIXEL by a third', 'Held MOTH', 'Sold FROG at 2.1x']);
  let n = 0;
  const addRow = () => { rows = [`Bought TOKEN${++n} 0.010 SOL`, ...rows]; };
  const dropRow = () => { rows = rows.slice(0, -1); };

  let view = $state<'cards' | 'table'>('cards');
  let vdir = $state(1);
  const setView = (v: 'cards' | 'table') => { vdir = v === 'table' ? 1 : -1; view = v; };

  const press = () => { try { sessionStorage.removeItem('ui.story.press'); } catch { /* */ } if (armPress({ key: 'ui.story.press' })) setTimeout(() => runEntrance({ key: 'ui.story.press', blocks: '[data-enter]', head: '.story-head', headLines: '.story-head > span', rows: '.story-rows > li', tiles: '.story-tiles > div' }), 300); };
</script>

<div class="press-sheet" aria-hidden="true">
  <div class="press-row press-top"><i class="press-col"></i><i class="press-col"></i><i class="press-col"></i><i class="press-col"></i><i class="press-col"></i></div>
  <div class="press-row press-bot"><i class="press-col"></i><i class="press-col"></i><i class="press-col"></i><i class="press-col"></i><i class="press-col"></i></div>
  <div class="press-title"><b>The trading sheet</b><span>Paper · Solana memecoins</span></div>
</div>

<h1 class="story-head t-title" data-enter><span>Motion modules,</span> <span>watched moving.</span></h1>

<BlockHead label="Highlighter flash" meta="once a second at most, after 1 s on screen" />
<p class="t-body row">Price <span class="mono" use:flashOnChange={price}>{price.toFixed(5)} SOL</span> <Button size="sm" onclick={bump}>Tick</Button></p>

<BlockHead label="Card lift and tilt" meta=".fx-card plus tilt" />
<div class="cards story-tiles">
  {#each [1, 2, 3] as i (i)}<div class="card fx-card" tabindex="0" role="button" use:tilt={{ max: 3 }} {@attach reveal(i)}><p class="t-label">Card {i}</p><p class="mono big">0.0{i}4 SOL</p></div>{/each}
</div>

<BlockHead label="Stage turn" meta="direction-aware page turn, children staggered" />
<div class="stage">
  <div class="tools"><Button variant="tool" glyph="chevron-up" iconOnly aria-label="Previous" onclick={() => turn(-1)}>Previous</Button><Button variant="tool" glyph="chevron-down" iconOnly aria-label="Next" onclick={() => turn(1)}>Next</Button></div>
  <div class="turns">
    {#key at}
      <div class="panel" in:turnIn={{ dir }} out:turnOut={{ dir }}>
        <p class="t-label" in:staggerIn={{ i: 0 }}>0{at + 1} of 0{subjects.length}</p>
        <p class="t-title" in:staggerIn={{ i: 1 }}>{subjects[at].sym}</p>
        <p class="t-body" in:staggerIn={{ i: 2 }}>{subjects[at].line}</p>
      </div>
    {/key}
  </div>
</div>

<BlockHead label="Rows" meta="rowIn and rowOut" />
<div class="row"><Button size="sm" onclick={addRow}>Add a row</Button><Button size="sm" onclick={dropRow}>Remove the last</Button></div>
<ul class="rows story-rows">{#each rows as r (r)}<li class="fx-row" in:rowIn out:rowOut>{r}</li>{/each}</ul>

<BlockHead label="View switch" meta="viewOut and viewIn with overshoot; swapIn per child" />
<div class="row"><Button size="sm" selected={view === 'cards'} onclick={() => setView('cards')}>Cards</Button><Button size="sm" selected={view === 'table'} onclick={() => setView('table')}>Table</Button></div>
<div class="views">
  {#key view}
    <div class="view" in:viewIn={{ dir: vdir }} out:viewOut={{ dir: vdir }}>
      {#each [0, 1, 2] as i (i)}<p class="t-body" in:swapIn={{ i }} out:swapOut>{view === 'cards' ? 'Card' : 'Row'} {i + 1}</p>{/each}
    </div>
  {/key}
</div>

<BlockHead label="Scroll rise" meta="first sight, never hidden while waiting" />
<Columns>
  {#snippet main()}<div class="block ui-rise" {@attach rise(0)}><p class="t-body">A block that rises when first seen.</p></div>{/snippet}
  {#snippet side()}<div class="block ui-reveal" {@attach reveal(1)}><p class="t-body">A side note that reveals.</p></div>{/snippet}
</Columns>

<BlockHead label="Press entrance" meta="once a session; any input finishes it" />
<Button onclick={press}>Replay the press</Button>

<style>
  .row { display: flex; gap: var(--size-3); align-items: center; margin: var(--size-3) 0 var(--size-8); }
  .mono { font-family: var(--font-mono); }
  .big { font-size: var(--text-h1); line-height: var(--text-h1-lh); margin: 0; }
  .cards { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-6); margin: var(--size-4) 0 var(--size-8); }
  .card { padding: var(--size-4); border-radius: var(--radius-md); }
  .stage { display: flex; gap: var(--size-4); margin: var(--size-4) 0 var(--size-8); }
  .tools { display: grid; gap: var(--size-2); align-content: start; }
  .turns { display: grid; flex: 1; min-height: 140px; }
  .panel { grid-area: 1 / 1; padding: var(--size-4); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); }
  .panel p { margin: 0 0 var(--size-1); }
  .rows { list-style: none; padding: 0 0 0 var(--size-3); margin: 0 0 var(--size-8); }
  .rows li { padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .views { display: grid; min-height: 120px; margin-bottom: var(--size-8); overflow: hidden; }
  .view { grid-area: 1 / 1; }
  .block { padding: var(--size-4); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); margin: var(--size-3) 0 var(--size-8); }
  @media (width < 640px) { .cards { grid-template-columns: 1fr; } }
</style>
