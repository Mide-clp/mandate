<script lang="ts" module>
  export const meta = { title: 'Button and RailButton', group: 'Buttons', note: 'fill sweep, arrow orb, press, pending' };
</script>
<script lang="ts">
  import { Button, RailButton, BlockHead } from '../src';
  let on = $state(false);
</script>

<BlockHead label="Variants" meta="hover or focus: the fill fades in (btn.sweep grows it from the left)" />
<div class="row">
  <Button variant="primary" orb>Read the review</Button>
  <Button variant="neutral">Copy the summary</Button>
  <Button variant="destructive">Halt</Button>
  <Button variant="destructive-solid">Stop everything</Button>
  <Button variant="ghost">Later</Button>
  <Button variant="link">Show as a table</Button>
  <Button variant="tool" glyph="maximize" iconOnly aria-label="Focus">Focus</Button>
</div>
<BlockHead label="Sizes" />
<div class="row">
  <Button size="sm">Small</Button><Button size="md">Medium</Button><Button size="lg" variant="primary" orb>Large</Button>
</div>
<BlockHead label="States" />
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
<BlockHead label="Rail" />
<div class="row">
  <RailButton label="Previous" glyph="chevron-up" kbd="k" onclick={() => {}} />
  <RailButton label="Next" glyph="chevron-down" kbd="j" onclick={() => {}} />
  <RailButton label="Focus" glyph="maximize" kbd="f" pressed={on} onclick={() => (on = !on)} />
</div>

<style>
  .row { display: flex; flex-wrap: wrap; gap: var(--size-3); align-items: center; margin: var(--size-3) 0 var(--size-8); }
</style>
