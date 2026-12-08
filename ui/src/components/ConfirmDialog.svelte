<!--
  ConfirmDialog: the one confirmation dialog, on Bits AlertDialog, at all widths.
  It is a card (bg.popover, radius.card, shadow.dialog) over the scrim, with no blur.
  Contents, from top to bottom:
    the kind label in the label role (fg.danger for Stop everything and Danger zone, in any case);
    the title, as a question that names the money;
    a body of three sentences or fewer;
    optional consequence rows (rung 3);
    an error line for the form, above the buttons;
    the back-out button (neutral, focused at open) and the confirm button.
  There is no form and no submit button. Thus Enter at open activates the back-out and sends nothing.
  A click outside does not close the dialog.
  On confirm, the button goes to Pending and the dialog stays open until the response.
  The stop and resume dialogs enter at 0 ms, with the scrim opaque on frame 1.
  On hand, the dialog is a bottom sheet with stacked lg buttons.
  On hand, a destructive confirm is aria-disabled for its first 400 ms.
  Props: open (bindable), key (data-dialog), kind, title, body, rows ({ label, value }[]), warning (one line below
  the body, with a warning glyph, for what the operator must think about before confirming; not a block), backOut,
  confirm, variant (destructive-solid | primary | neutral), pendingLabel, onconfirm (returns a promise).
  If the promise rejects, the dialog shows errorFor(error). By default, this is the message of the error as one sentence.
  Thus the server of an app can send the words that its users read.
  Hooks: [data-confirm-warning].
-->
<script lang="ts">
  import { AlertDialog } from 'bits-ui';
  import { MediaQuery } from 'svelte/reactivity';
  import Button from './Button.svelte';
  import Glyph from './Glyph.svelte';
  import { ui } from '../context/ui.svelte';

  /** The words of the error as one sentence (one full stop at the end), or a plain line when the error has no words. */
  const sentenceOf = (e: unknown): string => {
    const m = (e instanceof Error ? e.message : typeof e === 'string' ? e : '').trim().replace(/[.\s]+$/, '');
    return m ? `${m[0].toUpperCase()}${m.slice(1)}.` : 'That did not go through. Try again.';
  };

  let { open = $bindable(false), key, kind, title, body, rows = [], warning, backOut = 'Cancel', confirm, variant = 'destructive-solid', pendingLabel, onconfirm, errorFor = sentenceOf }: {
    open?: boolean; key: string; kind: string; title: string; body: string; rows?: { label: string; value: string }[]; warning?: string; backOut?: string;
    confirm: string; variant?: 'destructive-solid' | 'primary' | 'neutral'; pendingLabel: string; onconfirm: () => Promise<unknown>;
    errorFor?: (e: unknown) => string;
  } = $props();

  const desk = new MediaQuery('(width >= 1024px)', true);
  let busy = $state(false);
  let error = $state<string | null>(null);
  let guard = $state(false);
  const instant = $derived(key === 'stop' || key === 'resume');
  const danger = $derived(['STOP EVERYTHING', 'DANGER ZONE'].includes(kind.toUpperCase()));

  $effect(() => {
    if (!open) { error = null; busy = false; return; }
    const offBlock = ui.block();
    if (desk.current || variant !== 'destructive-solid') return offBlock;
    guard = true;
    const t = setTimeout(() => { guard = false; }, 400);
    return () => { clearTimeout(t); offBlock(); };
  });

  async function commit() {
    if (busy || guard) return;
    busy = true; error = null;
    try { await onconfirm(); open = false; }
    catch (e) { error = (e as { cancelled?: boolean }).cancelled ? null : errorFor(e); }
    finally { busy = false; }
  }
</script>

