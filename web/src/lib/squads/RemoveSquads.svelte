<!-- The short confirmation before a Squads leaves this person's list, with Keep it focused. A saved Squads is removed:
     Mandate forgets it for them. A Squads the wallet is a member of is hidden instead: hiding stops nothing, and its
     rules keep being checked for the other members. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { short } from '$lib/format';
  import { mine, type MySquad } from './mine.svelte';

  let { s, onclose, ondone }: { s: MySquad; onclose: () => void; ondone?: () => void } = $props();
  let keep: HTMLButtonElement | undefined = $state();
  let busy = $state(false);
  let said = $state('');
  const name = $derived(s.name || short(s.multisig));
  onMount(() => keep?.focus());
  const hide = $derived(s.member);
  async function remove() {
    busy = true;
    said = hide ? await mine.hide(s.multisig) : await mine.remove(s.multisig);
    busy = false;
    if (said) return;
    onclose();
    ondone?.();
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="rm" role="alertdialog" aria-labelledby="rms-t" aria-describedby="rms-b" tabindex="-1" onclick={(e) => e.stopPropagation()} onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), onclose())}>
  {#if hide}
    <p class="t" id="rms-t">Hide {name} from your list?</p>
    <p class="b" id="rms-b">Mandate stops showing this Squads to you. Its rules keep being checked for the other members. You can show it again from the foot of Your Squads.</p>
  {:else}
    <p class="t" id="rms-t">Remove {name} from your Squads?</p>
    <p class="b" id="rms-b">Mandate forgets this Squads for you. Its check-ups stay, and you can check it again any time.</p>
  {/if}
  {#if said}<p class="bad" role="alert">{said}</p>{/if}
  <div class="bt">
    {#if hide}<button class="btn hd" disabled={busy} onclick={remove}>{busy ? 'Hiding…' : 'Hide'}</button>
    {:else}<button class="btn del" disabled={busy} onclick={remove}>{busy ? 'Removing…' : 'Remove'}</button>{/if}
    <button class="btn" bind:this={keep} onclick={onclose}>Keep it</button>
  </div>
</div>

<style>
  .rm { border: 1px solid var(--rule); border-radius: var(--r); background: var(--sheet); padding: 12px; margin: 6px 0; text-align: left; }
  .t { font-weight: 600; color: var(--ink); overflow-wrap: anywhere; }
  .b { color: var(--ink-2); font-size: 14px; margin-top: 4px; }
  .bad { color: var(--red); font-size: 14px; margin-top: 6px; }
  .bt { display: flex; gap: 8px; margin-top: 12px; flex-wrap: wrap; }
  .hd { background: var(--ink); border-color: var(--ink); color: var(--paper); font-weight: 600; }
  .del { background: var(--red-solid); border-color: var(--red-solid); color: #fff; font-weight: 600; }
</style>
