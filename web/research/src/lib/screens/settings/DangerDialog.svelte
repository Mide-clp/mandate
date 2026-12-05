<!--
  DangerDialog: the rung 4 confirmation (forms skill Danger Zone) on Bits AlertDialog: kind label DANGER ZONE in the
  danger hue, the question naming what is lost, a body of at most three sentences, then the typed field "TYPE {token}
  TO CONFIRM", focused at open. The confirm stays aria-disabled with "Type {token} to enable." until the trimmed text
  matches (case-insensitive when loose); Enter inside the field never closes or sends. Outside click never closes.
  Props: open (bindable), key, title, body, token, loose, confirm, pendingLabel, onconfirm (promise).
-->
<script lang="ts">
  import { AlertDialog } from 'bits-ui';
  import { MediaQuery } from 'svelte/reactivity';
  import Button from '#lib/components/Button.svelte';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';
  let { open = $bindable(false), key, title, body, token, loose = false, confirm, pendingLabel, onconfirm }: {
    open?: boolean; key: string; title: string; body: string; token: string; loose?: boolean; confirm: string; pendingLabel: string; onconfirm: () => Promise<unknown>;
  } = $props();
  const desk = new MediaQuery('(width >= 1024px)', true);
  const id = $props.id();
  let typed = $state('');
  let busy = $state(false);
  let error = $state<string | null>(null);
  const matches = $derived(loose ? typed.trim().toLowerCase() === token.toLowerCase() : typed.trim() === token);
  $effect(() => { if (!open) { typed = ''; error = null; busy = false; return; } return shortcuts.block(); });
  async function commit() {
    if (!matches || busy) return;
    busy = true; error = null;
    try { await onconfirm(); open = false; } catch (e) { error = `The API rejected this: ${(e as Error).message}.`; } finally { busy = false; }
  }
</script>

<AlertDialog.Root bind:open>
  <AlertDialog.Portal>
    <AlertDialog.Overlay class="confirm-scrim" />
    <AlertDialog.Content class="confirm-dialog" data-dialog={key} data-state={busy ? 'pending' : error ? 'error' : 'open'} data-hand={desk.current ? undefined : 'true'}
      onOpenAutoFocus={(e) => { e.preventDefault(); document.getElementById(`${id}-f`)?.focus(); }}>
      <p class="t-label kind">DANGER ZONE</p>
      <AlertDialog.Title class="t-heading">{title}</AlertDialog.Title>
      <AlertDialog.Description class="t-body">{body}</AlertDialog.Description>
      <div class="field">
        <label class="t-label lab" for={`${id}-f`}>Type {token} to confirm</label>
        <input id={`${id}-f`} class="inp" type="text" autocomplete="off" spellcheck="false" data-role="confirm-field" bind:value={typed}
          onkeydown={(e) => { if (e.key === 'Enter') e.preventDefault(); }} />
      </div>
      {#if error}<p class="t-caption err" role="status">{error}</p>{/if}
      <div class="buttons">
        <AlertDialog.Cancel>
          {#snippet child({ props })}<Button {...props} size={desk.current ? 'md' : 'lg'} data-role="back-out">Cancel</Button>{/snippet}
        </AlertDialog.Cancel>
        <Button data-role="confirm" size={desk.current ? 'md' : 'lg'} variant="destructive-solid" allowWhilePaused pending={busy} {pendingLabel}
          unavailable={matches ? undefined : `Type ${token} to enable.`} onclick={commit}>{confirm}</Button>
      </div>
    </AlertDialog.Content>
  </AlertDialog.Portal>
</AlertDialog.Root>

<style>
  .kind { margin: 0; color: var(--fg-danger); }
  .field { display: grid; gap: var(--size-2); margin-top: var(--size-2); }
  .lab { color: var(--fg-muted); }
  .inp { width: 240px; max-width: 100%; height: var(--size-8); padding: 0; border: 0; border-bottom: 1px solid var(--border); background: transparent; color: var(--fg); font-family: var(--font-mono); font-size: var(--text-secondary); outline: none; }
  .inp:focus-visible { border-bottom: 2px solid var(--fg); outline: 2px solid var(--ring); outline-offset: 2px; }
  .err { color: var(--fg-danger); margin: 0; }
  .buttons { display: flex; justify-content: flex-end; gap: var(--size-2); margin-top: var(--size-2); }
</style>
