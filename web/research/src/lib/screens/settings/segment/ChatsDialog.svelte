<!--
  ChatsDialog: the Chats group's two-button dialog (approve a chat, remove a chat) on Bits AlertDialog, in the same
  anatomy and surface as ConfirmDialog (kind label, the question, a short body, then back-out and confirm), with room
  for the choices the act needs (the role and the AI may read text switch, or the purge checkbox) between the body and
  the buttons. Outside click never closes; Enter at open activates the back-out. On confirm the button goes Pending and
  the dialog stays open until the writes answer; a refusal shows its sentence above the buttons.
  Props: open (bindable), key (data-dialog), kind, title, body, confirm, variant, pendingLabel, onconfirm (a promise),
  children (the choices).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { AlertDialog } from 'bits-ui';
  import { MediaQuery } from 'svelte/reactivity';
  import Button from '#lib/components/Button.svelte';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';

  let { open = $bindable(false), key, kind, title, body, confirm, backOut = 'Cancel', variant = 'primary', pendingLabel, onconfirm, children }: {
    open?: boolean; key: string; kind: string; title: string; body: string; confirm: string; backOut?: string;
    variant?: 'primary' | 'neutral' | 'destructive-solid'; pendingLabel: string; onconfirm: () => Promise<unknown>; children?: Snippet;
  } = $props();

  const desk = new MediaQuery('(width >= 1024px)', true);
  let busy = $state(false);
  let error = $state<string | null>(null);
  $effect(() => { if (!open) { error = null; busy = false; return; } return shortcuts.block(); });

  async function commit() {
    if (busy) return;
    busy = true; error = null;
    try { await onconfirm(); open = false; }
    catch (e) { error = (e as Error).message || 'Could not save. Check the connection and retry.'; }
    finally { busy = false; }
  }
</script>

<AlertDialog.Root bind:open>
  <AlertDialog.Portal>
    <AlertDialog.Overlay class="confirm-scrim" />
    <AlertDialog.Content class="confirm-dialog" data-dialog={key} data-state={busy ? 'pending' : error ? 'error' : 'open'} data-hand={desk.current ? undefined : 'true'}
      onOpenAutoFocus={(e) => { e.preventDefault(); (document.querySelector(`[data-dialog="${key}"] [data-role="back-out"]`) as HTMLElement | null)?.focus(); }}>
      <p class="t-label kind" class:danger={variant === 'destructive-solid'}>{kind}</p>
      <AlertDialog.Title class="t-heading">{title}</AlertDialog.Title>
      <AlertDialog.Description class="t-body">{body}</AlertDialog.Description>
      {#if children}<div class="choices">{@render children()}</div>{/if}
      {#if error}<p class="t-caption err" role="status">{error}</p>{/if}
      <div class="buttons">
        <AlertDialog.Cancel>
          {#snippet child({ props })}<Button {...props} size={desk.current ? 'md' : 'lg'} data-role="back-out">{backOut}</Button>{/snippet}
        </AlertDialog.Cancel>
        <Button data-role="confirm" size={desk.current ? 'md' : 'lg'} {variant} allowWhilePaused pending={busy} {pendingLabel} onclick={commit}>{confirm}</Button>
      </div>
    </AlertDialog.Content>
  </AlertDialog.Portal>
</AlertDialog.Root>

<style>
  .kind { margin: 0; color: var(--fg-muted); }
  .kind.danger { color: var(--fg-danger); }
  .choices { display: grid; gap: var(--size-3); padding: var(--size-3) 0; border-top: 1px solid var(--border-subtle); border-bottom: 1px solid var(--border-subtle); margin-top: var(--size-2); }
  .err { margin: 0; color: var(--fg-danger); }
  .buttons { display: flex; justify-content: flex-end; gap: var(--size-2); margin-top: var(--size-2); }
  :global(.confirm-dialog[data-hand="true"]) .buttons { flex-direction: column-reverse; }
  :global(.confirm-dialog[data-hand="true"]) .buttons :global(.btn-wrap), :global(.confirm-dialog[data-hand="true"]) .buttons :global(.btn) { width: 100%; }
</style>
