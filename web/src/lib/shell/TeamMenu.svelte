<!-- P3 the team switcher: your teams with their state word, Check another Squads (the front door), the demo team. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '$lib/state/app.svelte';
  import type { TeamState } from '$lib/state/team.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import { short } from '$lib/format';
  let { team, onclose }: { team: TeamState; onclose: () => void } = $props();
  let el: HTMLDivElement;
  const mine = $derived((app.me?.teams ?? []).filter((t) => !t.is_demo));
  onMount(() => {
    el.querySelector<HTMLElement>('a')?.focus();
    const click = (e: MouseEvent) => {
      if (!(e.target as Element).closest('.menu, #teambtn')) onclose();
    };
    const key = (e: KeyboardEvent) => e.key === 'Escape' && onclose();
    setTimeout(() => document.addEventListener('click', click));
    document.addEventListener('keydown', key);
    return () => (document.removeEventListener('click', click), document.removeEventListener('keydown', key));
  });
</script>

<div class="menu" role="menu" aria-label="Your teams" bind:this={el}>
  <div class="bar"><span>Your teams</span>{#if app.wallet}<span class="addr">{short(app.wallet)}</span>{/if}</div>
  {#each mine as t (t.id)}
    <a role="menuitem" href="/t/{t.id}" aria-current={t.id === team.id} onclick={onclose}><span>{t.name}<br /><small class="faint">Member</small></span><span></span></a>
  {/each}
  {#if !mine.length}<p class="faint" style="padding:6px 12px;font-size:13px">{app.signedIn ? 'This wallet is not in a team on Mandate yet.' : 'Sign in to see your teams.'}</p>{/if}
  <a role="menuitem" href="/" onclick={onclose}><span><Icon name="plus" style="width:14px;height:14px;vertical-align:-2px" /> {mine.length ? 'Check another Squads' : 'Check your Squads'}</span><span></span></a>
  {#if app.demoId}<a role="menuitem" href="/t/{app.demoId}" aria-current={app.demoId === team.id && !team.canWrite} onclick={onclose}><span>Open the example team</span><span class="faint">Example, read only</span></a>{/if}
</div>
