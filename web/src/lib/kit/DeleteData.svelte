<!-- Delete my data: the button and its confirmation, on More and in the wallet menu. Signed in only.
     Mandate deletes the person's sign-ins and list, and signs the person out.
     A team's rule changes and the notes on coins stay. -->
<script lang="ts">
  import { goto } from '$app/navigation';
  import { api, send, ApiError } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { view } from '$lib/state/view.svelte';
  import Dialog from './Dialog.svelte';

  /** button: draw the Delete my data button. Without it, the dialog opens when open is set (the wallet menu). */
  let { button = true, open: dlg = $bindable(false) }: { button?: boolean; open?: boolean } = $props();
  let busy = $state(false);
  let err = $state('');
  function open(e: MouseEvent) {
    e.stopPropagation();
    err = '';
    dlg = true;
  }
  async function deleteData() {
    busy = true;
    err = '';
    try {
      await api('/api/me', send('DELETE'));
      app.setWalletApp(null);
      view.enter(null);
      await app.refresh();
      dlg = false;
      goto('/');
    } catch (e) {
      err = e instanceof ApiError ? e.sentence : 'Mandate could not delete your data just now. Nothing was deleted. Try again.';
    }
    busy = false;
  }
</script>

{#if app.signedIn}
  {#if button}<button class="btn" onclick={open}>Delete my data</button>{/if}
  {#if dlg}
    <Dialog title="Delete your sign-ins and your list?" onclose={() => (dlg = false)}>
      <p class="muted">Mandate deletes your sign-ins and the coins on your list, and signs you out. Changes you made to a team's rules stay in that team's record. Notes on coins stay; they are not about you.</p>
      {#if err}<p class="err" role="alert">{err}</p>{/if}
      <div class="acts dacts"><button class="btn keep" onclick={() => (dlg = false)}>Keep them</button><button class="btn del" disabled={busy} onclick={deleteData}>{busy ? 'Deleting…' : 'Delete'}</button></div>
    </Dialog>
  {/if}
{/if}

<style>
  /* The dialog can open from the wallet menu in the top bar. These rules must win over the bar's button rules. */
  .dacts { display: flex; gap: 8px; flex-wrap: wrap; margin-top: 20px; }
  .dacts .btn { display: inline-flex; align-items: center; justify-content: center; height: 40px; padding: 0 16px; border-radius: var(--r); font: 600 15px var(--sans); cursor: pointer; width: auto; }
  .dacts .keep { background: var(--sheet); color: var(--ink); border: 1px solid var(--ink); }
  .dacts .del { background: var(--red-solid); color: #fff; border: 1px solid var(--red-solid); }
  .dacts .del:disabled { opacity: 0.6; cursor: default; }
  @media (max-width: 860px) {
    .dacts { flex-direction: column; }
    .dacts .btn { width: 100%; height: 48px; }
  }
</style>
