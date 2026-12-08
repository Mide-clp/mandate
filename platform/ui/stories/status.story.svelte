<script lang="ts" module>
  export const meta = { title: 'Chips, lozenges, keys, tips', group: 'Status' };
</script>
<script lang="ts">
  import { Chip, StatusLozenge, Kbd, Tip, type Status } from '../src';
  const tones: Status[] = ['queued', 'running', 'done', 'failed', 'cancelled', 'waiting', 'cooldown', 'vetoed', 'dropped', 'info', 'log', 'passed', 'picked'];
</script>

<h2 class="t-label">Chip</h2>
<div class="row">
  <Chip tone="live" dot>Live</Chip><Chip tone="warn">Halted</Chip><Chip tone="danger">Stopped</Chip><Chip tone="ok">Passed</Chip><Chip>Paper</Chip>
</div>
<h2 class="t-label">StatusLozenge</h2>
<div class="row">
  {#each tones as t (t)}<StatusLozenge status={t} />{/each}
  <StatusLozenge status="stage" word="Watching" glyph="eye" />
  <StatusLozenge status="stage-quiet" word="Closed" glyph="check" />
</div>
<h2 class="t-label">Kbd and Tip</h2>
<div class="row">
  <Kbd keys="mod+k" /><Kbd keys="g h" /><Kbd keys="esc" />
  <Tip text="Turn the page to the next position" kbd="j">{#snippet trigger(p)}<button {...p} type="button" class="plain">Hover for a tip</button>{/snippet}</Tip>
</div>
<style>
  .row { display: flex; flex-wrap: wrap; gap: var(--size-3); align-items: center; margin: var(--size-3) 0 var(--size-8); }
  .plain { border: 1px solid var(--border); background: none; color: inherit; border-radius: var(--radius-md); padding: 4px 8px; font: inherit; }
</style>
