<script lang="ts" module>
  export const meta = { title: 'Inspector card and bottom sheet, status toast', group: 'Overlays', note: 'variant card, sheet bottom and the toast above a tab bar' };
</script>
<script lang="ts">
  import { Screen, Inspector, BlockHead, Button, Toast, toast, dismissToast } from '../src';
  import { onDestroy } from 'svelte';
  onDestroy(dismissToast);
  let card = $state(true);
  let sheet = $state(false);
</script>

<BlockHead label="Bottom sheet" meta="sheet bottom, under 1024 (a right sheet above)" />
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

<BlockHead label="Status toast" meta="one at a time, 4 s, pauses on hover" />
<div class="row">
  <Button onclick={() => toast('Receipt saved.')}>Show a toast</Button>
  <Button onclick={() => toast('Budget updated for this week.')}>Show another</Button>
</div>
<Toast />

<BlockHead label="Inspector card" meta="variant card, docked" />
<div class="row"><Button size="sm" onclick={() => (card = !card)}>{card ? 'Close the card' : 'Open the card'}</Button></div>
<div class="screen-box">
  <Screen id="card-demo" title="Groceries" main={false} masthead={false} regions={{ list }}>
    {#snippet inspector()}
      <Inspector bind:open={card} mode="docked" variant="card" kind="Grocery run" closeLabel="Close the card">
        <dl class="facts">
          <div><dt>Spent</dt><dd class="num">$84.20</dd></div>
          <div><dt>Budget</dt><dd class="num">$120.00</dd></div>
        </dl>
        <p class="t-body muted">Three receipts so far.</p>
      </Inspector>
    {/snippet}
  </Screen>
</div>

{#snippet list()}
  <ul class="list">
    <li><span>Grocery run</span><span class="num">$84.20</span></li>
    <li><span>Fuel</span><span class="num">$52.00</span></li>
    <li><span>Phone bill</span><span class="num">$30.00</span></li>
  </ul>
{/snippet}

<div class="tabbar" aria-hidden="true"></div>

<style>
  .row { display: flex; flex-wrap: wrap; gap: var(--size-3); align-items: center; margin: var(--size-3) 0 var(--size-4); }
  /* An app canvas on bg.muted: the page under a floating card. */
  .screen-box { margin-bottom: var(--size-8); background: var(--bg-muted); border-radius: var(--radius-card); }
  .list { list-style: none; margin: 0; padding: 0; display: grid; }
  .list li { display: flex; justify-content: space-between; padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); }
  .facts { display: grid; gap: var(--size-2); margin: 0 0 var(--size-4); }
  .facts div { display: flex; justify-content: space-between; }
  .facts dt { color: var(--fg-muted); }
  .facts dd { margin: 0; }
  .muted { color: var(--fg-muted); }
  /* A substitute for the phone tab bar of an app, so the sheet and the toast show their offset above it. */
  .tabbar { display: none; }
  @media (width < 1024px) {
    .tabbar { display: block; position: fixed; left: 0; right: 0; bottom: 0; height: var(--layout-tabbar); background: var(--bg-surface); border-top: 1px solid var(--border-subtle); z-index: var(--z-bar); }
    :global(:root:has(.tabbar)) { --tabbar-height: var(--layout-tabbar); }
  }
</style>
