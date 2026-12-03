<!--
  KillSwitch: the platform's stop control and its two-step dialog (headers skill, forms skill rung K; shared by
  platform/ui, decision D23). Step one, the control, sends nothing: it opens the STOP EVERYTHING dialog with the copy
  the console passes (naming what is running and the spend so far). Step two, the dialog's confirm, is the only thing
  that calls onstop. Resume is the same place and the only thing that calls onresume. Both dialogs open at 0 ms with
  the back-out focused; the control never scales on press and there is no toast. Unknown state: unavailable with the
  reason. No motion anywhere on this control.
  Props: status (running | stopping | stopped | unknown), size (md in a top bar, kill on a phone bar), sentence (the
  state sentence to show beside it), label (the control's words, default "Stop everything"; an app whose switch stops
  less, such as signing only, names that), resumeLabel (default "Resume"), stoppingLabel (default "Stopping..."), stopCopy and resumeCopy ({ kind, title,
  body, backOut, confirm }), onstop, onresume, unknownReason.
-->
<script lang="ts">
  import Button from '../components/Button.svelte';
  import ConfirmDialog from '../components/ConfirmDialog.svelte';
  type Copy = { kind: string; title: string; body: string; backOut?: string; confirm: string };
  let { status, size = 'md', sentence, label = 'Stop everything', resumeLabel = 'Resume', stoppingLabel = 'Stopping...', stopCopy, resumeCopy, onstop, onresume, unknownReason = 'Cannot reach the platform' }: {
    status: 'running' | 'stopping' | 'stopped' | 'unknown'; size?: 'md' | 'kill'; sentence?: string; label?: string; resumeLabel?: string; stoppingLabel?: string; stopCopy: Copy; resumeCopy: Copy;
    onstop: () => Promise<unknown>; onresume: () => Promise<unknown>; unknownReason?: string;
  } = $props();
  let stopOpen = $state(false);
  let resumeOpen = $state(false);
</script>

<div class="kill" class:bar={size === 'kill'} data-component="KillSwitch" data-state={status}>
  {#if sentence}<p class="sentence t-secondary">{sentence}</p>{/if}
  {#if status === 'unknown'}
    <Button variant="destructive" {size} data-testid="kill-switch" unavailable={unknownReason} onclick={() => {}}>{label}</Button>
  {:else if status === 'stopping'}
    <Button variant="destructive" {size} data-testid="kill-switch" pending pendingLabel={stoppingLabel} onclick={() => {}}>{label}</Button>
  {:else if status === 'stopped'}
    <Button variant="primary" {size} allowWhilePaused data-testid="kill-switch" onclick={() => (resumeOpen = true)}>{resumeLabel}</Button>
  {:else}
    <Button variant="destructive" {size} data-testid="kill-switch" onclick={() => (stopOpen = true)}>{label}</Button>
  {/if}
</div>

<ConfirmDialog bind:open={stopOpen} key="stop" kind={stopCopy.kind} title={stopCopy.title} body={stopCopy.body} backOut={stopCopy.backOut} confirm={stopCopy.confirm}
  variant="destructive-solid" pendingLabel={stoppingLabel} onconfirm={onstop} />
<ConfirmDialog bind:open={resumeOpen} key="resume" kind={resumeCopy.kind} title={resumeCopy.title} body={resumeCopy.body} backOut={resumeCopy.backOut} confirm={resumeCopy.confirm}
  variant="primary" pendingLabel="Resuming..." onconfirm={onresume} />

<style>
  .kill { display: flex; align-items: center; gap: var(--size-3); min-width: 0; }
  .kill.bar { justify-content: space-between; width: 100%; }
  .kill.bar :global(.btn-wrap) { width: auto; }
  .sentence { margin: 0; color: var(--fg); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .kill.bar .sentence { white-space: normal; }
</style>
