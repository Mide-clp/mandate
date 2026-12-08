<script lang="ts" module>
  export const meta = { title: 'Masthead, Lede, SectionTabs, PageHeader, OnThisPage, Ticker, SummaryBar', group: 'Frame', note: 'typed lede, travelling rule, moving ticker' };
</script>
<script lang="ts">
  import { Masthead, Lede, SectionTabs, PageHeader, Breadcrumbs, InkSection, OnThisPage, Ticker, SummaryBar, RollingFigure, ThesisStamp, BlockHead, Columns, ui, setGlossary, type TickItem } from '../src';
  ui.state = 'trading';
  ui.stateWords = { trading: 'Paper · trading', halted: 'Halted' };
  setGlossary([{ term: 'Exit value', def: 'What the position would fetch if sold now, after slippage and fees.' }, { term: 'Mark value', def: 'Size times the last traded price.' }]);
  try { sessionStorage.removeItem('ui.story.typed'); } catch { /* Private window: no storage. */ }
  let tab = $state('open');
  const pages = [{ id: 'open', label: 'Open', count: 3 }, { id: 'closed', label: 'Closed today', count: 6 }, { id: '14d', label: 'Last 14 days' }, { id: 'rules', label: 'Stop rules and breakers' }];
  const items: TickItem[] = [
    { key: 'h', chip: 'Open' }, { key: 'woof', name: 'WOOF', value: '0.042 SOL', change: '+12.4 %', tone: 'up' }, { key: 'pixel', name: 'PIXEL', value: '0.031 SOL', change: '-3.1 %', tone: 'down' },
    { key: 'moth', name: 'MOTH', value: '0.018 SOL', change: '+0.4 %', tone: 'up' }, { key: 's', chip: 'Passed' }, { key: 'frog', name: 'FROG', value: 'new pool', tail: '14:02' },
    { key: 'kite', name: 'KITE', value: 'holder surge', tail: '13:58' }, { key: 'lamp', name: 'LAMP', value: 'new call', tail: '13:51' }, { key: 'wren', name: 'WREN', value: 'migrated', tail: '13:40' },
  ];
  let price = $state(0.04213);
  const tick = () => { price = +(price * (1 + (Math.random() - 0.45) * 0.06)).toFixed(5); };
</script>

<Masthead title="Book" meta="PAPER" />
<SectionTabs {pages} current={tab} section="story-book" label="Book pages" onselect={(id) => (tab = id)} />
<div class="gap"></div>
<Ticker {items} label="Live marks and passed signals" head="Tape" look="rule" move />
<div class="gap"></div>
<Lede kicker="Book" figure="0.214" head="3 positions, 0.214 SOL at exit value." detail="Mark value says 0.231; the gap is 7 percent. Head trader reviewed 2 min ago." typed typedKey="ui.story.typed" />
<Lede kicker="Overview" figure="3" size="hero" head="Trading on paper." detail="Next review in 2:41." />
<Columns>
  {#snippet main()}
    <BlockHead label="Open positions" meta="3" />
    <p class="t-body">WOOF <RollingFigure text={`${price.toFixed(5)} SOL`} value={price} /> <button type="button" class="plain" onclick={tick}>Tick</button></p>
    <h2 id="part-a" class="t-heading">Market history</h2><p class="t-body tall">Five panes on one axis.</p>
    <h2 id="part-b" class="t-heading">Large sells</h2><p class="t-body tall">The biggest sells with wallet tags.</p>
  {/snippet}
  {#snippet side()}
    <BlockHead label="Thesis" />
    <div class="stamps"><ThesisStamp status="intact" /><ThesisStamp status="at_risk" size="sm" /><ThesisStamp status="broken" word="Marked to zero" /></div>
  {/snippet}
</Columns>
<OnThisPage parts={[{ anchor: 'part-a', label: 'Market history' }, { anchor: 'part-b', label: 'Large sells' }]} />
<div id="token-head">
  <PageHeader title="WOOF" meta="EFGH..p2q · pump.fun curve · 2 h old · 30 s samples" crumbs={[{ label: 'Watchlist', href: '#story=frame' }, { label: 'WOOF' }]} actions={[{ label: 'Re-screen', onclick: () => {} }, { label: 'Request a review', variant: 'primary', orb: true, onclick: () => {} }]} />
</div>
<Breadcrumbs items={[{ label: 'AI', href: '#story=frame' }, { label: 'Reviews', href: '#story=frame' }, { label: '14:02 review' }]} />
<div class="gap"></div>
<InkSection kicker="Controls" title="Halt or stop the desk" steps={[{ n: '01', head: 'Halt', line: 'No new entries; the head trader keeps managing exits.' }, { n: '02', head: 'Kill switch', line: 'Every app stops; stop rules cover open positions.' }]} action={{ label: 'Edit limits in Settings', href: '#story=frame' }} />
<SummaryBar watch="token-head" name="WOOF" price={`${price.toFixed(5)} SOL`} value={price} move="+12.4 %" moveDir="up" pnl="+0.004 SOL" pnlDir="up" stamp="intact" />
<div class="tall"></div>

<style>
  .gap { height: var(--size-6); }
  .tall { min-height: 360px; }
  .stamps { display: flex; flex-wrap: wrap; gap: var(--size-4); align-items: center; padding: var(--size-4) 0; }
  .plain { border: 1px solid var(--border); background: none; color: inherit; border-radius: var(--radius-md); padding: 2px 8px; font: inherit; }
</style>
