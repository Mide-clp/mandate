<!-- P2 Messages: this team's messages, newest first; opening the pane marks them read for a member. -->
<script lang="ts">
  import { plain } from '$lib/words';
  import { onMount } from 'svelte';
  import type { TeamState } from '$lib/state/team.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import { when } from '$lib/format';
  let { team, onclose }: { team: TeamState; onclose: () => void } = $props();
  let x: HTMLButtonElement;
  const list = $derived(team.messages?.messages ?? []);
  onMount(() => {
    x.focus();
    const key = (e: KeyboardEvent) => e.key === 'Escape' && onclose();
    document.addEventListener('keydown', key);
    const t = setTimeout(() => team.markRead().catch(() => {}), 1500);
    return () => (document.removeEventListener('keydown', key), clearTimeout(t));
  });
</script>

<aside class="pane" aria-label="Messages">
  <div class="bar"><span>Messages · {team.name}</span><button aria-label="Close messages" bind:this={x} onclick={onclose}><Icon name="cross" /></button></div>
  <div class="list">
    {#if !list.length}
      <div class="empty"><h2>You have no new messages.</h2><p class="muted">A message appears here when a rule breaks or comes back within its limit, when the agent needs your go-ahead, and when a fix is proposed, signed or closed. Mandate sends nothing outside this page.</p></div>
    {:else}
      {#each list as m (m.id)}
        <a class="msg" class:unread={!m.read_at} href="/t/{team.id}"><span class="mono">{when(m.at)}</span><span>{plain(m.sentence, team.policy?.lines)}</span></a>
      {/each}
      <p class="faint" style="padding:12px;font-size:12px">Only members of this team see these. Messages are kept for 90 days.</p>
    {/if}
  </div>
</aside>
