<!--
  MyWallets: the user's own addresses in the meme app's Settings segment, closing the "My wallets" section after
  its reader settings. From the meme app's own GET /meme/api/my-wallets, which needs the sign-in for every read: signed
  out it shows nothing but a sign-in button. Signed in: each address with its label and how much of its history is
  read, the pinned sweep address offered first, an add form (address and label), rename and remove (remove asks
  first). The addresses live in the meme app's own table, never as a setting, and are never given to the AI. The My
  wallets screen in the meme app shows the analytics.
-->
<script lang="ts">
  import { createQuery, useQueryClient } from '@tanstack/svelte-query';
  import { toast } from 'svelte-sonner';
  import Button from '#lib/components/Button.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import Skeleton from '#lib/components/Skeleton.svelte';
  import { apiFetch, ApiError } from '#lib/api/fetch';
  import { session } from '#lib/api/session.svelte';

  type Progress = { listed: number; read: number; done: boolean; pct: number; start: boolean };
  type Addr = { id: number; address: string; label: string; source: 'operator' | 'sweep'; explorer_url: string; balance_sol: number | null; progress: Progress };
  type List = { wallets: Addr[]; offer: { address: string; label: string } | null };

  const qc = useQueryClient();
  const listQ = createQuery(() => ({ queryKey: ['meme-my-wallets'], queryFn: () => apiFetch<List>('/meme/api/my-wallets'), retry: false }));
  const status = $derived(listQ.error instanceof ApiError ? listQ.error.status : null);
  const rows = $derived(listQ.data?.wallets ?? []);
  const refresh = () => qc.invalidateQueries({ queryKey: ['meme-my-wallets'] });
  const message = (e: unknown) => (e instanceof ApiError ? e.message : 'Could not save. Check the connection and retry.');
  const nonce = $props.id();

  let address = $state('');
  let label = $state('');
  let busy = $state(false);
  let error = $state('');
  async function add(a: string, l: string, source: 'operator' | 'sweep' = 'operator') {
    error = '';
    if (!a.trim() || !l.trim()) { error = 'Paste the address and give it a label.'; return; }
    busy = true;
    try {
      await apiFetch('/meme/api/my-wallets', { method: 'POST', body: { address: a.trim(), label: l.trim(), source } });
      address = ''; label = '';
      await refresh();
      toast(`Added ${l.trim()}. Meme Desk reads its history, newest first.`);
    } catch (e) { error = message(e); } finally { busy = false; }
  }
  let editing = $state<number | null>(null);
  let editTo = $state('');
  async function rename(w: Addr) {
    error = '';
    try { await apiFetch(`/meme/api/my-wallets/${w.id}`, { method: 'PATCH', body: { label: editTo } }); editing = null; await refresh(); }
    catch (e) { error = message(e); }
  }
  let removing = $state<Addr | null>(null);
  let confirmOpen = $state(false);
  async function remove() {
    if (!removing) return;
    const w = removing;
    await apiFetch(`/meme/api/my-wallets/${w.id}`, { method: 'DELETE' });
    await refresh();
    toast(`Removed ${w.label} and what was read for it.`);
    removing = null;
  }
  async function signIn() { if (await session.requestSignIn()) await refresh(); }
  const progress = (p: Progress) => (p.done ? 'history read in full' : p.listed ? `${p.read} of ${p.listed} read so far` : 'waiting for its first read');
</script>

