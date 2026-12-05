<!--
  ModeSwitch: an app's paper or live switch in its Settings segment (D32; the MW brief 6 and 13; FRONTEND 7.8). It reads
  the app's own GET /{app}/api/policy/mode (the mode, since when, the switch's progress and every guard), its wallet
  (GET /{app}/api/live/wallet) and its gate report (GET /{app}/api/policy/gate), and saving never writes the setting:
  it calls the app's PUT /{app}/api/policy/mode, and the app writes the key once its switch has finished.
  Paper to live: unavailable with the first failing guard while any fails, every guard listed; the dialog's kind line
  reads GOING LIVE · REAL MONEY, its body names the wallet (short form) and balance, the cap, the report hash and what
  happens to the paper book; the word live must be typed; Cancel has focus; Enter never confirms; the write carries the
  app's confirm token ({app}.live). Live to paper: always available, with the open live positions sold at once (the
  default) or left to the head trader.
  Props: app, field (the schema field). Hooks: [data-component="ModeSwitch"], [data-mode], [data-guard], [data-dialog].
-->
<script lang="ts">
  import { AlertDialog } from 'bits-ui';
  import { MediaQuery } from 'svelte/reactivity';
  import { createQuery, useQueryClient } from '@tanstack/svelte-query';
  import { toast } from 'svelte-sonner';
  import Button from '#lib/components/Button.svelte';
  import Skeleton from '#lib/components/Skeleton.svelte';
  import { apiFetch, ApiError } from '#lib/api/fetch';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';
  import type { SegmentField } from '#lib/api/platform-settings';

  type Guard = { name: string; ok: boolean; reason?: string };
  type ModeStatus = { mode: 'paper' | 'live'; epoch_id: number; since: string; switch: { id: number; direction: string; state: string; error: string | null } | null; guards: Guard[] };
  type Wallet = { address: string | null; balance_sol: number | null; cap_sol: number | null; reserve_sol: number | null };
  type Gate = { report_hash?: string | null; approval?: { report_hash: string | null } | null };

  let { app, field }: { app: string; field: SegmentField } = $props();
  const qc = useQueryClient();
  const base = $derived(`/${app}/api`);
  const modeQ = createQuery(() => ({ queryKey: ['app-mode', app], queryFn: () => apiFetch<ModeStatus>(`${base}/policy/mode`), refetchInterval: 15_000 }));
  const walletQ = createQuery(() => ({ queryKey: ['app-wallet', app], queryFn: () => apiFetch<Wallet>(`${base}/live/wallet`), refetchInterval: 60_000 }));
  const gateQ = createQuery(() => ({ queryKey: ['app-gate', app], queryFn: () => apiFetch<Gate>(`${base}/policy/gate`), refetchInterval: 300_000 }));
  const refresh = () => Promise.all([qc.invalidateQueries({ queryKey: ['app-mode', app] }), qc.invalidateQueries({ queryKey: ['platform-settings', app, 'values'] })]);

  const GUARD: Record<string, string> = {
    gate: 'The gate report passes', approval: 'Your written approval for that report', confirm: 'A typed confirm', kill_switch: 'The kill switch is off',
    executor: 'The executor is healthy', wallet: 'The wallet is funded inside the cap', dry_run: 'The dry run passed', no_switch_running: 'No switch is running', mode: 'The desk is on paper',
  };
  const STATE: Record<string, string> = {
    requested: 'checking the guards', closing_paper: 'selling the open paper positions on paper', archiving: 'archiving the paper record',
    live_halted: 'live, halted', draining: 'closing the live positions', sealing: 'archiving the live record', paper: 'back on paper', rolled_back: 'rolled back to paper',
  };
  const day = (iso: string | null | undefined) => {
    if (!iso) return 'n/a';
    const d = new Date(iso);
    return Number.isNaN(d.getTime()) ? 'n/a' : new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' }).format(d);
  };
  const sol = (n: number | null | undefined) => (n === null || n === undefined ? 'n/a' : `${n.toFixed(3)} SOL`);
  const short = (a: string | null | undefined) => (!a ? 'not created yet' : a.length <= 10 ? a : `${a.slice(0, 4)}..${a.slice(-4)}`);

  const st = $derived(modeQ.data ?? null);
  const live = $derived(st?.mode === 'live');
  const running = $derived(!!st?.switch && !['live_halted', 'paper', 'rolled_back'].includes(st.switch.state));
  // The typed confirm is the dialog's own; it never blocks opening it.
  const blocking = $derived((st?.guards ?? []).filter((g) => !g.ok && g.name !== 'confirm'));
  const firstFail = $derived(blocking[0] ?? null);
  const reportHash = $derived(gateQ.data?.report_hash ?? gateQ.data?.approval?.report_hash ?? null);
  const label = (o: 'paper' | 'live') => field.options?.find((x) => x.value === o)?.label ?? (o === 'live' ? 'Live' : 'Paper');

  const desk = new MediaQuery('(width >= 1024px)', true);
  const nonce = $props.id();
  let liveOpen = $state(false);
  let paperOpen = $state(false);
  let typed = $state('');
  let choice = $state<'sell_now' | 'manage'>('sell_now');
  let busy = $state(false);
  let error = $state<string | null>(null);
  $effect(() => { if (!liveOpen && !paperOpen) { typed = ''; error = null; busy = false; choice = 'sell_now'; return; } return shortcuts.block(); });
  const matches = $derived(typed.trim().toLowerCase() === 'live');
  const msg = (e: unknown) => (e instanceof ApiError ? e.message : 'Could not reach the desk. Check the connection and retry.');

  async function goLive() {
    if (!matches || busy) return;
    busy = true; error = null;
    try {
      const t = await apiFetch<{ token: string }>(`/api/confirm/${encodeURIComponent(`${app}.live`)}`);
      await apiFetch(`${base}/policy/mode`, { method: 'PUT', body: { mode: 'live', report_hash: reportHash, confirm: t.token } });
      liveOpen = false;
      await refresh();
      toast('The switch to live has started. The live book opens empty and halted; resume it on the desk when ready.');
    } catch (e) { error = `The desk refused this: ${msg(e)}`; } finally { busy = false; }
  }
  async function goPaper() {
    if (busy) return;
    busy = true; error = null;
    try {
      await apiFetch(`${base}/policy/mode`, { method: 'PUT', body: { mode: 'paper', live_positions: choice } });
      paperOpen = false;
      await refresh();
      toast(choice === 'sell_now' ? 'Back to paper: the live positions are being sold now.' : 'Back to paper: the head trader manages the live positions out; no new risk.');
    } catch (e) { error = `The desk refused this: ${msg(e)}`; } finally { busy = false; }
  }
  const enter = (e: KeyboardEvent) => { if (e.key === 'Enter') e.preventDefault(); };
