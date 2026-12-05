<!-- Squads with no address: one field, Squads address, and the button Check this Squads, which starts the check-up
     (/checkup?a=). A pasted wallet opens its coins instead; never a page that waits with nothing to check. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { app } from '$lib/state/app.svelte';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import { NOT_READING, looksLikeAddress, readsAddresses } from '$lib/checkup';
  import { whatIs } from '$lib/lookup';

  let addr = $state('');
  let bad = $state(false);
  let going = $state(false);
  let field: HTMLInputElement;
  const live = $derived(readsAddresses(app.mode));
  const myTeam = $derived(app.signedIn ? (app.me?.teams?.[0] ?? null) : null);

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
    const r = await whatIs(v);
    going = false;
    if (r?.kind === 'wallet') goto(`/wallet/${encodeURIComponent(v)}`);
    else if (r && (r.kind === 'mint' || r.kind === 'coin')) goto(`/coin/${encodeURIComponent(r.id || v)}`);
    else goto(`/checkup?a=${encodeURIComponent(v)}`);
  }
</script>

<svelte:head><meta name="robots" content="noindex" /></svelte:head>

<PublicFrame title="Squads · Mandate">
  <Screen title="Squads check-up" verdict="Check your team's Squads." sub="Mandate checks who must sign, what is in the treasury, how long the stablecoins last and what two bad market days would have cost.">
    <form class="paste" novalidate aria-label="Check a Squads" onsubmit={submit}>
      <label for="saddr">Squads address</label>
      <div class="row">
        <input id="saddr" name="a" bind:this={field} bind:value={addr} autocomplete="off" spellcheck="false" placeholder="Paste your Squads address" aria-invalid={bad ? 'true' : undefined} aria-describedby={bad ? 'saddr-hint saddr-err' : 'saddr-hint'} oninput={() => bad && looksLikeAddress(addr.trim()) && (bad = false)} />
        {#if bad}<p class="err" id="saddr-err" role="alert"><Icon name="alert" />That is not a whole address. A Solana address is 32 to 44 letters and numbers. Check it was copied whole.</p>{/if}
        <button class="btn lg" type="submit" disabled={going}><Icon name="vault" />Check this Squads</button>
      </div>
      <p class="hint" class:off={!live} id="saddr-hint" aria-live="polite">{!live ? NOT_READING.field : bad ? '' : "In the Squads app it is under Settings. The treasury's own address works too."}</p>
      {#if myTeam}<p class="or">Your team: <a href={`/t/${myTeam.id}`}><Icon name="vault" />{myTeam.name}</a></p>{/if}
      <p class="safe"><Icon name="shield" />You do not sign in, and Mandate never asks for a key. Mandate only ever proposes; a person approves in Squads.</p>
    </form>
    <section class="sheet after" aria-label="After the check-up"><div class="bar"><span>After the check-up</span></div><div class="asknext">
      <p><b>Check it every hour.</b> <span class="muted">Sign in as a member, choose your rules, and Mandate checks them every hour. When a rule breaks, the agent proposes a fix in Squads for your signers.</span></p>
      <p><b>See its coins.</b> <span class="muted">Each coin in the treasury opens its coin page: the facts, the case for and against, and what would prove it wrong.</span></p>
    </div></section>
    <p class="faint" style="font-size:13px;margin-top:var(--s4)">Times are UTC · Data by CoinGecko API</p>
  </Screen>
</PublicFrame>

<style>
  .after { max-width: 720px; margin-top: var(--s4); }
  .asknext { padding: 6px 18px 14px; display: grid; gap: 10px; }
  .asknext p { margin: 0; line-height: 1.5; }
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
