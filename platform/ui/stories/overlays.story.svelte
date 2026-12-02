<script lang="ts" module>
  export const meta = { title: 'Empty, Skeleton, Inspector, ConfirmDialog', group: 'Overlays' };
</script>
<script lang="ts">
  import { Empty, EmptyScene, FirstRun, Skeleton, Inspector, ConfirmDialog, Button, BlockHead, Columns } from '../src';
  let insp = $state(false);
  let ask = $state(false);
</script>

<BlockHead label="Empty, block look" />
<Empty status="success" count={0} type="no-results" screen="story" heading="No positions open" line="Positions open when the head trader buys. The next review runs in 2 min." link={{ label: 'Read the last review', href: '#' }} />
<BlockHead label="Empty, scene look" meta="the scene slot" />
<Empty type="first-use" screen="story" force heading="The desk is being built" line="Trading starts in M5. Signals arrive in M2." link={{ label: 'See the progress', href: '#' }}>
  {#snippet scene()}<EmptyScene heading="" line="" />{/snippet}
</Empty>
<BlockHead label="Empty, first run" />
<FirstRun />
<BlockHead label="Skeleton" meta="after the 300 ms gate" />
<Skeleton lines={3} />
<BlockHead label="Inspector and dialog" />
<div class="row">
  <Button onclick={() => (insp = !insp)}>Open the inspector</Button>
  <Button variant="destructive" onclick={() => (ask = true)}>Halt trading</Button>
</div>
<Inspector bind:open={insp} kind="Position" mode="sheet"><p class="t-body">WOOF, 0.042 SOL at exit.</p></Inspector>
<ConfirmDialog bind:open={ask} key="halt" kind="PAPER" title="Halt trading?" body="No new entries, adds or re-entries. The head trader keeps managing the 3 open positions." confirm="Halt" pendingLabel="Halting..." onconfirm={() => new Promise((r) => setTimeout(r, 600))} />

<style>
  .row { display: flex; gap: var(--size-3); margin: var(--size-3) 0 var(--size-8); }
</style>
