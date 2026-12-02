<script lang="ts" module>
  export const meta = { title: 'Chips, lozenges, keys, tips, terms', group: 'Status' };
</script>
<script lang="ts">
  import { Chip, StatusLozenge, Kbd, Tip, Term, BlockHead, setGlossary, type Status } from '../src';
  setGlossary([
    { term: 'Exit value', def: 'What the position would fetch if sold now, after slippage and fees.', also: ['liquidation value'] },
    { term: 'Mark value', def: 'Size times the last traded price; what a chart shows, not what a sale would get.' },
  ]);
  const tones: Status[] = ['queued', 'running', 'done', 'failed', 'cancelled', 'waiting', 'cooldown', 'vetoed', 'dropped', 'info', 'log', 'passed', 'picked'];
</script>

<BlockHead label="Chip" meta="chamfered stamp, live dot breathes" />
<div class="row">
  <Chip tone="live" dot>Live</Chip><Chip tone="warn">Halted</Chip><Chip tone="danger">Stopped</Chip><Chip tone="ok">Passed</Chip><Chip>Paper</Chip>
</div>
<BlockHead label="StatusLozenge" meta="glyph, word and colour" />
<div class="row">
  {#each tones as t (t)}<StatusLozenge status={t} />{/each}
  <StatusLozenge status="stage" word="Watching" glyph="eye" />
  <StatusLozenge status="stage-quiet" word="Closed" glyph="check" />
</div>
<BlockHead label="Kbd and Tip" />
<div class="row">
  <Kbd keys="mod+k" /><Kbd keys="g h" /><Kbd keys="esc" />
  <Tip text="Turn the page to the next position" kbd="j">{#snippet trigger(p)}<button {...p} type="button" class="plain">Hover for a tip</button>{/snippet}</Tip>
</div>
<BlockHead label="Term" meta="first mention, dotted rule" />
<p class="t-body">The <Term slug="exit-value" /> leads; the <Term slug="mark value">mark</Term> is what a chart shows.</p>

<style>
  .row { display: flex; flex-wrap: wrap; gap: var(--size-3); align-items: center; margin: var(--size-3) 0 var(--size-8); }
  .plain { border: 1px solid var(--border); background: none; color: inherit; border-radius: var(--radius-md); padding: 4px 8px; font: inherit; }
</style>