</script>

<div class="mode" data-component="ModeSwitch" data-mode={st?.mode ?? 'unknown'}>
  {#if modeQ.isError}
    <p class="t-secondary err" role="alert">The desk's mode could not be read: {msg(modeQ.error)}</p>
  {:else if !st}
    <Skeleton lines={2} />
  {:else}
    <p class="t-body now" data-mode-now><b>{label(st.mode)}</b> since {day(st.since)}{#if st.switch && running}<span class="t-secondary muted"> · switching: {STATE[st.switch.state] ?? st.switch.state}</span>{/if}</p>
    {#if st.switch?.error}<p class="t-caption err" role="status" data-switch-error>The last switch stopped: {st.switch.error}</p>{/if}
    {#if live}
      <Button variant="neutral" data-switch="paper" unavailable={running ? 'A switch is running.' : undefined} onclick={() => (paperOpen = true)}>Switch to paper</Button>
    {:else}
      <Button variant="destructive" data-switch="live" unavailable={running ? 'A switch is running.' : firstFail ? (firstFail.reason ?? GUARD[firstFail.name] ?? firstFail.name) : undefined} onclick={() => (liveOpen = true)}>Switch to live</Button>
      {#if firstFail}<p class="t-caption muted why" data-first-guard={firstFail.name}>Unavailable: {firstFail.reason ?? GUARD[firstFail.name] ?? firstFail.name}.</p>{/if}
      <ul class="guards" aria-label="What going live needs">
        {#each st.guards as g (g.name)}
          <li data-guard={g.name} data-ok={g.ok ? 'true' : 'false'}><span class="mark" aria-hidden="true">{g.ok ? 'met' : 'not yet'}</span><span>{GUARD[g.name] ?? g.name}{#if !g.ok && g.reason}<span class="muted">: {g.reason}</span>{/if}</span></li>
        {/each}
      </ul>
    {/if}
  {/if}
</div>

<AlertDialog.Root bind:open={liveOpen}>
  <AlertDialog.Portal>
    <AlertDialog.Overlay class="confirm-scrim" />
    <AlertDialog.Content class="confirm-dialog" data-dialog="mode-live" data-state={busy ? 'pending' : error ? 'error' : 'open'} data-hand={desk.current ? undefined : 'true'}
      onOpenAutoFocus={(e) => { e.preventDefault(); (document.querySelector('[data-dialog="mode-live"] [data-role="back-out"]') as HTMLElement | null)?.focus(); }}
      onkeydown={enter}>
      <p class="t-label kind danger">GOING LIVE · REAL MONEY</p>
      <AlertDialog.Title class="t-heading">Switch Meme Desk to live trading?</AlertDialog.Title>
      <AlertDialog.Description class="t-body">Real orders from the desk wallet {short(walletQ.data?.address)}, which holds {sol(walletQ.data?.balance_sol)}, under a cap of {sol(walletQ.data?.cap_sol)} plus a reserve of {sol(walletQ.data?.reserve_sol)}. Paper limits carry over. Open paper positions will be sold on paper and the paper record archived; the live book starts empty and halted.</AlertDialog.Description>
      <dl class="rows">
        <div class="r"><dt class="t-label">Wallet</dt><dd class="t-data" data-row="wallet" title={walletQ.data?.address ?? undefined}>{short(walletQ.data?.address)} · {sol(walletQ.data?.balance_sol)}</dd></div>
        <div class="r"><dt class="t-label">Cap</dt><dd class="t-data" data-row="cap">{sol(walletQ.data?.cap_sol)}</dd></div>
        <div class="r"><dt class="t-label">Report</dt><dd class="t-data" data-row="report" title={reportHash ?? undefined}>{reportHash ? reportHash.slice(0, 16) : 'none'}</dd></div>
      </dl>
      <div class="field">
        <label class="t-label lab" for={`${nonce}-live`}>Type live to confirm</label>
        <input id={`${nonce}-live`} class="inp" type="text" autocomplete="off" spellcheck="false" data-role="confirm-field" bind:value={typed} onkeydown={enter} />
      </div>
      {#if error}<p class="t-caption err" role="status">{error}</p>{/if}
      <div class="buttons">
        <AlertDialog.Cancel>
          {#snippet child({ props })}<Button {...props} size={desk.current ? 'md' : 'lg'} data-role="back-out">Cancel</Button>{/snippet}
        </AlertDialog.Cancel>
        <Button data-role="confirm" size={desk.current ? 'md' : 'lg'} variant="destructive-solid" allowWhilePaused pending={busy} pendingLabel="Switching..."
          unavailable={matches ? undefined : 'Type live to enable.'} onclick={goLive}>Switch to live</Button>
      </div>
    </AlertDialog.Content>
  </AlertDialog.Portal>
</AlertDialog.Root>

<AlertDialog.Root bind:open={paperOpen}>
  <AlertDialog.Portal>
    <AlertDialog.Overlay class="confirm-scrim" />
    <AlertDialog.Content class="confirm-dialog" data-dialog="mode-paper" data-state={busy ? 'pending' : error ? 'error' : 'open'} data-hand={desk.current ? undefined : 'true'}
      onOpenAutoFocus={(e) => { e.preventDefault(); (document.querySelector('[data-dialog="mode-paper"] [data-role="back-out"]') as HTMLElement | null)?.focus(); }}
      onkeydown={enter}>
      <p class="t-label kind">BACK TO PAPER</p>
      <AlertDialog.Title class="t-heading">Switch Meme Desk back to paper?</AlertDialog.Title>
      <AlertDialog.Description class="t-body">No live buy, add or re-entry is sent from now. The live record is archived when its last position closes, and a new, empty paper book opens.</AlertDialog.Description>
      <fieldset class="choice">
        <legend class="t-label lab">The open live positions</legend>
        <label><input type="radio" name={`${nonce}-lp`} value="sell_now" bind:group={choice} data-choice="sell_now" /> Sell them now</label>
        <label><input type="radio" name={`${nonce}-lp`} value="manage" bind:group={choice} data-choice="manage" /> Let the head trader manage them out</label>
      </fieldset>
      {#if error}<p class="t-caption err" role="status">{error}</p>{/if}
      <div class="buttons">
        <AlertDialog.Cancel>
          {#snippet child({ props })}<Button {...props} size={desk.current ? 'md' : 'lg'} data-role="back-out">Cancel</Button>{/snippet}
        </AlertDialog.Cancel>
        <Button data-role="confirm" size={desk.current ? 'md' : 'lg'} variant="primary" allowWhilePaused pending={busy} pendingLabel="Switching..." onclick={goPaper}>Switch to paper</Button>
      </div>
    </AlertDialog.Content>
  </AlertDialog.Portal>
</AlertDialog.Root>

<style>
  .mode { display: grid; gap: var(--size-2); min-width: 0; width: 100%; justify-items: start; }
  .now, .why { margin: 0; }
  .now b { font-weight: 500; }
  .muted { color: var(--fg-muted); }
  .err { margin: 0; color: var(--fg-danger); }
  .guards { list-style: none; margin: 0; padding: 0; display: grid; gap: 2px; font-size: var(--text-secondary); }
  .guards li { display: flex; gap: var(--size-2); }
  .guards .mark { min-width: 7ch; color: var(--fg-muted); }
  .guards li[data-ok='true'] .mark { color: var(--fg); }
  .kind { margin: 0; color: var(--fg-muted); }
  .kind.danger { color: var(--fg-danger); }
  .rows { margin: var(--size-2) 0 0; display: grid; gap: 2px; }
  .rows .r { display: flex; justify-content: space-between; gap: var(--size-3); }
  .rows dt { color: var(--fg-muted); }
  .rows dd { margin: 0; overflow-wrap: anywhere; }
  .field { display: grid; gap: var(--size-2); margin-top: var(--size-2); }
  .lab { color: var(--fg-muted); }
  .inp { width: 240px; max-width: 100%; height: var(--size-8); padding: 0; border: 0; border-bottom: 1px solid var(--border); background: transparent; color: var(--fg); font-family: var(--font-mono); font-size: var(--text-secondary); outline: none; }
  .inp:focus-visible { border-bottom: 2px solid var(--fg); outline: 2px solid var(--ring); outline-offset: 2px; }
  .choice { border: 0; margin: var(--size-2) 0 0; padding: 0; display: grid; gap: var(--size-1); }
  .choice label { display: flex; gap: var(--size-2); align-items: center; }
  .buttons { display: flex; justify-content: flex-end; gap: var(--size-2); margin-top: var(--size-2); }
</style>
