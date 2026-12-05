<!-- Holdings with no wallet chosen (PLAN-v3 1b place 2): a small page that asks for a wallet address, or offers the
     demo wallet's Holdings as a sample (/wallet/sample; its address never reaches the browser). Signed in, it offers
     the visitor's own wallet first. A Squads pasted here opens its check-up, which belongs to Holdings too. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { app } from '$lib/state/app.svelte';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import { short } from '$lib/format';
  import { SAMPLE_ONLY, keep, looksLikeAddress, pastedHref, readsAddresses, sampleAddresses } from '$lib/checkup';
  import { SAMPLE_WALLET, hasSampleWallet } from '$lib/holdings';

  let addr = $state('');
  let bad = $state(false);
  let going = $state(false);
  let field: HTMLInputElement;
  const live = $derived(readsAddresses(app.mode));
  const sample = $derived(hasSampleWallet(app.mode));
  const sq = $derived(sampleAddresses(app.mode).squads);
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
    if (to) goto(keep(to));
  }
</script>

<svelte:head><meta name="robots" content="noindex" /></svelte:head>

<PublicFrame title="Holdings · Mandate">
  <Screen title="Holdings" sample={false} verdict="Whose holdings should Mandate look at?" sub="Paste a wallet address. Mandate lists its largest holdings, each with its call and the warning signs to watch, the worst first.">
    <form class="paste" novalidate aria-label="Look at a wallet's holdings" onsubmit={submit}>
      <label for="waddr">Wallet address</label>
      <div class="row">
        <input id="waddr" name="a" bind:this={field} bind:value={addr} autocomplete="off" spellcheck="false" placeholder="Paste a wallet address" aria-invalid={bad ? 'true' : undefined} aria-describedby={bad ? 'waddr-hint waddr-err' : 'waddr-hint'} oninput={() => bad && looksLikeAddress(addr.trim()) && (bad = false)} />
        {#if bad}<p class="err" id="waddr-err" role="alert"><Icon name="alert" />That is not a whole address. A Solana address is 32 to 44 letters and numbers. Check it was copied whole.</p>{/if}
        <button class="btn lg" type="submit" disabled={going}><Icon name="wallet" />Show its holdings</button>
      </div>
      <p class="hint" class:off={!live} id="waddr-hint" aria-live="polite">{!live ? (app.mode?.snapshot ? SAMPLE_ONLY.snapshotField : SAMPLE_ONLY.field) : bad ? '' : 'A Squads address opens its check-up instead.'}</p>
      {#if mine || sample || sq}
        <p class="or">
          {#if mine}<a href={keep(`/wallet/${encodeURIComponent(mine)}`)}><Icon name="wallet" />Your wallet, {short(mine)}</a>{/if}
          {#if sample}<a href={keep(`/wallet/${SAMPLE_WALLET}`)}><Icon name="wallet" />See a sample wallet</a>{/if}
          {#if sq}<a href={keep(`/checkup?a=${encodeURIComponent(sq)}`)}><Icon name="shield" />See the sample Squads</a>{/if}
        </p>
      {/if}
      <p class="safe"><Icon name="shield" />Mandate only looks at what is public on Solana and CoinGecko. You do not sign in, and it never asks for a key.</p>
    </form>
  </Screen>
</PublicFrame>

<style>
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
