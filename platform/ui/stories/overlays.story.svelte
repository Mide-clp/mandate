<script lang="ts" module>
  export const meta = { title: 'Inspector, ConfirmDialog', group: 'Overlays' };
</script>
<script lang="ts">
  import { Inspector, ConfirmDialog, Button } from '../src';
  let insp = $state(false);
  let ask = $state(false);
</script>

<h2 class="t-label">Inspector and dialog</h2>
<div class="row">
  <Button onclick={() => (insp = !insp)}>Open the inspector</Button>
  <Button variant="destructive" onclick={() => (ask = true)}>Halt trading</Button>
</div>
<Inspector bind:open={insp} kind="Position" mode="sheet"><p class="t-body">WOOF, 0.042 SOL at exit.</p></Inspector>
<ConfirmDialog bind:open={ask} key="halt" kind="PAPER" title="Halt trading?" body="No new entries, adds or re-entries. The head trader keeps managing the 3 open positions." confirm="Halt" pendingLabel="Halting..." onconfirm={() => new Promise((r) => setTimeout(r, 600))} />

<style>
  .row { display: flex; gap: var(--size-3); margin: var(--size-3) 0 var(--size-8); }
</style>
