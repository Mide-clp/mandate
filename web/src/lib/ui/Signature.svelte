<!-- A signature slot: a soft box with the signer under it; an empty slot is a waiting state, never a field to type in.
     An approval is a wallet signature, so a signed slot is words, never a drawn mark (cross-check finding 7, the
     prototype's sig): a tick and "Approved in Squads at 13:42 UTC" on the pen tint, the signer's name and short
     address under it. The agent's box is printed, never signed.
     state: signed | wait | empty | agent | rejected. text replaces "Approved in Squads" (sign-in: "Message signed,
     nothing moved"); time is hh:mm UTC. -->
<script lang="ts">
  import Icon from './Icon.svelte';
  import { SIG } from '$lib/words';
  let { label, state, time = '', address = '', text = '', you = false, animate = false }: { label: string; state: 'signed' | 'wait' | 'empty' | 'agent' | 'rejected'; time?: string; address?: string; text?: string; you?: boolean; animate?: boolean } = $props();
</script>

<div class="sig" class:wait={state === 'wait'}>
  <div class="box">
    {#if state === 'signed'}
      <span class="appr" class:stamp-in={animate}><Icon name="check" /><span>{text || SIG.approved}{#if time} <span class="nw">{SIG.at(time)}</span>{/if}</span></span>
    {:else if state === 'agent'}
      <span class="printed">{text || SIG.agent}</span>
    {:else if state === 'rejected'}
      <span class="printed" style="color:var(--stamp)">{SIG.rejected} {time}</span>
    {:else}
      <span class="printed faint">{state === 'wait' ? SIG.waiting : SIG.notYet}</span>
    {/if}
  </div>
  <div class="who"><span>{label}{you ? ' (you)' : ''}</span><span class={state === 'signed' ? 'addr' : 'mono'}>{state === 'signed' ? address : state === 'wait' ? SIG.notYet : address}</span></div>
</div>
