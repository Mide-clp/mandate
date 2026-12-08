<!-- The wallet switcher at the right of the top bar, on desk and phone (HANDOFF 15). It says whose coins the places
     show and opens any other. Signed in, the menu lists Your wallet, the wallets checked (newest first, with value,
     how many coins need the person and when), the Squads teams the wallet is a member of, a field to check another
     wallet, and Sign out. Signed out, the wallets checked in this browser, the field, and Sign in. The menu shows only
     values already read: opening it never starts a read. Picking a wallet opens its wallet page. -->
<script lang="ts">
  import { tick } from 'svelte';
  import { goto, afterNavigate } from '$app/navigation';
  import { api, send } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { view } from '$lib/state/view.svelte';
  import { myTeams, type TeamAt } from '$lib/squads/team';
  import { looksLikeAddress } from '$lib/checkup';
  import { lookupHref } from '$lib/lookup';
  import { day, short, usd } from '$lib/format';
  import Icon from './Icon.svelte';
  import RemoveWallet from './RemoveWallet.svelte';
  import DeleteData from './DeleteData.svelte';
  import RemoveSquads from '$lib/squads/RemoveSquads.svelte';
  import { mine as mySquads, gradeLine, type MySquad } from '$lib/squads/mine.svelte';

  let { phone = false }: { phone?: boolean } = $props();
  let deleting = $state(false);
  let adding = $state(false);
  let addr = $state('');
  let bad = $state('');
  let checking = $state(false);
  let field: HTMLInputElement | undefined = $state();
  let control: HTMLButtonElement | undefined = $state();
  let teams = $state<TeamAt[]>([]);
  // the bar draws two controls (desk and phone); only the one on screen opens
  let mine = $state(false);
  const open = $derived(view.menu && mine);
  afterNavigate(() => close(false));
  $effect(() => {
    if (!app.signedIn) return void (teams = []);
    view.read();
    mySquads.load();
    myTeams().then((t) => (teams = t), () => {});
  });
  // Change on a page opens the menu: the control on screen takes it
  $effect(() => {
    if (view.menu && !mine && control && control.offsetParent) mine = true;
    if (!view.menu) mine = false;
  });

  // one row a wallet, keyed by its address; never the signed-in wallet, which has its own row
  // a Squads' vault is that team's treasury, not a wallet the person checked: it is listed under Your Squads only
  const vaults = $derived(new Set([...mySquads.list.map((s) => s.vault), ...view.teams.map((t) => t.vault ?? ''), ...teams.map((t) => t.treasury.vault ?? '')].filter(Boolean)));
  const others = $derived(view.checked.filter((c, i, all) => c.address !== app.wallet && !vaults.has(c.address) && all.findIndex((x) => x.address === c.address) === i));
  const here = $derived(view.address);
  // Your Squads: the saved ones and the ones the wallet is a member of, with the newest check-up; then any team that
  // keeps rules on Mandate the list does not have yet
  type SquadsRow = { key: string; multisig: string; name: string; small: string; s: MySquad | null };
  const kept = $derived(
    view.teams.length ? view.teams : teams.map((t) => ({ id: t.id, name: t.name, multisig: t.treasury.multisig, vault_total_usd: null, line: '' }))
  );
  const squads = $derived<SquadsRow[]>([
    ...mySquads.shown.map((s) => ({
      key: s.multisig,
      multisig: s.multisig,
      name: s.name,
      small: [s.vault_total_usd != null ? `${usd(s.vault_total_usd)} in the treasury` : '', s.line, gradeLine(s)].filter(Boolean).join(' · '),
      s
    })),
    ...kept
      .filter((t) => !mySquads.of(t.multisig))
      .map((t) => ({
        key: t.multisig,
        multisig: t.multisig,
        name: t.name,
        small: [t.vault_total_usd != null ? `${usd(t.vault_total_usd)} in the treasury` : '', t.line].filter(Boolean).join(' · '),
        s: null
      }))
  ]);
  // one saved Squads' name field
  let sNaming = $state<string | null>(null);
  async function renameSquads(s: MySquad) {
    rowMenu = null;
    removing = null;
    naming = null;
    sNaming = s.multisig;
    newName = s.name;
    nameSaid = '';
    await tick();
    nameField?.focus();
  }
  async function saveSquadsName(e: Event) {
    e.preventDefault();
    if (!sNaming || saving) return;
    saving = true;
    nameSaid = await mySquads.save(sNaming, newName.trim().slice(0, 24));
    saving = false;
    if (!nameSaid) sNaming = null;
  }
  // signed in, the control names the signed-in wallet; the wallet in view is said by the line on the page (15.1)
  const shown = $derived(app.signedIn ? app.wallet : here);
  const name = $derived(app.signedIn ? 'Your wallet' : here ? view.label(here) || 'Wallet' : 'Wallets');
  const noYear = (iso: string) => day(iso).replace(/ \d{4}$/, '');
  // core names an unnamed Squads "Squads 5xyh…7MfK"; the row already prints the address, so that name is dropped
  const given = (n: string | null | undefined) => (!n || /^Squads \S+(…|\.\.\.)\S+$/.test(n.trim()) ? '' : n.trim());
  const needs = (n: number | null | undefined) => (n == null ? '' : n === 0 ? 'No coin needs you' : `${n} ${n === 1 ? 'coin needs' : 'coins need'} you`);
  function said(total: number | null | undefined, n: number | null | undefined, at?: string) {
    // with no value there was no review either: the needs part waits for a read
    const known = total != null;
    const parts = known ? [total === 0 ? '$0' : total != null ? usd(total) : '', needs(n)] : ['Not read yet'];
    if (at) parts.push(`checked ${noYear(at)}`);
    return parts.filter(Boolean).join(' · ');
  }

  // one checked wallet's small menu (Rename, Remove), its name field, or its removal confirmation
  let rowMenu = $state<string | null>(null);
  let naming = $state<string | null>(null);
  let removing = $state<string | null>(null);
  let newName = $state('');
  let nameSaid = $state('');
  let saving = $state(false);
  let nameField: HTMLInputElement | undefined = $state();
  function rowOpen(e: MouseEvent, a: string) {
    e.stopPropagation();
    rowMenu = rowMenu === a ? null : a;
  }
  async function rename(a: string) {
    rowMenu = null;
    removing = null;
    sNaming = null;
    naming = a;
    newName = view.label(a);
    nameSaid = '';
    await tick();
    nameField?.focus();
  }
  async function saveName(e: Event) {
    e.preventDefault();
    if (!naming || saving) return;
    saving = true;
    nameSaid = await view.save(naming, newName.trim().slice(0, 24));
    saving = false;
    if (!nameSaid) naming = null;
  }
  function askRemove(a: string) {
    rowMenu = null;
    naming = null;
    sNaming = null;
    removing = a;
  }

  async function close(focus = true) {
    if (!view.menu) return;
    view.menu = false;
    rowMenu = naming = removing = sNaming = null;
    adding = false;
    addingSq = false;
    bad = '';
    if (focus) {
      await tick();
      control?.focus();
    }
  }
  function toggle(e: MouseEvent) {
    e.stopPropagation();
    if (open) return close();
    mine = true;
    view.menu = true;
  }
  function pick(address: string | null) {
    view.enter(address);
    close(false);
    goto(address ? `/wallet/${encodeURIComponent(address)}` : '/');
  }
  // Check a Squads: its own field, which opens the check-up and keeps the Squads in Your Squads
  let addingSq = $state(false);
  let sqAddr = $state('');
  let sqBad = $state('');
  let sqField: HTMLInputElement | undefined = $state();
  async function anotherSquads() {
    addingSq = true;
    adding = false;
    await tick();
    sqField?.focus();
  }
  function checkSquads(e: Event) {
    e.preventDefault();
    const a = sqAddr.trim();
    if (!looksLikeAddress(a)) return void (sqBad = 'That is not a Solana address. It is 32 to 44 letters and numbers.');
    sqBad = '';
    sqAddr = '';
    mySquads.keep(a);
    close(false);
    goto(`/check/${encodeURIComponent(a)}`);
  }
  async function another() {
    addingSq = false;
    adding = true;
    await tick();
    field?.focus();
  }
  async function check(e: Event) {
    e.preventDefault();
    const a = addr.trim();
    if (!looksLikeAddress(a)) return void (bad = 'That is not a Solana address. It is 32 to 44 letters and numbers.');
    bad = '';
    checking = true;
    // a Squads or a coin pasted here opens its own page, as the field at the top does
    const href = await lookupHref(a).catch(() => null);
    checking = false;
    addr = '';
    close(false);
    goto(href ?? `/wallet/${encodeURIComponent(a)}`);
  }
  async function signOut() {
    close(false);
    await api('/auth/signout', send('POST')).catch(() => {});
    app.setWalletApp(null);
    view.enter(null);
    await app.refresh();
    goto('/');
  }
  function signIn() {
    close(false);
    app.openSignIn();
  }
