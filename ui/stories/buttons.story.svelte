<script lang="ts" module>
  export const meta = { title: 'Button', group: 'Buttons', note: 'fill sweep, arrow orb, press, pending' };
</script>
<script lang="ts">
  import { Button } from '../src';
</script>

<h2 class="t-label">Variants</h2>
<div class="row">
  <Button variant="primary" orb>Read the review</Button>
  <Button variant="neutral">Copy the summary</Button>
  <Button variant="destructive">Halt</Button>
  <Button variant="destructive-solid">Stop everything</Button>
  <Button variant="ghost">Later</Button>
  <Button variant="link">Show as a table</Button>
  <Button variant="tool" glyph="maximize" iconOnly aria-label="Focus">Focus</Button>
</div>
<h2 class="t-label">Sizes</h2>
<div class="row">
  <Button size="sm">Small</Button><Button size="md">Medium</Button><Button size="lg" variant="primary" orb>Large</Button>
</div>
<h2 class="t-label">States</h2>
<div class="row">
  <Button selected>Selected</Button>
  <Button unavailable="Resume the kill switch first">Unavailable</Button>
  <Button pending pendingLabel="Saving...">Save</Button>
  <Button variant="primary" paused>Paused primary</Button>
  <Button variant="primary" paused allowWhilePaused>Resume</Button>
  <Button loading>Loading</Button>
  <Button empty="Nothing to do">x</Button>
  <Button error="Could not save" onretry={() => {}}>Save</Button>
</div>
<style>
  .row { display: flex; flex-wrap: wrap; gap: var(--size-3); align-items: center; margin: var(--size-3) 0 var(--size-8); }
</style>
