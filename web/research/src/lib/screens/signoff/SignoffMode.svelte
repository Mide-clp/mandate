<!--
  SignoffMode: the "Ask me before each deep dive" switch (knob deep_dive_signoff, migration 0032) where the sign-off
  list and the controls are. Turning it off lets the mandate research what the Scout rates high without asking, so it
  asks first in a designed confirm that names the cost; turning it on asks too, so a click never changes spend alone.
  Props: on (the knob's value), estimate (what each deep dive costs, in words: "usually about $0.13 each, at most $0.84"), waiting (finds waiting now).
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import { useQueryClient } from '@tanstack/svelte-query';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import Toggle from '#lib/screens/settings/controls/Toggle.svelte';
  import { putKnob } from '#lib/api/settings';
  import { keys } from '#lib/query/keys';

  let { on, estimate, waiting }: { on: boolean; estimate: string; waiting: number } = $props();
  const qc = useQueryClient();
  let open = $state(false);
  const copy = $derived(on
    ? { kind: 'RESEARCH APPROVALS', title: 'Stop asking before each deep dive?', body: `Ideas the initial screen rates high will go straight to deep research, ${estimate}, without asking you. ${waiting === 1 ? 'The 1 idea waiting now stays' : `The ${waiting} ideas waiting now stay`} on the list for you to decide.`, confirm: 'Stop asking', back: 'Keep asking' }
    : { kind: 'RESEARCH APPROVALS', title: 'Ask before each deep dive?', body: 'Ideas the initial screen rates high will wait here for your approval before any deep research is queued. Research you start yourself never waits.', confirm: 'Ask me first', back: 'Not now' });
  async function commit() {
    await putKnob('deep_dive_signoff', !on);
    for (const k of [['signoff'], ['controls'], keys.settings.all(), keys.needs_you.all()]) qc.invalidateQueries({ queryKey: k });
    toast(on ? 'Research approvals are off: ideas the initial screen rates high go straight to deep research.' : 'Research approvals are on: ideas wait for you before deep research.');
  }
</script>

<div class="mode" data-component="SignoffMode" data-on={on ? 'true' : 'false'}>
  <Toggle label="Ask me before each deep dive" checked={on} onchange={() => (open = true)} />
  <p class="t-secondary line">{on ? 'On: nothing the initial screen picks is researched until you approve it.' : 'Off: the initial screen queues deep research itself, as before.'}</p>
</div>
<ConfirmDialog bind:open key="signoff-mode" kind={copy.kind} title={copy.title} body={copy.body} backOut={copy.back} confirm={copy.confirm}
  variant={on ? 'neutral' : 'primary'} pendingLabel="Saving..." onconfirm={commit} />

<style>
  .mode { display: grid; gap: var(--size-1); }
  .line { margin: 0; color: var(--fg-muted); }
</style>