</script>

<svelte:window onclick={() => open && close(false)} onkeydown={(e) => e.key === 'Escape' && open && close()} />
{#if !app.loaded}
  <span class="signin wait" class:phone aria-hidden="true"></span>
{:else}
  <span class="menu sw-menu" class:open class:phone>
    <button bind:this={control} class="sw" class:signin={!phone} class:ph={phone} aria-haspopup="true" aria-expanded={open} aria-label="{name}{shown ? ' ' + short(shown) : ''}: change wallet" onclick={toggle}>
      <span class="gl"><Icon name="wallet" /></span>{#if !phone || shown}<span class="w" class:own={app.signedIn}>{name}</span>{/if}{#if shown}<span class="mono">{short(shown)}</span>{/if}<span class="cv"><Icon name="down" /></span>
    </button>
    {#if open}
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
      <div class="pop" role="dialog" aria-label="Wallets" tabindex="-1" onclick={(e) => e.stopPropagation()}>
        {#if phone}<p class="sheet-t">Wallets</p>{/if}
        {#if app.signedIn}
          <p class="hd">Signed in</p>
          <a href="/" class="row" class:on={view.mine} aria-current={view.mine ? 'true' : undefined} onclick={(e) => (e.preventDefault(), pick(null))}>
            <b>Your wallet <span class="mono">{short(app.wallet)}</span></b>{#if view.mine}<span class="tick"><Icon name="check" /></span>{/if}
            {#if view.own && said(view.own.total_usd, view.own.need_you)}<small>{said(view.own.total_usd, view.own.need_you)}</small>{/if}
          </a>
        {/if}
        {#if others.length}
          <p class="hd">{app.signedIn ? 'Wallets you have checked' : 'Wallets checked in this browser'}</p>
          {#each others as c (c.address)}
            <div class="rw">
              <a href="/wallet/{encodeURIComponent(c.address)}" class="row" class:on={here === c.address} aria-current={here === c.address ? 'true' : undefined} onclick={(e) => (e.preventDefault(), pick(c.address))}>
                <b>{c.label || 'Wallet'} <span class="mono">{short(c.address)}</span></b>{#if here === c.address}<span class="tick"><Icon name="check" /></span>{/if}
                <small>{said(c.total_usd, c.need_you, c.at)}</small>
              </a>
              <span class="menu rmenu" class:open={rowMenu === c.address}>
                <button class="dots" aria-haspopup="true" aria-expanded={rowMenu === c.address} aria-label="More for {c.label || short(c.address)}" onclick={(e) => rowOpen(e, c.address)}><Icon name="more" /></button>
                {#if rowMenu === c.address}
                  <span class="rpop" role="menu">
                    {#if app.signedIn}<button role="menuitem" onclick={() => rename(c.address)}>Rename</button>{/if}
                    <button role="menuitem" class="del" onclick={() => askRemove(c.address)}>Remove</button>
                  </span>
                {/if}
              </span>
            </div>
            {#if naming === c.address}
              <form class="field nm" onsubmit={saveName}>
                <input bind:this={nameField} bind:value={newName} maxlength="24" aria-label="A name for this wallet" placeholder="A name, like Trading" />
                <button class="btn go" disabled={saving || !newName.trim()}>{saving ? 'Saving…' : 'Save'}</button>
                <button class="btn" type="button" onclick={() => (naming = null)}>Cancel</button>
              </form>
              {#if nameSaid}<p class="bad" role="alert">{nameSaid}</p>{/if}
            {/if}
            {#if removing === c.address}<RemoveWallet address={c.address} onclose={() => (removing = null)} />{/if}
          {/each}
        {/if}
        {#if app.signedIn && squads.length}
          <p class="hd">Your Squads</p>
          {#each squads as t (t.key)}
            {@const k = 's:' + t.multisig}
            <div class="rw">
              <a href="/check/{encodeURIComponent(t.multisig)}" class="row" onclick={() => close(false)}>
                <b>{given(t.name) || 'Squads'} <span class="mono">{short(t.multisig)}</span></b>
                {#if t.small}<small>{t.small}</small>{/if}
              </a>
              {#if t.s}
                {@const s = t.s}
                <span class="menu rmenu" class:open={rowMenu === k}>
                  <button class="dots" aria-haspopup="true" aria-expanded={rowMenu === k} aria-label="More for {t.name || short(t.multisig)}" onclick={(e) => rowOpen(e, k)}><Icon name="more" /></button>
                  {#if rowMenu === k}
                    <span class="rpop" role="menu">
                      <button role="menuitem" onclick={() => renameSquads(s)}>Rename</button>
                      <button role="menuitem" class:del={!s.member} onclick={() => askRemove(k)}>{s.member ? 'Hide from my list' : 'Remove'}</button>
                    </span>
                  {/if}
                </span>
              {/if}
            </div>
            {#if sNaming === t.multisig}
              <form class="field nm" onsubmit={saveSquadsName}>
                <input bind:this={nameField} bind:value={newName} maxlength="24" aria-label="A name for this Squads" placeholder="A name, like Treasury" />
                <button class="btn go" disabled={saving}>{saving ? 'Saving…' : 'Save'}</button>
                <button class="btn" type="button" onclick={() => (sNaming = null)}>Cancel</button>
              </form>
              {#if nameSaid}<p class="bad" role="alert">{nameSaid}</p>{/if}
            {/if}
            {#if removing === k && t.s}<RemoveSquads s={t.s} onclose={() => (removing = null)} />{/if}
          {/each}
        {/if}
        {#if app.signedIn && mySquads.hiddenOnes.length}<a class="row hidl" href="/check" onclick={() => close(false)}>Show hidden Squads ({mySquads.hiddenOnes.length})</a>{/if}
        <div class="addw" class:first={!app.signedIn && !others.length}>
          {#if adding}
            <form class="field" onsubmit={check}>
              <input bind:this={field} bind:value={addr} aria-label="A wallet address" placeholder="A wallet address" autocomplete="off" spellcheck="false" />
              <button class="btn go" disabled={checking}>{checking ? 'Checking…' : 'Check'}</button>
            </form>
            {#if bad}<p class="bad" role="alert">{bad}</p>{/if}
          {:else}
            <button class="row act" onclick={another}><Icon name="plus" />{others.length || app.signedIn ? 'Check another wallet' : 'Check a wallet'}</button>
          {/if}
          {#if addingSq}
            <form class="field" onsubmit={checkSquads}>
              <input bind:this={sqField} bind:value={sqAddr} aria-label="A Squads address" placeholder="A Squads address" autocomplete="off" spellcheck="false" />
              <button class="btn go">Check</button>
            </form>
            {#if sqBad}<p class="bad" role="alert">{sqBad}</p>{/if}
          {:else}
            <button class="row act" onclick={anotherSquads}><Icon name="people" />Check a Squads</button>
          {/if}
        </div>
        <div class="foot">
          {#if app.signedIn}
            <button class="row out" onclick={signOut}>Sign out</button>
            <button class="row out dd" onclick={() => ((deleting = true), close(false))}>Delete my data</button>
          {:else}
            <p class="kept">{others.length ? 'Kept in this browser only. Sign in to keep them with your wallet and give them names.' : 'Sign in to see your own wallet and your Squads teams here.'}</p>
            <button class="btn go in" onclick={signIn}>Sign in</button>
          {/if}
        </div>
      </div>
    {/if}
  </span>
{/if}
{#if deleting}<DeleteData button={false} bind:open={deleting} />{/if}

<style>
  .signin.wait { display: inline-block; width: 72px; border-color: transparent; }
  .signin.wait.phone { display: none; }
  .sw { display: inline-flex; align-items: center; gap: 8px; }
  .sw .w, .sw .mono { white-space: nowrap; }
  .sw .mono { font-size: 13px; }
  .sw .gl, .sw .cv { display: inline-flex; }
  /* HANDOFF 15.1: "Your wallet" from 1361 px; below, the glyph and address; from 861 to 1040 the address only */
  @media (max-width: 1360px) { .sw:not(.ph) .w.own { display: none; } }
  @media (min-width: 861px) and (max-width: 1040px) { .sw:not(.ph) .gl { display: none; } .sw:not(.ph) .w { display: none; } }
  .sw-menu .pop { display: block; width: 360px; max-height: min(72vh, 600px); overflow-y: auto; padding: 8px; }
  .hd { font: 600 12px/1 var(--sans); letter-spacing: 0.08em; text-transform: uppercase; color: var(--ink-3); padding: 12px 12px 6px; }
  .pop .row { display: grid; grid-template-columns: 1fr auto; gap: 3px 12px; place-items: baseline start; width: 100%; height: auto; padding: 10px 12px; border: 0; background: none; border-radius: var(--r); color: var(--ink); text-align: left; font: inherit; text-decoration: none; cursor: pointer; }
  .pop .row:hover { background: var(--sunk); }
  .pop .row.on { background: var(--sunk); box-shadow: inset 3px 0 0 var(--ink); }
  .pop .row b { font-weight: 600; }
  .pop .row b .mono { font: 400 13px var(--mono); color: var(--ink-2); margin-left: 4px; }
  .pop .row .tick { justify-self: end; display: inline-flex; }
  .pop .row small { grid-column: 1 / -1; color: var(--ink-3); font-size: 13px; justify-self: stretch; min-width: 0; overflow-wrap: anywhere; }
  .pop .row b { min-width: 0; overflow-wrap: anywhere; }
  .pop .row.act { display: flex; gap: 8px; align-items: center; color: var(--green, var(--ink)); font-weight: 600; }
  .pop .row.out { display: block; font-weight: 500; }
  .pop .row.hidl { display: block; font-size: 13.5px; color: var(--ink-2); text-decoration: underline; text-underline-offset: 3px; }
  .pop .row.dd { color: var(--red); }
  .rw { position: relative; }
  .rw .row { padding-right: 48px; }
  .rmenu { position: absolute; top: 6px; right: 4px; }
  .dots { display: inline-flex; align-items: center; justify-content: center; width: 36px; height: 36px; border: 0; background: none; border-radius: var(--r); color: var(--ink-2); cursor: pointer; }
  .dots:hover, .rmenu.open .dots { background: var(--sunk); color: var(--ink); }
  .rpop { position: absolute; right: 0; top: 38px; z-index: 2; display: grid; min-width: 140px; padding: 4px; background: var(--sheet); border: 1px solid var(--rule); border-radius: var(--r); box-shadow: 0 4px 16px rgb(0 0 0 / 0.12); }
  .rpop button { text-align: left; padding: 8px 12px; border: 0; background: none; border-radius: var(--r); font: inherit; color: var(--ink); cursor: pointer; }
  .rpop button:hover { background: var(--sunk); }
  .rpop .del { color: var(--red); }
  .nm { display: flex; gap: 8px; padding: 4px 4px 8px; }
  .nm input { flex: 1; min-width: 0; }
  .addw.first { border-top: 0; margin-top: 0; padding-top: 0; }
  .addw { border-top: 1px solid var(--rule); margin-top: 8px; padding-top: 6px; }
  .addw .field { display: flex; gap: 8px; padding: 6px 4px; }
  .addw .field input { flex: 1; min-width: 0; }
  .bad { color: var(--red); font-size: 14px; padding: 0 8px 6px; }
  .foot { border-top: 1px solid var(--rule); margin-top: 6px; padding-top: 6px; }
  .kept { color: var(--ink-3); font-size: 13px; padding: 8px 12px; }
  .pop .btn.in { background: var(--green); color: var(--on-green); border: 1px solid var(--green); border-radius: var(--r); font-weight: 600; display: flex; align-items: center; justify-content: center; width: calc(100% - 20px); height: 40px; margin: 4px 10px 8px; padding: 0 16px; }
  .sw-menu.phone .pop .btn.in { height: 48px; }
  .sheet-t { font: 600 16px var(--sans); padding: 8px 12px 0; }
  /* on the phone the menu is a sheet from the bottom, the full width */
  .sw-menu.phone { position: static; }
  .sw-menu.phone .pop { position: fixed; left: 0; right: 0; bottom: calc(60px + env(safe-area-inset-bottom)); top: auto; width: auto; max-height: calc(100vh - 60px - var(--bar) - 16px); z-index: 40; border-radius: var(--r-lg) var(--r-lg) 0 0; padding: 8px 8px 12px; border-bottom: 0; }
  @media (min-width: 861px) { .sw-menu.phone, .sw.ph { display: none; } }
  .sw.ph { width: auto; min-width: 40px; height: 40px; padding: 0 6px; display: inline-flex; align-items: center; gap: 6px; border: 0; background: none; color: var(--ink); border-radius: var(--r); }
  .sw.ph .w, .sw.ph .cv { display: none; }
</style>
