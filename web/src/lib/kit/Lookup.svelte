<!-- The lookup: one field for a wallet address, a coin's address or a coin's name. A name is matched against Solana
     coins as it is typed; nothing is listed before the person types. Code tells a wallet from a coin's address. -->
<script lang="ts">
  import { goto } from '$app/navigation';
  import Icon from './Icon.svelte';
  import { looksLikeAddress } from '$lib/checkup';
  import { findCoins, enteredHref as coinHref, lookupHref, searchSpent, type Match } from '$lib/lookup';
  import { short } from '$lib/format';

  let { big = false, onbad, ondone }: { big?: boolean; onbad?: (bad: boolean) => void; ondone?: () => void } = $props();
  let v = $state('');
  let list = $state<Match[]>([]);
  let at = $state(0);
  let open = $state(false);
  let searched = $state('');
  let busy = $state(false);
  let bad = $state(false);
  // the visitor's reads for the day are used: one line under the field, and nothing opens
  let spent = $state(false);
  let input: HTMLInputElement;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const id = $derived(big ? 'sugb' : 'sug');
  const isAddr = $derived(looksLikeAddress(v.trim()));

  function typed() {
    const t = v.trim();
    bad = false;
    spent = false;
    onbad?.(false);
    clearTimeout(timer);
    if (!t) {
      open = false;
      list = [];
      return;
    }
    open = true;
    if (looksLikeAddress(t)) {
      list = [];
      return;
    }
    timer = setTimeout(async () => {
      const found = (await findCoins(t)).slice(0, 6);
      if (v.trim() !== t) return;
      spent = searchSpent();
      list = found;
      at = 0;
      searched = t;
    }, 160);
  }

  function leave(href: string) {
    open = false;
    v = '';
    list = [];
    input?.blur();
    ondone?.();
    goto(href);
  }

  async function submit() {
    const t = v.trim();
    if (!t) return input.focus();
    if (open && list[at] && searched === t) return leave(coinHref(list[at].id));
    busy = true;
    const href = await lookupHref(t);
    busy = false;
    spent = searchSpent();
    if (spent) return void (open = true);
    if (href) return leave(href);
    bad = true;
    open = !big;
    onbad?.(true);
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'ArrowDown' && list.length) {
      e.preventDefault();
      at = (at + 1) % list.length;
    } else if (e.key === 'ArrowUp' && list.length) {
      e.preventDefault();
      at = (at - 1 + list.length) % list.length;
    } else if (e.key === 'Enter') submit();
    else if (e.key === 'Escape') open = false;
  }
  export function focus() {
    input?.focus();
  }
</script>

<div class="look" class:big>
  <div class="f">
    <Icon name="search" />
    <input bind:this={input} bind:value={v} type="text" role="combobox" aria-expanded={open} aria-controls={id} aria-autocomplete="list" aria-activedescendant={open && list[at] ? `${id}-o${at}` : undefined} aria-label="A wallet address, a coin's address or a coin's name" placeholder={big ? 'Address or coin name' : 'Wallet or coin'} autocomplete="off" spellcheck="false" oninput={typed} onkeydown={key} onblur={() => setTimeout(() => (open = false), 120)} />
    {#if big}<button class="btn go lg" type="button" disabled={busy} onclick={submit}>Show the research</button>{:else}<kbd>/</kbd>{/if}
  </div>
  <div class="sug" {id} role="listbox" hidden={!open}>
    {#if spent}
      <div class="none">You can search again after 00:00 UTC.</div>
    {:else if bad}
      <div class="none"><b>Mandate cannot read that.</b> A Solana address is 32 to 44 letters and numbers. A coin name is short, like JUP.</div>
    {:else if isAddr}
      <div class="none">That is an address. Press Enter. A wallet opens the coins it holds; a coin opens its research.</div>
    {:else if list.length}
      {#each list as c, i (c.id)}
        <!-- svelte-ignore a11y_click_events_have_key_events -->
        <div role="option" tabindex="-1" id="{id}-o{i}" aria-selected={i === at} onmousedown={(e) => (e.preventDefault(), leave(coinHref(c.id)))}>
          <b>{c.symbol}</b><span class="nm">{c.name} <span class="mono faint">{short(c.mint)}</span></span><span class="has" class:y={c.has_note}>{c.has_note ? 'Has a note' : 'No note yet'}</span>
        </div>
      {/each}
    {:else if searched === v.trim()}
      <div class="none">No Solana coin matches "{v.trim()}". Press Enter to look it up by name, or paste its address.</div>
    {:else}
      <div class="none">Looking…</div>
    {/if}
  </div>
</div>
