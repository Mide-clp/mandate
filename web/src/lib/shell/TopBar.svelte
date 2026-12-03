<!-- The top bar (56, white, a rule under it): mark and name; on a team, the team switcher, Needs you, messages and
     Stop; Guide and the theme everywhere; the wallet's short address, or Sign in for a visitor. -->
<script lang="ts">
  import { app } from '$lib/state/app.svelte';
  import type { TeamState } from '$lib/state/team.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import Mark from '$lib/ui/Mark.svelte';
  import { short } from '$lib/format';
  import TeamMenu from './TeamMenu.svelte';
  import MessagesPane from './MessagesPane.svelte';
  import StopDialog from './StopDialog.svelte';

  let { scope = 'public', team = null }: { scope?: 'team' | 'public' | 'account' | 'admin'; team?: TeamState | null } = $props();
  let menu = $state(false);
  let pane = $state(false);
  let stop = $state(false);
  const member = $derived(scope === 'team' && !!team?.canWrite);
  // First use: no rules yet, so no counts and nothing to stop.
  const fresh = $derived(!!team?.policy && team.policy.lines.length === 0);
  const home = $derived(scope === 'team' && team ? `/t/${team.id}` : '/');
  const needsHref = $derived(team ? `/t/${team.id}/cases` : '/');
</script>

<header class="top">
  <a class="mark" href={home} aria-label="Mandate, home"><Mark /><span>Mandate</span></a>
  {#if scope === 'team' && team}
    <button class="tbtn team" id="teambtn" aria-haspopup="menu" aria-expanded={menu} onclick={() => ((menu = !menu), (pane = false))}>
      {team.isDemo && !member ? 'Demo team' : team.name}
      {#if team.treasury}<small>{team.treasury.threshold} of {team.treasury.signers}</small>{/if}
      <Icon name="down" />
    </button>
  {:else if scope === 'admin'}
    <span class="tbtn team">Service operator</span>
  {/if}
  <span class="sp"></span>
  {#if member && team}
    {#if fresh}
      <a class="tbtn need" href="/t/{team.id}"><Icon name="pen" /><span class="lbl">Choose your rules</span></a>
    {:else}
      <a class="tbtn need" href={needsHref} aria-label="Needs you: {team.needs}"><span class="n">{team.needs}</span><span class="lbl">Needs you</span></a>
    {/if}
    <button class="tbtn" id="msgbtn" aria-label="Messages, {fresh ? 0 : team.unread} unread" aria-expanded={pane} onclick={() => ((pane = !pane), (menu = false))}><Icon name="bell" />{#if team.unread && !fresh}<span class="n">{team.unread}</span>{/if}</button>
  {/if}
  <a class="tbtn guide" href="/guide" aria-label="Guide: how Mandate works"><Icon name="book" /><span class="lbl">Guide</span></a>
  <button class="tbtn" id="themebtn" aria-label="Switch between day and night" onclick={() => app.toggleTheme()}><Icon name={app.theme === 'night' ? 'sun' : 'moon'} /></button>
  {#if member && fresh}
    <button class="tbtn stop" aria-disabled="true" title="Nothing is running yet. Stop turns on with your first rule."><Icon name="stop" /><span class="lbl">Stop</span></button>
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
