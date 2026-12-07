<!-- Delete my data: the button and its confirmation, the same on More and in the wallet menu. Signed in only. Mandate
     deletes the person's sign-ins and their list and signs them out; a team's rule changes and notes on coins stay. -->
<script lang="ts">
  import { goto } from '$app/navigation';
  import { api, send, ApiError } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { view } from '$lib/state/view.svelte';
  import Dialog from './Dialog.svelte';

  /** button: draw the Delete my data button; without it, the dialog opens when open is set (the wallet menu). */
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
      <div class="acts"><button class="btn" onclick={() => (dlg = false)}>Keep them</button><button class="btn" disabled={busy} onclick={deleteData}>Delete</button></div>
    </Dialog>
  {/if}
{/if}
