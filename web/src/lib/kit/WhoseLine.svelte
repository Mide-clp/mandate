<!-- Whose coins a page shows (HANDOFF 15.3): one line under the bar, with a hairline under it: the wallet glyph, the
     page's words and the wallet ("Trading GkR2…2Lq8"), then Change, which opens the wallet menu. On a checked wallet's
     own page, signed in, also Name it or Rename (15.4). "Your" only when the wallet in view is the signed-in one. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { tick } from 'svelte';
  import { app } from '$lib/state/app.svelte';
  import { view } from '$lib/state/view.svelte';
  import { short } from '$lib/format';
  import { goto } from '$app/navigation';
  import Icon from './Icon.svelte';
  import RemoveWallet from './RemoveWallet.svelte';

  /** before: the page's words before the wallet; after: what follows it (a date); address: the wallet, else the one in view. */
  let { before = '', after, address, naming = false }: { before?: string; after?: Snippet; address?: string | null; naming?: boolean } = $props();
  const a = $derived(address ?? view.address);
  const own = $derived(!!a && a === app.wallet);
  const label = $derived(own ? 'Your wallet' : view.label(a) || 'Wallet');
  const canName = $derived(naming && app.signedIn && !!a && !own);
  const named = $derived(!!view.label(a));
  // a wallet this person checked can be removed from their wallets; their own signed-in wallet never
  const canRemove = $derived(naming && !!a && !own && view.checked.some((c) => c.address === a));
  let removing = $state(false);

  let editing = $state(false);
  let name = $state('');
  let busy = $state(false);
  let said = $state('');
  let input: HTMLInputElement | undefined = $state();
  async function edit() {
    removing = false;
    name = view.label(a);
    editing = true;
    said = '';
    await tick();
    input?.focus();
  }
  async function save(e: Event) {
    e.preventDefault();
    if (!a || busy) return;
    busy = true;
    said = await view.save(a, name.trim().slice(0, 24));
    busy = false;
    if (!said) editing = false;
  }
  async function unname() {
    if (!a || busy) return;
    busy = true;
    said = await view.save(a, '');
    busy = false;
    if (!said) editing = false;
  }
  function change(e: MouseEvent) {
    e.stopPropagation();
    view.menu = true;
  }
</script>

{#if a}
  <div class="whose">
    <p>
      <span class="gl"><Icon name="wallet" /></span>
      <span class="t">{before}{before ? ' ' : ''}<b>{label}</b> <span class="mono">{short(a)}</span>{@render after?.()}</span>
      <span class="acts">
        {#if canName && !editing}<button class="lk" onclick={edit}>{named ? 'Rename' : 'Name it'}</button>{/if}
        <button class="lk" onclick={change}>Change</button>
        {#if canRemove && !removing}<button class="lk" onclick={() => ((removing = true), (editing = false))}>Remove from my wallets</button>{/if}
      </span>
    </p>
    {#if editing}
      <form class="field nm" onsubmit={save}>
        <input bind:this={input} bind:value={name} maxlength="24" aria-label="A name for this wallet" placeholder="A name, like Trading or Cold" />
        <button class="btn go" disabled={busy || !name.trim()}>{busy ? 'Saving…' : 'Save'}</button>
        {#if named}<button class="btn" type="button" disabled={busy} onclick={unname}>Remove the name</button>{/if}
        <button class="btn" type="button" onclick={() => (editing = false)}>Cancel</button>
      </form>
      <p class="hint">Only you see it. It shows in the wallet menu and on every page about this wallet.</p>
    {/if}
    {#if removing && a}<div class="rmw"><RemoveWallet address={a} onclose={() => (removing = false)} ondone={() => goto('/')} /></div>{/if}
    {#if said}<p class="err" role="alert">{said}</p>{/if}
  </div>
{/if}

<style>
  .whose { border-bottom: 1px solid var(--rule); padding: 0 0 12px; margin-bottom: 20px; }
  .whose > p { display: flex; align-items: baseline; gap: 8px; flex-wrap: wrap; color: var(--ink-2); font-size: 14.5px; }
  .whose .gl { display: inline-flex; color: var(--ink-3); align-self: center; }
  .whose .t { min-width: 0; }
  .whose .t b { font-weight: 600; color: var(--ink); }
  .whose .mono { font-size: 13px; }
  .whose .acts { display: inline-flex; gap: 16px; margin-left: 8px; }
  .lk { background: none; border: 0; padding: 0; font: inherit; color: var(--ink); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .nm { display: flex; gap: 8px; flex-wrap: wrap; max-width: 640px; margin-top: 12px; }
  .nm input { flex: 1 1 220px; min-width: 0; }
  .rmw { max-width: 520px; margin-top: 12px; }
  .hint { color: var(--ink-3); font-size: 13px; margin-top: 8px; }
  .err { color: var(--red); margin-top: 8px; }
  @media (max-width: 860px) {
    .whose > p { display: block; }
    .whose .gl { display: inline-flex; vertical-align: -3px; margin-right: 6px; }
    .whose .acts { display: flex; margin: 8px 0 0; }
  }
</style>
