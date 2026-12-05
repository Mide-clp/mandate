<!-- The top bar's coin lookup, on every public page but Home: a ticker, a name or a coin's address opens its page (a
     pasted wallet or Squads opens that page instead). Key "/" opens it. Under 1024 it is a search button that opens the
     field full width over the top bar. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import Icon from '$lib/ui/Icon.svelte';
  import { lookupHref } from '$lib/lookup';

  let open = $state(false);
  let v = $state('');
  let going = $state(false);
  let input: HTMLInputElement;

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (!v.trim() || going) return;
    going = true;
    const to = await lookupHref(v);
    going = false;
    if (to) {
      v = '';
      open = false;
      input?.blur();
      goto(to);
    }
  }
  function show() {
    open = true;
    queueMicrotask(() => input?.focus());
  }
  function hide() {
    open = false;
    v = '';
  }
  onMount(() => {
    const key = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      if (e.key === '/' && !e.metaKey && !e.ctrlKey && !e.altKey && !t?.closest('input, textarea, select, [contenteditable]')) {
        e.preventDefault();
        show();
      }
    };
    document.addEventListener('keydown', key);
    return () => document.removeEventListener('keydown', key);
  });
</script>

<form class="toplook" class:open role="search" aria-label="Look up a coin" onsubmit={submit}>
  <button type="button" class="tbtn lookbtn" aria-label="Look up a coin" onclick={show}><Icon name="look" /></button>
  <label class="vh" for="toplook-i">Look up a coin</label>
  <span class="ic" aria-hidden="true"><Icon name="look" /></span>
  <input id="toplook-i" bind:this={input} bind:value={v} autocomplete="off" spellcheck="false" placeholder="Look up a coin" aria-keyshortcuts="/" aria-busy={going}
    onkeydown={(e) => { if (e.key === 'Escape') { hide(); input.blur(); } }} />
  <button type="button" class="tbtn lookx" aria-label="Close the coin lookup" onclick={hide}><Icon name="cross" /></button>
</form>

<style>
  .toplook { position: relative; display: flex; align-items: center; width: 232px; height: 36px; margin-right: 4px; }
  .ic { position: absolute; left: 11px; top: 10px; display: flex; pointer-events: none; }
  .ic :global(svg) { width: 16px; height: 16px; color: var(--ink-faint); }
  input { width: 100%; height: 36px; padding: 0 12px 0 34px; border: 0; border-radius: var(--r-lg); background: var(--stock); box-shadow: inset 0 0 0 1px var(--rule); color: var(--ink); font: inherit; }
  input::placeholder { color: var(--ink-faint); }
  input:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; background: var(--field); }
  .lookbtn, .lookx { display: none; }
  .vh { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
  @media (max-width: 1239px) and (min-width: 1024px) { .toplook { width: 168px; } }
  @media (max-width: 1023px) {
    .toplook { width: auto; margin: 0; position: static; }
    .ic, input { display: none; }
    .lookbtn { display: inline-flex; }
    .toplook.open { position: absolute; inset: 0; padding: 0 8px; background: var(--field); z-index: 2; gap: 4px; }
    .toplook.open input { display: block; flex: 1; height: 40px; padding-left: 14px; font-size: 16px; }
    .toplook.open .lookbtn { display: none; }
    .toplook.open .lookx { display: inline-flex; }
  }
</style>
