<script lang="ts" module>
  export const meta = { title: 'PopCard, TileStrip, DeskNote, PositionCard, BookBar', group: 'Cards', note: 'rise, tilt, lift, morph to a panel' };
</script>
<script lang="ts">
  import { PopCard, TileStrip, DeskNote, PositionCard, BookBar, BlockHead, type Tile, type Note } from '../src';
  const sol = (v: number) => `${v.toFixed(3)} SOL`;
  let tiles = $state<Tile[]>([
    { label: 'Realized today', value: '+0.012 SOL', sub: 'of a 0.100 SOL daily loss limit', series: [2, 3, 1, 4, 6, 5, 7, 6, 8, 9, 7, 10, 11, 12], meter: 0.12 },
    { label: 'Exposure', value: '0.170 SOL', sub: 'of the 0.250 SOL cap', series: [5, 6, 6, 8, 9, 12, 11, 13, 15, 14, 16, 17, 16, 17], meter: 0.68, tone: 'warn' },
    { label: 'AI spend today', cost: '2.71000000', sub: 'of $4.00', series: [1, 2, 2, 3, 3, 4, 5, 5, 6, 6, 7, 7, 8, 8], meter: 0.68 },
    { label: 'Signals an hour', value: 212, sub: '9 passed', series: [180, 190, 220, 240, 200, 210, 230, 250, 205, 215, 225, 212, 208, 212] },
  ]);
  const note: Note = {
    label: 'Since you looked', headline: 'The head trader trimmed WOOF and held two positions.', quiet: false,
    sentences: ['Bought WOOF for 0.020 SOL at 14:02 on a holder surge.', { sentence: 'Reviewed the book 31 times today for $0.940.', cost: '0.94000000' }, 'Trimmed PIXEL by a third after a large sell.', 'Held MOTH; 1 of 3 invalidations hit.', 'Dropped 203 signals at the screen.', 'Closed FROG at 2.1x.'],
    footer: [{ text: 'Read the last review', href: '#story=cards' }], mark: { line: 1, text: 'trimmed WOOF' },
  };
  let value = $state(0.042);
</script>

<BlockHead label="TileStrip" meta="sparks trace once; meters fill toward the limit" />
<TileStrip {tiles} />
<div class="gap"></div>
<BlockHead label="DeskNote" />
<DeskNote {note} />
<BlockHead label="PopCard" meta="click: the card morphs into a panel" />
<div class="grid">
  <PopCard id="book" kicker="Book curve" line="Realized plus unrealized over 14 days." title="Book over 14 days" i={0}>
    {#snippet figure()}<span class="t-tile">+0.031 SOL</span>{/snippet}
    {#snippet detail()}<p class="t-body">Every closed trade and the open marks, day by day.</p>{/snippet}
  </PopCard>
  <PopCard id="budget" kicker="AI budget" line="2.71 of 4.00 USD today; the 90 % step at 3.60." title="AI spend today" i={1} tone="ink">
    {#snippet figure()}<span class="t-tile">68 %</span>{/snippet}
    {#snippet detail()}<p class="t-body">Spend by role: head trader 1.92, entry analyst 0.61, position manager 0.18.</p>{/snippet}
  </PopCard>
  <PopCard id="funnel" kicker="Pipeline" line="212 signals, 18 watching, 3 open." title="Pipeline today" i={2}>
    {#snippet figure()}<span class="t-tile">3 open</span>{/snippet}
    {#snippet detail()}<p class="t-body">Signals to screened to watching to open to closed.</p>{/snippet}
  </PopCard>
</div>
<BlockHead label="PositionCard" meta="a cutting you can pick up" />
<div class="grid">
  <PositionCard symbol="WOOF" kind="Curve" place="pump.fun" value={sol(value)} flashKey={value} change={{ text: '+0.004 SOL (+11 %) at exit', dir: 'up' }} held="0.038 SOL in at 0.00041 · mark 0.046 SOL"
    plan={{ label: 'Take profit', entry: 0.00041, now: 0.00052, exits: [{ price: 0.0005, label: '1.2x' }, { price: 0.0008, label: '2x' }] }}
    marks={{ label: 'Thesis, 3 invalidations', summary: '1 of 3 hit', state: 'tripping', items: [{ id: 'liq', state: 'holding', tip: 'Liquidity above 20 SOL: holds.' }, { id: 'dev', state: 'tripping', tip: 'Dev wallet under 5 %: tripping.' }, { id: 'hold', state: 'broken', tip: 'Holders rising: broken.' }], loud: [{ id: 'hold', state: 'broken', text: 'Holders read 412, below the 450 at entry.' }] }} onopen={() => (value = +(value * 1.05).toFixed(4))} i={0} />
  <PositionCard symbol="PIXEL" kind="Pool" value="0.031 SOL" change={{ text: '-0.002 SOL (-6 %) at exit', dir: 'down' }} held="0.033 SOL in" meter={{ label: 'Stop at -40 %', progress: 0.15 }} stamp="Large sell" i={1} />
  <PositionCard symbol="MOTH" value="0.018 SOL" change={{ text: '0.000 SOL at exit', dir: 'flat' }} plan={null} marks={{ label: 'No thesis locked', locked: false, items: [] }} i={2} />
</div>
<BlockHead label="BookBar" />
<BookBar positions={[{ key: 'w', ticker: 'WOOF', value: 0.042 }, { key: 'p', ticker: 'PIXEL', value: 0.031 }, { key: 'm', ticker: 'MOTH', value: 0.018 }]} format={sol} sessionKey="ui.story.bookbar" />

<style>
  .gap { height: var(--size-6); }
  .grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-6); margin: var(--size-4) 0 var(--size-8); }
  @media (width < 1024px) { .grid { grid-template-columns: 1fr; } }
</style>
