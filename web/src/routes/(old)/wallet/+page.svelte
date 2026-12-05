<!-- Wallets with no wallet chosen: one field, Wallet address, and the button Show this wallet's coins, then the Keep a
     wallet here card. Signed in, it lists the wallet you signed in with. A Squads pasted here opens its check-up. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { app } from '$lib/state/app.svelte';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import { short } from '$lib/format';
  import { NOT_READING, looksLikeAddress, pastedHref, readsAddresses } from '$lib/checkup';

  let addr = $state('');
  let bad = $state(false);
  let going = $state(false);
  let field: HTMLInputElement;
  const live = $derived(readsAddresses(app.mode));
  const mine = $derived(app.signedIn ? app.wallet : null);

  onMount(() => {
    if (matchMedia('(min-width: 1024px)').matches) field?.focus({ preventScroll: true });
  });
  async function submit(e: SubmitEvent) {
    e.preventDefault();
    const v = addr.trim();
    if (!looksLikeAddress(v)) {
      bad = true;
      field.focus();
      return;
    }
    bad = false;
    going = true;
    const to = await pastedHref(v);
    going = false;
    if (to) goto(to);
  }
</script>

<svelte:head><meta name="robots" content="noindex" /></svelte:head>

<PublicFrame title="Wallets · Mandate">
  <Screen title="Wallets" verdict="See the coins in a wallet." sub="Each coin opens its coin page, with Mandate's note on it.">
    <form class="paste" novalidate aria-label="Show a wallet's coins" onsubmit={submit}>
      <label for="waddr">Wallet address</label>
      <div class="row">
        <input id="waddr" name="a" bind:this={field} bind:value={addr} autocomplete="off" spellcheck="false" placeholder="Paste a Solana wallet address" aria-invalid={bad ? 'true' : undefined} aria-describedby={bad ? 'waddr-hint waddr-err' : 'waddr-hint'} oninput={() => bad && looksLikeAddress(addr.trim()) && (bad = false)} />
        {#if bad}<p class="err" id="waddr-err" role="alert"><Icon name="alert" />That is not a whole address. A Solana address is 32 to 44 letters and numbers. Check it was copied whole.</p>{/if}
        <button class="btn lg" type="submit" disabled={going}><Icon name="wallet" />Show this wallet's coins</button>
      </div>
      <p class="hint" class:off={!live} id="waddr-hint" aria-live="polite">{!live ? NOT_READING.field : bad ? '' : 'Any wallet works. Mandate only looks at what is public on Solana.'}</p>
      {#if mine}<p class="or">Your wallet: <a href={`/wallet/${encodeURIComponent(mine)}`}><Icon name="wallet" />{short(mine)}</a></p>{/if}
      <p class="safe"><Icon name="shield" />You do not sign in, and Mandate never asks for a key.</p>
    </form>
    {#if !app.signedIn}
      <section class="sheet keep" aria-label="Keep a wallet"><div class="pad band">
        <span><b>Keep a wallet here.</b> <span class="muted">Sign in, and Mandate keeps a note on the largest coins in your wallet and shows what changed since your last visit. You sign a message, not a transaction.</span></span>
        <button class="btn alt" onclick={() => app.openSignIn('choose')}><Icon name="wallet" />Sign in</button>
      </div></section>
    {/if}
  </Screen>
</PublicFrame>

<style>
  .keep { max-width: 720px; margin-top: var(--s4); }
  .band { display: flex; gap: 16px; align-items: center; flex-wrap: wrap; justify-content: space-between; }
  .paste { background: var(--field); border-radius: var(--r-xl); box-shadow: var(--sh-card); padding: 20px 22px; display: grid; gap: 10px; max-width: 720px; }
  .paste label { font-weight: 600; font-size: 14px; }
  .paste .row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 10px; }
  .paste input { height: 52px; border-radius: 12px; border: 1px solid var(--edge); background: var(--field); color: var(--ink); padding: 0 16px; font-family: var(--f-machine); font-size: 15px; min-width: 0; }
  .paste input::placeholder { font-family: var(--f-form); color: var(--ink-faint); }
  .paste input:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  .paste input[aria-invalid='true'] { border-color: var(--stamp); box-shadow: 0 0 0 1px var(--stamp); }
  .paste :global(.btn.lg) { height: 52px; padding: 0 22px; font-size: 16px; }
  .paste .row .btn { grid-column: 2; grid-row: 1; }
  .paste .row .err { grid-column: 1; grid-row: 2; }
  .paste .hint { font-size: 13px; color: var(--ink-soft); margin: 0; }
  .paste .hint:empty { display: none; }
  .paste .hint.off { color: var(--ink); font-weight: 600; }
  .paste .err { color: var(--stamp); font-size: 14px; display: flex; gap: 6px; align-items: flex-start; margin: 0; }
  .paste .err :global(svg) { width: 15px; height: 15px; flex: none; margin-top: 3px; }
  .paste .or { font-size: 14px; display: flex; flex-wrap: wrap; gap: 4px 14px; margin: 0; }
  .paste .or a { color: var(--accent-ink); font-weight: 600; display: inline-flex; gap: 5px; align-items: center; }
  .paste .or a :global(svg) { width: 14px; height: 14px; }
  .paste .safe { font-size: 13px; color: var(--ink-faint); display: flex; gap: 6px; align-items: center; margin: 0; }
  .paste .safe :global(svg) { width: 14px; height: 14px; flex: none; }
  @media (pointer: coarse) { .paste .or a { min-height: 44px; } }
  @media (max-width: 1023px) {
    .paste { padding: 16px; }
    .paste .row { grid-template-columns: minmax(0, 1fr); }
    .paste .row .btn, .paste .row .err { grid-column: 1; grid-row: auto; }
    .paste input { font-size: 14px; }
  }
</style>