<div class="group" data-group="meme-my-wallets" data-component="MyWallets">
  <div class="g-head">
    <h4 class="t-label g-title">Your addresses</h4>
    <p class="t-secondary muted">{rows.length ? `${rows.length} address${rows.length === 1 ? '' : 'es'}` : 'shown only when you are signed in'} · <a href="/meme/my-wallets" data-my-wallets-link>Open My wallets ›</a></p>
  </div>
  {#if status === 401 || status === 403}
    <p class="t-secondary" data-my-wallets-signin>Your addresses show only when you are signed in.</p>
    <div><Button size="sm" variant="primary" onclick={signIn}>Sign in</Button></div>
  {:else if listQ.isError}
    <p class="t-body err" role="alert">Meme Desk's addresses are not answering: {message(listQ.error)}</p>
  {:else if !listQ.data}
    <Skeleton lines={3} />
  {:else}
    {#if listQ.data.offer}
      {@const o = listQ.data.offer}
      <div class="row" data-my-offer>
        <div class="text"><span class="t-body name">Your sweep address</span><code class="addr">{o.address}</code></div>
        <div class="ctl"><Button size="sm" pending={busy} onclick={() => add(o.address, o.label, 'sweep')}>Add it first</Button></div>
      </div>
    {/if}
    {#each rows as w (w.id)}
      <div class="row" data-my-address={w.id}>
        <div class="text">
          {#if editing === w.id}
            <form class="inline" onsubmit={(e) => { e.preventDefault(); void rename(w); }}>
              <label class="t-caption" for={`${nonce}-r-${w.id}`}>Label</label>
              <input id={`${nonce}-r-${w.id}`} class="in" bind:value={editTo} maxlength="60" autocomplete="off" />
              <div class="acts"><Button size="sm" variant="neutral" onclick={() => (editing = null)}>Cancel</Button><Button size="sm" variant="primary" type="submit">Save</Button></div>
            </form>
          {:else}
            <span class="t-body name">{w.label}{w.source === 'sweep' ? ' (sweep)' : ''}</span>
          {/if}
          <code class="addr">{w.address}</code>
          <p class="t-caption muted">{progress(w.progress)}</p>
        </div>
        <div class="ctl acts">
          <Button size="sm" variant="neutral" onclick={() => { editing = w.id; editTo = w.label; }}>Rename</Button>
          <Button size="sm" variant="neutral" onclick={() => { removing = w; confirmOpen = true; }}>Remove</Button>
        </div>
      </div>
    {/each}
    <form class="add" data-my-add onsubmit={(e) => { e.preventDefault(); void add(address, label); }}>
      <label class="t-caption" for={`${nonce}-a`}>Address</label>
      <input id={`${nonce}-a`} class="in" bind:value={address} autocomplete="off" spellcheck="false" placeholder="a Solana address" />
      <label class="t-caption" for={`${nonce}-l`}>Label</label>
      <input id={`${nonce}-l`} class="in" bind:value={label} maxlength="60" autocomplete="off" placeholder="Main, Trading, Cold" />
      <div class="acts"><Button size="sm" variant="primary" type="submit" pending={busy} pendingLabel="Adding...">Add address</Button></div>
    </form>
    <p class="t-caption muted">Kept in Meme Desk's own table, shown in full only to you signed in, never given to the AI. Read only: nothing signs or sends.</p>
  {/if}
  {#if error}<p class="t-caption err" role="alert" data-my-error>{error}</p>{/if}
</div>

<ConfirmDialog bind:open={confirmOpen} key="my-wallet-remove" kind="MEME DESK" title={`Remove ${removing?.label ?? 'this address'}?`}
  body="Its transactions, ledger and positions read so far are deleted from Meme Desk. The address is untouched on chain."
  backOut="Keep it" confirm="Remove" pendingLabel="Removing..." onconfirm={remove} />

<style>
  .group { display: grid; gap: var(--size-2); min-width: 0; padding: var(--size-4); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--bg-app); scroll-margin-top: var(--size-8); }
  .g-head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: var(--size-1) var(--size-4); }
  .g-head p, .text p { margin: 0; }
  .g-title { margin: 0; }
  .muted { color: var(--fg-muted); }
  .row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--size-2) var(--size-6); padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); align-items: start; }
  @media (width < 1024px) { .row { grid-template-columns: minmax(0, 1fr); } }
  .text { display: grid; gap: 2px; min-width: 0; }
  .name { font-weight: 500; overflow-wrap: anywhere; }
  .addr { font-family: var(--font-mono); font-size: var(--text-caption, 12px); overflow-wrap: anywhere; word-break: break-all; }
  .ctl { display: flex; gap: var(--size-2); min-width: 0; }
  .add, .inline { display: grid; gap: var(--size-1); width: 100%; max-width: 520px; padding-top: var(--size-2); }
  .acts { display: flex; gap: var(--size-2); justify-content: flex-end; }
  .in { height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; min-width: 0; width: 100%; }
  .in:focus-visible { outline: 2px solid var(--ring); outline-offset: 1px; }
  @media (width < 1024px) { .in { height: var(--row-touch); } }
  .err { margin: 0; color: var(--fg-danger); }
</style>
