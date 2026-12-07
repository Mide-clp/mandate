<!-- The short confirmation before Mandate forgets a checked wallet (remove-wallet): what goes, what stays, and
     Remove or Keep it, with Keep it focused. The removal itself can be undone for 10 seconds (Undo.svelte). -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { view } from '$lib/state/view.svelte';
  import { short } from '$lib/format';

  let { address, onclose, ondone }: { address: string; onclose: () => void; ondone?: () => void } = $props();
  let keep: HTMLButtonElement | undefined = $state();
  const name = $derived(view.label(address) || short(address));
  onMount(() => keep?.focus());
  function remove() {
    view.remove(address);
    onclose();
    ondone?.();
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="rm" role="alertdialog" aria-labelledby="rm-t" aria-describedby="rm-b" tabindex="-1" onclick={(e) => e.stopPropagation()} onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), onclose())}>
  <p class="t" id="rm-t">Remove {name} from your wallets?</p>
  <p class="b" id="rm-b">Mandate forgets this wallet for you. Coins you added to your list stay, and you can check it again any time.</p>
  <div class="bt">
    <button class="btn del" onclick={remove}>Remove</button>
    <button class="btn" bind:this={keep} onclick={onclose}>Keep it</button>
  </div>
</div>

<style>
  .rm { border: 1px solid var(--rule); border-radius: var(--r); background: var(--sheet); padding: 12px; margin: 6px 0; text-align: left; }
  .t { font-weight: 600; color: var(--ink); overflow-wrap: anywhere; }
  .b { color: var(--ink-2); font-size: 14px; margin-top: 4px; }
  .bt { display: flex; gap: 8px; margin-top: 12px; flex-wrap: wrap; }
  .del { background: var(--red-solid); border-color: var(--red-solid); color: #fff; font-weight: 600; }
</style>
