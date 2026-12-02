<script lang="ts" module>
  export const meta = { title: 'SignInArt', group: 'Illustrations', note: 'padlock and brass key; one per state' };
</script>
<script lang="ts">
  import { BlockHead, Button, SignInArt } from '../src';
  type S = 'idle' | 'typing' | 'error' | 'pending' | 'success';
  const all: S[] = ['idle', 'typing', 'error', 'pending', 'success'];
  let live = $state<S>('idle');
  let errors = $state(0);
  const wrong = () => { live = 'error'; errors++; };
</script>

<BlockHead label="Acting out the dialog" meta="key sways, sits in, jiggles, turns" />
<div class="row">
  <div class="one"><SignInArt state={live} {errors} /></div>
  <div class="ctl">
    <Button size="sm" onclick={() => (live = 'idle')}>Rest</Button>
    <Button size="sm" onclick={() => (live = 'typing')}>Typing</Button>
    <Button size="sm" onclick={wrong}>Wrong token</Button>
    <Button size="sm" onclick={() => (live = 'pending')}>Checking</Button>
    <Button size="sm" variant="primary" onclick={() => (live = 'success')}>Signed in</Button>
  </div>
</div>
<BlockHead label="Every state" />
<div class="grid">
  {#each all as s (s)}<figure><SignInArt state={s} /><figcaption class="t-caption muted">{s}</figcaption></figure>{/each}
</div>

<style>
  .row { display: flex; flex-wrap: wrap; gap: var(--size-6); align-items: center; margin: var(--size-3) 0 var(--size-8); }
  .one { width: 240px; }
  .ctl { display: flex; flex-wrap: wrap; gap: var(--size-2); }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: var(--size-4); margin: var(--size-3) 0 var(--size-8); }
  figure { margin: 0; }
</style>