<AlertDialog.Root bind:open>
  <AlertDialog.Portal>
    <AlertDialog.Overlay class="confirm-scrim" data-instant={instant ? 'true' : undefined} />
    <AlertDialog.Content class="confirm-dialog" data-dialog={key} data-state={busy ? 'pending' : error ? 'error' : 'open'} data-instant={instant ? 'true' : undefined}
      data-hand={desk.current ? undefined : 'true'} data-motion="enter exit"
      onOpenAutoFocus={(e) => { e.preventDefault(); (document.querySelector(`[data-dialog="${key}"] [data-role="back-out"]`) as HTMLElement | null)?.focus(); }}>
      <p class="t-label kind" class:danger>{kind}</p>
      <AlertDialog.Title class="t-heading">{title}</AlertDialog.Title>
      <AlertDialog.Description class="t-body body">{body}</AlertDialog.Description>
      {#if warning}
        <p class="warning t-secondary" data-confirm-warning><Glyph name="triangle-alert" /><span>{warning}</span></p>
      {/if}
      {#if rows.length}
        <dl class="rows">
          {#each rows as r (r.label)}<div class="r"><dt class="t-label">{r.label}</dt><dd class="t-data">{r.value}</dd></div>{/each}
        </dl>
      {/if}
      {#if error}
        <p class="error t-caption" role="status">{error} <button type="button" class="retry" onclick={commit}>Retry</button></p>
      {/if}
      <div class="buttons">
        <AlertDialog.Cancel>
          {#snippet child({ props })}<Button {...props} size={desk.current ? 'md' : 'lg'} data-role="back-out">{backOut}</Button>{/snippet}
        </AlertDialog.Cancel>
        <Button data-role="confirm" size={desk.current ? 'md' : 'lg'} {variant} allowWhilePaused pending={busy} {pendingLabel}
          unavailable={guard ? 'Available in a moment, so the tap that opened this cannot also confirm it.' : undefined} onclick={commit}>{confirm}</Button>
      </div>
    </AlertDialog.Content>
  </AlertDialog.Portal>
</AlertDialog.Root>

<style>
  :global(.confirm-scrim) { position: fixed; inset: 0; z-index: var(--z-dialog); background: var(--scrim); animation: dim-in var(--motion-dim) var(--ease-enter) both; }
  :global(.confirm-scrim[data-instant="true"]) { animation: none; }
  :global(.confirm-dialog) { position: fixed; z-index: var(--z-dialog); left: 50%; top: 20vh; transform: translateX(-50%); width: min(440px, calc(100vw - 32px)); display: grid; gap: var(--size-2); padding: var(--size-5); border-radius: var(--radius-card, var(--radius-lg)); border: 1px solid var(--border-subtle); background: var(--bg-popover); box-shadow: var(--shadow-dialog, var(--shadow-ambient)); animation: dialog-in var(--motion-enter) var(--ease-enter) both; }
  :global(.confirm-dialog[data-instant="true"]) { animation: none; }
  :global(.confirm-dialog[data-hand="true"]) { top: auto; bottom: 0; left: 0; transform: none; width: 100%; border-radius: var(--radius-lg) var(--radius-lg) 0 0; padding-bottom: calc(var(--space-inset) + env(safe-area-inset-bottom)); }
  .kind { color: var(--fg-muted); }
  .kind.danger { color: var(--fg-danger); }
  :global(.confirm-dialog .body) { color: var(--fg-muted); }
  .rows { display: grid; margin: var(--size-1) 0 0; padding: var(--size-1) var(--size-3); border-radius: var(--radius-control, var(--radius-md)); background: var(--bg-muted, var(--bg-subtle)); }
  .r { display: flex; justify-content: space-between; align-items: center; min-height: var(--row-data); }
  .r + .r { border-top: 1px solid var(--border-subtle); }
  dt { color: var(--fg-muted); }
  .error { color: var(--fg-danger); }
  .warning { display: flex; align-items: baseline; gap: var(--size-2); margin: 0; padding: var(--size-2) var(--size-3); border-radius: var(--radius-control, var(--radius-md)); background: var(--bg-warning-subtle); color: var(--fg-warning-strong); font-weight: 500; text-wrap: pretty; }
  .warning :global(.glyph) { align-self: center; }
  .retry { color: inherit; text-decoration: underline; text-decoration-thickness: 1px; text-underline-offset: 2px; cursor: pointer; }
  .buttons { display: flex; justify-content: flex-end; gap: var(--size-2); margin-top: var(--size-3); }
  :global(.confirm-dialog[data-hand="true"]) .buttons { flex-direction: column-reverse; }
  :global(.confirm-dialog[data-hand="true"]) .buttons :global(.btn-wrap), :global(.confirm-dialog[data-hand="true"]) .buttons :global(.btn) { width: 100%; }
</style>
