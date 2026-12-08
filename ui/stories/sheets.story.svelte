<script lang="ts" module>
  export const meta = { title: 'Inspector bottom sheet', group: 'Overlays', note: 'sheet bottom above a tab bar' };
</script>
<script lang="ts">
  import { Inspector, Button } from '../src';
  let sheet = $state(false);
</script>

<h2 class="t-label">Bottom sheet</h2>
<div class="row">
  <Button onclick={() => (sheet = true)}>Open the details</Button>
</div>
<Inspector bind:open={sheet} mode="sheet" sheet="bottom" kind="Grocery run" closeLabel="Close the details">
  <dl class="facts">
    <div><dt>Spent</dt><dd class="num">$84.20</dd></div>
    <div><dt>Budget</dt><dd class="num">$120.00</dd></div>
    <div><dt>Left this week</dt><dd class="num">$35.80</dd></div>
  </dl>
  <p class="t-body muted">Three receipts so far. The last one was added this morning.</p>
</Inspector>

<div class="tabbar" aria-hidden="true"></div>

<style>
  .row { display: flex; flex-wrap: wrap; gap: var(--size-3); align-items: center; margin: var(--size-3) 0 var(--size-4); }
  .facts { display: grid; gap: var(--size-2); margin: 0 0 var(--size-4); }
  .facts div { display: flex; justify-content: space-between; }
  .facts dt { color: var(--fg-muted); }
  .facts dd { margin: 0; }
  .muted { color: var(--fg-muted); }
  /* A substitute for the phone tab bar of an app, so the sheet shows its offset above it. */
  .tabbar { display: none; }
  @media (width < 1024px) {
    .tabbar { display: block; position: fixed; left: 0; right: 0; bottom: 0; height: var(--layout-tabbar); background: var(--bg-surface); border-top: 1px solid var(--border-subtle); z-index: var(--z-bar); }
    :global(:root:has(.tabbar)) { --tabbar-height: var(--layout-tabbar); }
  }
</style>
