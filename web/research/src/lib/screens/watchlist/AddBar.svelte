<!--
  AddBar: add a coin to the open list (component-text-input, the underline field). One field for an address or a
  ticker, a three-way kind choice (Token by contract address, Coin by ticker such as SOL, Stock by ticker such as
  NVDA) and Watch. Pasting a Solana or EVM address picks Token on its own. Enter in the field adds; the field clears
  at once because the card appears straight away (optimistic) and the server notes the price. A refusal comes back
  as the line under the field in the mandate's words, with the text kept so it can be fixed.
  Props: disabled (reason, when no list is open), error (bindable line), text (bindable; the page puts a refused
  entry back), onadd(identifier, kind).
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import { looksLikeAddress } from './words';
  type Kind = 'crypto' | 'coin' | 'stock';
  let { disabled, error = $bindable(''), text = $bindable(''), onadd }: { disabled?: string; error?: string; text?: string; onadd: (identifier: string, kind: Kind) => void } = $props();

  const id = $props.id();
  let kind = $state<Kind>('crypto');
  const KINDS: { k: Kind; label: string; tip: string }[] = [
    { k: 'crypto', label: 'Token', tip: 'A new token, found by its contract address' },
    { k: 'coin', label: 'Coin', tip: 'An established coin such as SOL or ARB, found by its ticker' },
    { k: 'stock', label: 'Stock', tip: 'A listed share such as NVDA, found by its ticker' },
  ];
  const placeholder = $derived(kind === 'stock' ? 'Stock ticker, such as NVDA' : kind === 'coin' ? 'Coin ticker, such as SOL or ARB' : 'Paste a token address, or type a ticker');

  function input() {
    if (error) error = '';
    if (looksLikeAddress(text)) kind = 'crypto';
  }
  function submit() {
    const t = text.trim();
    if (!t) { error = kind === 'crypto' ? 'Paste a token address or type a ticker first.' : 'Type a ticker first.'; return; }
    // A ticker typed with Token selected is a coin to the core anyway; say so to it plainly.
    onadd(t, kind === 'crypto' && !looksLikeAddress(t) ? 'coin' : kind);
    text = '';
  }
  function pickKey(e: KeyboardEvent, i: number) {
    const j = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? (i + 1) % 3 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? (i + 2) % 3 : -1;
    if (j < 0) return;
    e.preventDefault();
    kind = KINDS[j].k;
    (document.querySelector(`#${CSS.escape(id)}-k-${KINDS[j].k}`) as HTMLElement | null)?.focus();
  }
</script>

<div class="add" data-component="AddBar" data-state={error ? 'error' : 'default'}>
  <div class="row">
    <div class="field">
      <label class="t-label lab" for={`${id}-in`}>Add a coin</label>
      <input id={`${id}-in`} class="inp" type="text" autocomplete="off" autocapitalize="off" spellcheck="false" bind:value={text} {placeholder}
        disabled={!!disabled} aria-invalid={error ? 'true' : undefined} aria-describedby={`${id}-err`}
        oninput={input} onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); submit(); } }} />
    </div>
    <div class="kinds" role="radiogroup" aria-label="What it is">
      {#each KINDS as o, i (o.k)}
        <button type="button" role="radio" id={`${id}-k-${o.k}`} class="kind" aria-checked={kind === o.k} tabindex={kind === o.k ? 0 : -1} title={o.tip}
          disabled={!!disabled} onclick={() => (kind = o.k)} onkeydown={(e) => pickKey(e, i)}>{o.label}</button>
      {/each}
    </div>
    <Button variant="primary" glyph="plus" onclick={submit} unavailable={disabled}>Watch</Button>
  </div>
  <p class="t-caption err" id={`${id}-err`} role="alert">{error}</p>
</div>

<style>
  .add { display: grid; gap: var(--size-1); }
  .row { display: flex; flex-wrap: wrap; align-items: end; gap: var(--size-3) var(--size-4); }
  .field { display: grid; gap: var(--size-1); flex: 1 1 320px; min-width: 0; max-width: 560px; }
  .lab { color: var(--fg-muted); }
  .inp { width: 100%; height: var(--size-10); padding: 0 2px; border: 0; border-bottom: 1px solid var(--border); background: transparent; color: var(--fg); font: inherit; outline: none; border-radius: 0; }
  .inp::placeholder { color: var(--fg-muted); }
  @media (hover: hover) { .inp:hover { border-bottom-color: var(--border-hover); } }
  .inp:focus-visible { border-bottom: 2px solid var(--fg); }
  .inp[aria-invalid="true"] { border-bottom: 2px solid var(--solid-danger); }
  .kinds { display: inline-flex; padding: 2px; border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); }
  .kind { position: relative; height: var(--size-8); padding: 0 var(--size-3); border: 0; border-radius: var(--radius-pill); background: transparent; color: var(--fg-muted); font: inherit; cursor: pointer; }
  .kind::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: currentColor; opacity: 0; pointer-events: none; }
  @media (hover: hover) { .kind:hover { color: var(--fg); } .kind:hover::after { opacity: var(--layer-hover); } }
  .kind[aria-checked="true"] { background: var(--fg); color: var(--bg-app); }
  .kind:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .err { margin: 0; color: var(--fg-danger); min-height: var(--text-label-lh); }
  @media (width < 1024px) { .inp, .kind { height: var(--row-touch); } .field { flex-basis: 100%; max-width: none; } }
</style>
