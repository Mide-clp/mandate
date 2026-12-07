<!-- Your list: the coins the signed-in wallet added and does not hold. Each row is the coin, when it was added and at
     what price, the move since, and its note's state. The field adds a coin by address, ticker or name; "Remove"
     takes one off. Mandate never adds a coin itself. Prop: onchange(count), told when the list changes size. -->
<script lang="ts">
  import { notes } from '$lib/notes.svelte';
  notes.ask();
  import Credit from '$lib/research/Credit.svelte';
  import { ApiError } from '$lib/api';
  import { day, pct, short } from '$lib/format';
  import { getList, addToList, removeFromList, type ListRow, type YourList } from '$lib/list';
  import Icon from './Icon.svelte';
  import Mark from './Mark.svelte';

  let { onchange }: { onchange?: (n: number) => void } = $props();
  let list = $state<YourList | null>(null);
  let err = $state('');
  let coin = $state('');
  let busy = $state('');
  let said = $state('');
  const sentence = (e: unknown, plain: string) => (e instanceof ApiError && e.sentence ? e.sentence : plain);
  const take = (l: YourList) => { list = l; onchange?.(l.rows.length); };
  getList().then(take, (e) => (err = sentence(e, 'Mandate could not read your list just now. Try again in a minute.')));

  async function add(e: Event) {
    e.preventDefault();
    const q = coin.trim();
    if (!q || busy) return;
    busy = 'add';
    said = '';
    try {
      take(await addToList(q));
      coin = '';
    } catch (x) {
      said = sentence(x, 'The coin was not added. Try again in a minute.');
    }
    busy = '';
  }
  async function remove(r: ListRow) {
    if (busy) return;
    busy = r.mint;
    said = '';
    try {
      take(await removeFromList(r.mint));
    } catch (x) {
      said = sentence(x, `${r.symbol || 'The coin'} was not removed. Try again in a minute.`);
    }
    busy = '';
  }
  const noYear = (iso: string) => day(iso).replace(/ \d{4}$/, '');
  const move = (v: number | null | undefined) => (v == null ? '' : (v > 0 ? '+' : '') + pct(v / 100));
  /** A price as the coin page's head prints it: "$0.1921", "$187.20". */
  const at = (v: number) => (v >= 1 ? '$' + v.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 }) : v >= 0.000001 ? '$' + Number(v.toPrecision(4)).toFixed(12).replace(/0+$/, '') : 'under $0.000001');
  const full = $derived(!!list && list.rows.length >= list.limit);
</script>

<section class="sec tabbed">
  <header><h2 class="h2">Your list</h2><span class="by">Coins you follow</span></header>
  {#if err}<p class="lede pad">{err}</p>
  {:else if !list}<p class="wait">Reading your list…</p>
  {:else}
    {#if list.rows.length}
      <div class="rows lst">
        {#each list.rows as r (r.mint)}
          <div>
            <a class="nm" href="/coin/{encodeURIComponent(r.mint)}{r.state === 'none' ? '?w=1' : ''}"><b>{r.symbol || short(r.mint)}</b>{#if r.name && r.name !== r.symbol}{' '}<span class="faint">{r.name}</span>{/if}</a>
            <span class="muted ad">Added {noYear(r.added_at)}{r.added_price != null ? ` at ${at(r.added_price)}` : ''}</span>
            <span class="tn mv">{#if r.move_pct != null}<b>{move(r.move_pct)}</b> <small class="faint">since then</small>{/if}</span>
            {#if r.state === 'ready'}<Mark st="holds" word="Note ready" />{:else if r.state === 'writing'}<span class="mk unknown"><Icon name="pen" />Writing the note</span>{:else if r.state === 'dead'}<span class="mk unknown st"><Icon name="dash" />No live market</span>{:else}<span class="mk unknown st"><Icon name="clock" />No note yet</span>{/if}
            <span class="end"><a class="go" href="/coin/{encodeURIComponent(r.mint)}{r.state === 'none' ? '?w=1' : ''}">Open<Icon name="right" /></a><button class="lk" disabled={!!busy} onclick={() => remove(r)}>{busy === r.mint ? 'Removing…' : 'Remove'}</button></span>
          </div>
        {/each}
      </div>
      <Credit kind="price" />
    {:else}
      <p class="lede pad">Nothing on your list yet. Add a coin below, or open a coin and choose "Add to my list".</p>
    {/if}
    {#if full}
      <p class="note">Your list is full at {list.limit} coins. Remove one to add another.</p>
    {:else}
      <form class="field add" onsubmit={add}><input aria-label="A coin's address, ticker or name" placeholder="A coin's address, ticker or name" bind:value={coin} /><button class="btn go" disabled={busy === 'add' || !coin.trim()}>{busy === 'add' ? 'Adding…' : 'Add to my list'}</button></form>
    {/if}
    {#if said}<p class="err" role="alert">{said}</p>{/if}
    <p class="note">Enter a coin's address, ticker or name to add it. {notes.closed || 'Open a coin to have its note written.'} Mandate never adds a coin to your list itself.</p>
  {/if}
</section>

<style>
  .sec.tabbed { margin-top: 28px; }
  .pad { padding: 18px 0; }
  .wait { padding: 18px 0; color: var(--ink-2); }
  .err { padding: 12px 0 0; color: var(--red); }
  .lst > div { display: grid; grid-template-columns: 220px 1fr 120px 170px auto; gap: 16px; align-items: center; padding: 14px 0; border-bottom: 1px solid var(--rule); }
  .lst .nm { color: var(--ink); text-decoration: none; }
  .lst .nm b { font-weight: 600; }
  .lst .end { display: inline-flex; gap: 20px; align-items: center; justify-content: flex-end; }
  .lst .go { display: inline-flex; align-items: center; gap: 6px; color: var(--ink); font-weight: 600; text-decoration: none; white-space: nowrap; }
  .lk { background: none; border: 0; padding: 0; font: inherit; color: var(--ink-2); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .add { max-width: 520px; margin-top: 20px; }
  .add .btn { height: 52px; }
  @media (max-width: 860px) {
    .lst > div { grid-template-columns: minmax(0, 1fr) auto; gap: 4px 12px; }
    .lst .nm { grid-row: 1; grid-column: 1; }
    .lst .mv { grid-row: 1; grid-column: 2; text-align: right; }
    .lst .ad { grid-row: 2; grid-column: 1 / -1; font-size: 14.5px; }
    .lst > div > :global(.mk) { grid-row: 3; grid-column: 1 / -1; }
    .lst .end { grid-row: 4; grid-column: 1 / -1; justify-content: flex-start; margin-top: 4px; }
    .add input { flex: none; }
  }
</style>
