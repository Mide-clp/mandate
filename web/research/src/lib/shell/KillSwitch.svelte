<!--
  KillSwitch: the mandate state sentence and its control (headers skill), with the two-step dialog (forms skill rung
  K). Step one, the control, sends nothing: it opens the STOP EVERYTHING dialog, which names the running and queued
  jobs and the spend so far (GET /api/confirm/stop, fetched fresh while the dialog is open; until it answers, the copy is
  composed from the shell's counts and GET /api/money/home). Step two, Stop everything inside
  the dialog, is the only thing that sends POST /api/kill. Resume is rung 2 in the same place and the only thing that
  sends POST /api/resume. Both dialogs open at 0 ms with the back-out focused; the control never scales on press and
  neither gets a toast (the bar sentence and the paused banner are the acknowledgement). Unknown state: aria-disabled
  with the reason. Budget stop: Raise budget goes to Tune.
  Props: size (md in the top bar, kill on the phone bar), sentence (show the state sentence), onstop, onresume.
-->
<script lang="ts">
  import { goto } from '$app/navigation';
  import Button from '#lib/components/Button.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import { confirmCopy } from '#lib/copy/confirm';
  import { formatUsd } from '#lib/money';
  import { mandate } from './mandate.svelte';
  import { useMoneyHome, useConfirm } from './query';
  let { size = 'md', sentence = true, onstop, onresume }:
    { size?: 'md' | 'kill'; sentence?: boolean; onstop: () => Promise<unknown>; onresume: () => Promise<unknown> } = $props();
  let stopOpen = $state(false);
  let resumeOpen = $state(false);
  const money = useMoneyHome(() => stopOpen || resumeOpen);
  const plural = (n: number, noun: string) => `${n} ${noun}${n === 1 ? '' : 's'}`;
  const spent = $derived(money.data ? formatUsd(money.data.spent_today) : null);
  const budget = $derived(money.data?.budget_today ? formatUsd(money.data.budget_today) : null);
  const stopServer = useConfirm('stop', () => stopOpen);
  const resumeServer = useConfirm('resume', () => resumeOpen);
  const fromServer = (b: { kind: string; title: string; body: string; back_out: string; confirm: string }) =>
    ({ kind: b.kind, title: b.title, body: b.body, backOut: b.back_out, confirm: b.confirm });
  const stop = $derived(stopServer.data ? fromServer(stopServer.data)
    : confirmCopy('stop', { running: plural(mandate.running, 'running job'), queued: plural(mandate.queued, 'queued job'), spent }));
  const resume = $derived(resumeServer.data ? fromServer(resumeServer.data)
    : confirmCopy('resume', { queued: plural(mandate.queued, 'queued job'), spent, budget }));
</script>

<div class="kill" class:bar={size === 'kill'} data-component="KillSwitch">
  {#if sentence}<p class="sentence t-secondary">{mandate.sentence()}</p>{/if}
  {#if mandate.state === 'unknown'}
    <Button variant="destructive" {size} data-testid="kill-switch" unavailable="Cannot reach the core API" onclick={() => {}}>Stop everything</Button>
  {:else if mandate.state === 'stopping'}
    <Button variant="destructive" {size} data-testid="kill-switch" pending pendingLabel="Stopping..." onclick={() => {}}>Stop everything</Button>
  {:else if mandate.state === 'budget'}
    <Button variant="neutral" {size} data-testid="kill-switch" onclick={() => goto('/research/platform/settings#daily-budget')}>Raise budget</Button>
  {:else if mandate.state === 'paused'}
    <Button variant="primary" {size} allowWhilePaused data-testid="kill-switch" onclick={() => (resumeOpen = true)}>Resume</Button>
  {:else}
    <Button variant="destructive" {size} data-testid="kill-switch" data-tip="Emergency stop: cancels running work. To let it finish, pause from Controls instead." onclick={() => (stopOpen = true)}>Stop everything</Button>
  {/if}
</div>

<ConfirmDialog bind:open={stopOpen} key="stop" kind={stop.kind} title={stop.title} body={stop.body} backOut={stop.backOut} confirm={stop.confirm}
  variant="destructive-solid" pendingLabel="Stopping..." onconfirm={onstop} />
<ConfirmDialog bind:open={resumeOpen} key="resume" kind={resume.kind} title={resume.title} body={resume.body} backOut={resume.backOut} confirm={resume.confirm}
  variant="primary" pendingLabel="Resuming..." onconfirm={onresume} />

<style>
  .kill { display: flex; align-items: center; gap: var(--size-3); min-width: 0; }
  .kill.bar { justify-content: space-between; width: 100%; }
  .kill.bar :global(.btn-wrap) { width: auto; }
  .sentence { color: var(--fg); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .kill.bar .sentence { white-space: normal; }
</style>
