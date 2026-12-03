<!-- A signature box: a soft box with a base line; an empty slot is a waiting state, never a field to type in. Pen ink only when a person signed; the agent's box is printed,
     never signed. state: signed | wait | empty | agent | rejected -->
<script lang="ts">
  import { sigPath } from './signature';
  let { label, state, time = '', address = '', text = '', you = false, animate = false }: { label: string; state: 'signed' | 'wait' | 'empty' | 'agent' | 'rejected'; time?: string; address?: string; text?: string; you?: boolean; animate?: boolean } = $props();
</script>

<div class="sig" class:wait={state === 'wait'}>
  <div class="box">
    {#if state === 'signed'}
      <svg viewBox="0 0 200 44" preserveAspectRatio="xMinYMid meet" aria-hidden="true"><path pathLength="1" class:sign-in={animate} d={sigPath(label, 200, 44)} /></svg>
    {:else if state === 'agent'}
      <span class="printed">{text || 'Proposed. Cannot approve.'}</span>
    {:else if state === 'rejected'}
      <span class="printed" style="color:var(--stamp)">Rejected {time}</span>
    {:else}
      <span class="printed faint">{state === 'wait' ? 'Waiting for your signature in Squads' : 'Not yet signed'}</span>
    {/if}
  </div>
  <div class="who"><span>{label}{you ? ' (you)' : ''}</span><span class="mono">{state === 'signed' ? 'Signed ' + time : state === 'wait' ? 'Not yet signed' : address}</span></div>
</div>
