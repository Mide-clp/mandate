<script lang="ts" module>
  export const meta = { title: 'ChoiceGroup, Checkbox, TextField', group: 'Forms', note: 'native inputs, token styled' };
</script>
<script lang="ts">
  import { BlockHead, ChoiceGroup, Checkbox, TextField } from '../src';
  let view = $state('table');
  let range = $state('7d');
  let cadence = $state('daily');
  let a = $state(true);
  let b = $state(false);
  let c = $state(false);
  let all = $state(false);
  let some = $state(true);
  let name = $state('');
  let cap = $state('25');
  let wrong = $state('abc');
  const capError = $derived(/^\d+(\.\d+)?$/.test(cap) ? undefined : 'Type a number, such as 25.');
</script>

<BlockHead label="ChoiceGroup, segmented" meta="one of n, applies at once" />
<div class="stack">
  <ChoiceGroup label="View" bind:value={view} options={[{ value: 'table', label: 'Table' }, { value: 'chart', label: 'Chart' }, { value: 'both', label: 'Both' }]} />
  <ChoiceGroup label="Range" hideLabel bind:value={range} options={[{ value: '1d', label: '1D' }, { value: '7d', label: '7D' }, { value: '30d', label: '30D' }, { value: 'all', label: 'All', disabled: true }]} />
  <p class="t-secondary muted">View: {view}. Range: {range}.</p>
</div>

<BlockHead label="ChoiceGroup, radio" meta="saved options with hints" />
<div class="stack">
  <ChoiceGroup variant="radio" label="How often to check" bind:value={cadence} options={[
    { value: 'hourly', label: 'Every hour', hint: 'Most current, uses more requests.' },
    { value: 'daily', label: 'Once a day', hint: 'Enough for slow-moving figures.' },
    { value: 'never', label: 'Only when I ask' },
  ]} />
  <ChoiceGroup variant="radio" label="Report format" value="" error="Choose a format to continue." options={[{ value: 'short', label: 'Short' }, { value: 'full', label: 'Full' }]} />
</div>

<BlockHead label="Checkbox" meta="checked, unchecked, mixed, error, disabled" />
<div class="stack">
  <Checkbox bind:checked={all} bind:indeterminate={some} label="Select every row" />
  <Checkbox bind:checked={a} label="Email me a summary each morning" hint="Sent to the address on your profile." />
  <Checkbox bind:checked={b} label="I have read the terms" error="Tick this to continue." />
  <Checkbox bind:checked={c} label="Row 3" hideLabel />
  <Checkbox checked disabled label="Required by the workspace" />
</div>

<BlockHead label="TextField" meta="label, hint, unit, error" />
<div class="grid">
  <TextField label="Display name" bind:value={name} placeholder="Example Desk" hint="Shown in the top bar." autocomplete="off" />
  <TextField label="Daily cap" bind:value={cap} unit="USD" mono inputmode="decimal" error={capError} hint="The most one day may spend." />
  <TextField label="Threshold" bind:value={wrong} unit="%" mono error="Type a number between 0 and 100." />
  <TextField label="Workspace id" value="ws-0000" readonly mono />
  <TextField label="Locked field" value="Set by an admin" disabled />
</div>

<style>
  .stack { display: grid; gap: var(--size-4); margin: var(--size-3) 0 var(--size-8); }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 280px), 1fr)); gap: var(--size-5); margin: var(--size-3) 0 var(--size-8); }
  .muted { color: var(--fg-muted); margin: 0; }
</style>
