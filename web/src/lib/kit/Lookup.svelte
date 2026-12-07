<!-- The lookup: one field for a wallet address, a coin's address, a Squads address or a coin's name. A name is matched
     against Solana coins as it is typed. A whole address is looked up as soon as it is pasted, and the field says what
     it is (a wallet, a coin, a Squads) in the list and on the button before anything opens. -->
<script lang="ts">
  import Credit from '$lib/research/Credit.svelte';
  import { goto } from '$app/navigation';
  import Icon from './Icon.svelte';
  import Resets from './Resets.svelte';
  import { looksLikeAddress, ticker } from '$lib/checkup';
  import { findCoins, enteredHref as coinHref, lookupHref, searchSpent, whatIs, type Match } from '$lib/lookup';
  import type { Resolved } from '$lib/checkup';
  import { short, usd } from '$lib/format';

  let { big = false, onbad, ondone }: { big?: boolean; onbad?: (said: string) => void; ondone?: () => void } = $props();
  // said at once, before any read: nothing entered, or an address that cannot be one
  const EMPTY = "Enter a wallet address, a coin's address or a coin's name.";
  const NOT_ADDRESS = 'This is not a Solana address. An address is 32 to 44 letters and numbers, with no 0, O, I or l.';
  const UNREAD = 'Mandate cannot read that. A Solana address is 32 to 44 letters and numbers. A coin name is short, like JUP.';
  const addressLike = (t: string) => !/\s/.test(t) && t.length >= 25 && !looksLikeAddress(t);
  let v = $state('');
  let list = $state<Match[]>([]);
  let at = $state(0);
  let open = $state(false);
  let searched = $state('');
  let busy = $state(false);
  let bad = $state('');
  // the visitor's reads for the day are used: one line under the field, and nothing opens
  let spent = $state(false);
  let input: HTMLInputElement;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const id = $derived(big ? 'sugb' : 'sug');
  // on a phone the big field's full placeholder does not fit beside its button
  let narrow = $state(typeof matchMedia === 'function' && matchMedia('(max-width: 480px)').matches);
  $effect(() => {
    const m = matchMedia('(max-width: 480px)');
    const on = () => (narrow = m.matches);
    m.addEventListener('change', on);
    return () => m.removeEventListener('change', on);
  });
  const isAddr = $derived(looksLikeAddress(v.trim()));
  // what a pasted address is: undefined while Mandate looks it up, null when the lookup got no answer
  // a logo that does not load gives way to the coin's first letter
  const noLogo = $state<Record<string, boolean>>({});
  let what = $state<Resolved | null | undefined>(undefined);
  type Kind = { line: string; label: string; href: string };
  const kind = $derived.by((): Kind | null => {
    const t = v.trim();
    if (!isAddr || !what) return null;
    if (what.kind === 'wallet') return { line: `Wallet ${short(t)}: see its coins`, label: 'Show this wallet', href: `/wallet/${encodeURIComponent(t)}` };
    if (what.kind === 'squads') return { line: `Squads team ${short(t)}: open its check-up`, label: 'Open the Squads', href: `/check/${encodeURIComponent(t)}` };
    if (what.kind === 'mint' || what.kind === 'coin') {
      const nm = what.name && what.symbol ? `${what.name} (${what.symbol})` : what.symbol || what.name || short(t);
      return { line: `Coin: ${nm}: see the research`, label: 'Show the research', href: coinHref(what.id || t) };
    }
    return null;
  });
  const NOT_ON_SOLANA = 'Mandate found no wallet, coin or Squads on Solana at this address.';
  function ask(t: string) {
    what = undefined;
    whatIs(t).then((r) => {
      if (v.trim() !== t) return;
      spent = searchSpent();
      what = r;
    });
  }

  function typed() {
    const t = v.trim();
    bad = '';
    spent = false;
    onbad?.('');
    clearTimeout(timer);
    if (!t) {
      open = false;
      list = [];
      return;
    }
    open = true;
    if (looksLikeAddress(t)) {
      list = [];
      ask(t);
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
    return goto(href);
  }

  function say(m: string) {
    bad = m;
    open = !big;
    onbad?.(m);
    input.focus();
  }
  async function submit() {
    if (busy) return;
    const t = v.trim();
    if (!t) return say(EMPTY);
    if (addressLike(t)) return say(NOT_ADDRESS);
    if (open && list[at] && searched === t) return leave(coinHref(list[at].id));
    if (looksLikeAddress(t)) {
      if (kind) return leave(kind.href);
      if (what?.kind === 'unknown') return say(NOT_ON_SOLANA);
      // the lookup got no answer: ask again, and say so in the list
      if (what === null) return ask(t);
      // still being looked up: its page opens at once and says what it is reading
      return leave(`/open/${encodeURIComponent(t)}`);
    }
    // the names were already searched as it was typed and none matched: a short name opens its coin page, with no second search
    if (searched === t && !list.length && /^\$?[A-Za-z][A-Za-z0-9]{1,9}$/.test(t)) return leave(coinHref(ticker(t)));
    busy = true;
    const href = await lookupHref(t);
    spent = searchSpent();
    if (spent) return void ((busy = false), (open = true));
    if (href) return void (await leave(href), (busy = false));
    busy = false;
    say(UNREAD);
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
    <input bind:this={input} bind:value={v} type="text" role="combobox" aria-expanded={open} aria-controls={id} aria-autocomplete="list" aria-activedescendant={open && (kind || list[at]) ? `${id}-o${kind ? 0 : at}` : undefined} aria-label="A wallet address, a coin's address or a coin's name" placeholder={big && !narrow ? 'Address or coin name' : 'Wallet or coin'} autocomplete="off" spellcheck="false" oninput={typed} onkeydown={key} onblur={() => setTimeout(() => (open = false), 120)} />
    {#if big}<button class="btn go lg" type="button" disabled={busy} aria-busy={busy} onclick={submit}>{#if busy}<span class="spin" aria-hidden="true"></span>Opening…{:else}{kind?.label ?? 'Show the research'}{/if}</button>{:else}<kbd>/</kbd>{/if}
  </div>
  <div class="sug" {id} role="listbox" hidden={!open}>
    {#if spent}
      <div class="none">You've reached today's limit for searches. More searches at <Resets />.</div>
    {:else if busy}
      <div class="none" role="status"><span class="spin" aria-hidden="true"></span>Opening {v.trim()}…</div>
    {:else if bad}
      <div class="none" role="alert">{bad}</div>
    {:else if isAddr}
      {#if kind}
        <!-- svelte-ignore a11y_click_events_have_key_events -->
        <div role="option" tabindex="-1" id="{id}-o0" class="kind" aria-selected="true" onmousedown={(e) => (e.preventDefault(), leave(kind.href))}><span class="nm">{kind.line}</span><Icon name="right" /></div>
      {:else if what === undefined}
        <div class="none" role="status"><span class="spin" aria-hidden="true"></span>Looking up this address on Solana…</div>
      {:else if what === null}
        <div class="none" role="alert">Mandate could not look up this address just now. Press Enter to try again.</div>
      {:else}
        <div class="none" role="alert">{NOT_ON_SOLANA}</div>
      {/if}
    {:else if list.length}
      {#each list as c, i (c.id)}
        <!-- svelte-ignore a11y_click_events_have_key_events -->
        <div role="option" tabindex="-1" id="{id}-o{i}" aria-selected={i === at} onmousedown={(e) => (e.preventDefault(), leave(coinHref(c.id)))}>
          <b class="tk">{#if c.image && !noLogo[c.image]}<img src={c.image} alt="" width="20" height="20" onerror={() => (noLogo[c.image ?? ''] = true)} />{:else}<i class="lg" aria-hidden="true">{c.symbol.slice(0, 1)}</i>{/if}{c.symbol}</b><span class="nm">{c.name} <span class="mono faint">{short(c.mint)}</span></span><span class="has">{#if c.price_usd != null}<span class="px">{usd(c.price_usd)}</span>{/if}</span>
        </div>
      {/each}
      {#if list.some((c) => c.price_usd != null)}<div class="cr"><Credit kind="price" /></div>{/if}
    {:else if !v.trim()}
      <div class="none">Enter a wallet address, a coin's address or a coin's name.</div>
    {:else if searched === v.trim()}
      <div class="none">No Solana coin matches "{v.trim()}". Press Enter to look it up by name, or paste its address.</div>
    {:else}
      <div class="none">Looking…</div>
    {/if}
  </div>
</div>
