<!-- The top bar (56, white, a rule under it): mark and name; on a team, the team switcher, Needs you, messages and
     Stop; on the public pages the places (Coins, Record, then after a thin divider Wallets, Squads, Activity, How it
     works), a member's own team and, on every page but Home, the coin lookup; the theme everywhere; the wallet's short
     address, or Sign in for a visitor. -->
<script lang="ts">
  import { app } from '$lib/state/app.svelte';
  import type { TeamState } from '$lib/state/team.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Mark from '$lib/ui/Mark.svelte';
  import { short } from '$lib/format';
  import TeamMenu from './TeamMenu.svelte';
  import MessagesPane from './MessagesPane.svelte';
  import StopDialog from './StopDialog.svelte';
  import { page } from '$app/state';
  import { PLACES, placeOf } from './places';
  import TopLookup from './TopLookup.svelte';

  let { scope = 'public', team = null }: { scope?: 'team' | 'public' | 'account' | 'admin'; team?: TeamState | null } = $props();
  let menu = $state(false);
  let pane = $state(false);
  let stop = $state(false);
  const member = $derived(scope === 'team' && !!team?.canWrite);
  // First use: no rules yet, so no counts and nothing to stop.
  const fresh = $derived(!!team?.policy && team.policy.lines.length === 0);
  const home = $derived(scope === 'team' && team ? `/t/${team.id}` : '/');
  const cur = $derived(placeOf(page.url.pathname));
  const atHome = $derived(page.url.pathname === '/');
  // a signed-in member's own team, linked from the public shell (the team area keeps its own sidebar)
  const myTeam = $derived(app.signedIn ? (app.me?.teams?.[0] ?? null) : null);
  const needsHref = $derived(team ? `/t/${team.id}/cases` : '/');
</script>

<header class="top">
  <a class="mark" href={home} aria-label="Mandate, home"><Mark /><span>Mandate</span></a>
  {#if scope === 'team' && team}
    <button class="tbtn team" id="teambtn" aria-haspopup="menu" aria-expanded={menu} onclick={() => ((menu = !menu), (pane = false))}>
      {team.name}
      {#if team.treasury}<small>· {team.treasury.threshold} of {team.treasury.signers} sign</small>{/if}
      <Icon name="down" />
    </button>
  {:else if scope === 'admin'}
    <span class="tbtn team">Admin</span>
  {/if}
  {#if scope === 'public' || scope === 'account'}
    <!-- the places, the current one underlined in green; on the phone they are the tab bar -->
    <nav class="pnav" aria-label="Mandate">
      {#each PLACES as n, i (n.id)}{#if i && n.group !== PLACES[i - 1].group}<i class="pdiv" aria-hidden="true"></i>{/if}<a href={n.href} aria-current={cur === n.id ? 'page' : undefined}>{n.label}</a>{/each}
    </nav>
  {/if}
  <span class="sp"></span>
  {#if (scope === 'public' || scope === 'account') && myTeam}
    <a class="tbtn" href="/t/{myTeam.id}" aria-label="Your team, {myTeam.name}"><Icon name="vault" /><span class="lbl">{myTeam.name}</span></a>
  {/if}
  {#if member && team}
    {#if fresh}
      <a class="tbtn need" href="/t/{team.id}"><Icon name="pen" /><span class="lbl">Choose your rules</span></a>
    {:else}
      <a class="tbtn need" href={needsHref} aria-label="Needs you: {team.needs}"><span class="n">{team.needs}</span><span class="lbl">Needs you</span></a>
    {/if}
    <button class="tbtn" id="msgbtn" aria-label="Messages, {fresh ? 0 : team.unread} unread" aria-expanded={pane} onclick={() => ((pane = !pane), (menu = false))}><Icon name="bell" />{#if team.unread && !fresh}<span class="n">{team.unread}</span>{/if}</button>
  {/if}
  {#if (scope === 'public' || scope === 'account') && !atHome}<TopLookup />{/if}
  <button class="tbtn" id="themebtn" aria-label="Switch between light and dark" onclick={() => app.toggleTheme()}><Icon name={app.theme === 'night' ? 'sun' : 'moon'} /></button>
  {#if member && fresh}
    <button class="tbtn stop" aria-disabled="true" title="There is nothing to stop yet. This button works once you have a rule."><Icon name="stop" /><span class="lbl">Stop</span></button>
  {:else if member}
    <button class="tbtn stop" id="stopbtn" aria-label="Stop everything" onclick={() => (stop = true)}><Icon name="stop" /><span class="lbl">Stop</span></button>
  {/if}
  {#if app.signedIn && app.wallet}
    <a class="tbtn who" href="/account" aria-label="Your account, wallet {short(app.wallet)}"><Icon name="wallet" /><span class="addr">{short(app.wallet)}</span></a>
  {:else if app.loaded}
    <button class="tbtn" id="signbtn" style="font-weight:600" onclick={() => app.openSignIn()}><Icon name="wallet" /><span>Sign in</span></button>
  {/if}
</header>

{#if menu && team}<TeamMenu {team} onclose={() => (menu = false)} />{/if}
{#if pane && team}<MessagesPane {team} onclose={() => (pane = false)} />{/if}
{#if stop && team}<StopDialog {team} onclose={() => (stop = false)} />{/if}

<style>
  .pnav { display: flex; gap: 2px; margin-left: var(--s3); align-items: center; }
  .pnav .pdiv { width: 1px; height: 20px; background: var(--rule); margin: 0 8px; }
  @media (max-width: 1239px) { .pnav a { padding: 0 9px; } }
  .pnav a { height: 36px; padding: 0 12px; display: inline-flex; align-items: center; border-radius: var(--r-lg); text-decoration: none; font-weight: 500; color: var(--ink-soft); white-space: nowrap; }
  .pnav a:hover { background: var(--stock); color: var(--ink); }
  .pnav a[aria-current='page'] { color: var(--ink); font-weight: 600; box-shadow: inset 0 -2px 0 var(--accent); border-radius: 0; }
  @media (max-width: 1023px) { .pnav { display: none; } }
</style>
