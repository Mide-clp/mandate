<!-- Add a coin: one field for a coin's address, ticker or name, with suggestions as it is typed. The coin goes on Your
     list. When the coin has no shared research yet, or it is old, the field offers "Research it now", which takes one
     of the wallet's deep dives for the day, and says how many are left. Signed in only: the pages that show it are the
     signed-in wallet's own. Prop: onadded(list), told the list as it stands after an add. -->
<script lang="ts">
  import Credit from '$lib/research/Credit.svelte';
  import { ApiError } from '$lib/api';
  import { addToList, getList, type ListRow, type YourList } from '$lib/list';
  import { findCoins, type Match } from '$lib/lookup';
  import { looksLikeAddress } from '$lib/checkup';
  import { api } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { DIVE, dives, wantsDive, diveAgainWords } from '$lib/research/dives.svelte';
  import { short } from '$lib/format';

  let { onadded, full = false, limit = null }: { onadded?: (l: YourList) => void; full?: boolean; limit?: number | null } = $props();
  const fullLine = (n: number | null | undefined) => `Your list is full${n ? ` at ${n} coins` : ''}. Remove a coin from it to add another.`;
  let coin = $state('');
  let busy = $state('');
  let said = $state('');
  let last = $state<YourList | null>(null);
  let added = $state<ListRow | null>(null);
  const sentence = (e: unknown, plain: string) => (e instanceof ApiError && e.sentence ? e.sentence : plain);
  /** A price as the coin page's head prints it. */
  const at = (v: number) => (v >= 1 ? '$' + v.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 }) : '$' + Number(v.toPrecision(4)));
  // the added coin's research in depth, read after it is added; until read (or when it cannot be), nothing is offered
  let deep = $state<{ state: string; at: string | null } | null>(null);
  /** GET /api/coin/{q}/dive: none, queued, running or done, with researched_at. Read as the coin page's section is. */
  const readDeep = (mint: string) =>
    api<{ state: string; researched_at?: string | null }>(`/api/coin/${encodeURIComponent(mint)}/dive`).then(
      (d) => ({ state: d.state === 'done' ? 'ready' : d.state, at: d.researched_at ?? null }),
      () => null
    );
  // offered only once the coin's research is read: none yet, stopped, or older than three days
  const worth = $derived(!!deep && wantsDive(deep));
  // fresh research: the button shows greyed with the count, and when it can be asked again
  const again = $derived(deep ? diveAgainWords(deep) : '');
  const name = (r: ListRow) => r.symbol || short(r.mint);

  let diving = $state(false);
  let diveSaid = $state('');
  async function research() {
    if (!added || diving) return;
    diving = true;
    const x = await dives.start(added.mint);
    if (x.state === 'sign_in') app.openSignIn();
    diveSaid = x.line;
    diving = false;
  }
  // suggestions under the field, as the lookup gives them: Solana coins matching what is typed, best first
  let sugs = $state<Match[]>([]);
  let hi = $state(0);
  let sugOpen = $state(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  const noLogo = $state<Record<string, boolean>>({});
  function typed() {
    clearTimeout(timer);
    const q = coin.trim();
    if (q.length < 2 || looksLikeAddress(q)) return ((sugs = []), (sugOpen = false));
    timer = setTimeout(() => findCoins(q).then((r) => { if (coin.trim() !== q) return; sugs = r.slice(0, 6); hi = 0; sugOpen = r.length > 0; }), 220);
  }
  function keys(e: KeyboardEvent) {
    if (!sugOpen || !sugs.length) return;
    if (e.key === 'ArrowDown') ((hi = (hi + 1) % sugs.length), e.preventDefault());
    else if (e.key === 'ArrowUp') ((hi = (hi - 1 + sugs.length) % sugs.length), e.preventDefault());
    else if (e.key === 'Escape') sugOpen = false;
  }
  function pick(c: Match) {
    sugOpen = false;
    put(c.mint || c.id, c.symbol);
  }
  async function add(e: Event) {
    e.preventDefault();
    if (sugOpen && sugs[hi]) return pick(sugs[hi]);
    put(coin.trim());
  }
  async function put(q: string, sym?: string) {
    if (!q || busy) return;
    sugOpen = false;
    busy = 'add';
    said = '';
    added = null;
    diveSaid = '';
    const had = new Set((last?.rows ?? []).map((r) => r.mint));
    try {
      const l = await addToList(q);
      last = l;
      onadded?.(l);
      // the coin just added: the one row that was not there before, else the one the suggestion named
      added = l.rows.find((r) => !had.has(r.mint)) ?? l.rows.find((r) => r.mint === q || (!!sym && r.symbol === sym)) ?? null;
      coin = '';
      deep = null;
      if (added) {
        const m = added.mint;
        readDeep(m).then((d) => { if (added?.mint !== m) return; deep = d; if (d && (wantsDive(d) || diveAgainWords(d))) (dives.ask(), dives.count()); });
      }
    } catch (x) {
      said = x instanceof ApiError && x.status === 409 ? fullLine(limit ?? last?.limit ?? (await getList().then((l) => l.limit, () => null))) : sentence(x, 'The coin was not added. Try again in a minute.');
    }
    busy = '';
  }
</script>

{#if full}
  <p class="note">{fullLine(limit ?? last?.limit)}</p>
{:else}
  <div class="look addlook">
        <form class="field add" onsubmit={add}><input role="combobox" aria-expanded={sugOpen} aria-controls="addsug" aria-autocomplete="list" aria-activedescendant={sugOpen && sugs[hi] ? `addsug-o${hi}` : undefined} aria-label="A coin's address, ticker or name" placeholder="A coin's address, ticker or name" autocomplete="off" bind:value={coin} oninput={typed} onkeydown={keys} onblur={() => (sugOpen = false)} /><button class="btn go" disabled={busy === 'add' || !coin.trim()}>{busy === 'add' ? 'Adding…' : 'Add to my list'}</button></form>
        <div class="sug" id="addsug" role="listbox" hidden={!sugOpen}>
          {#each sugs as c, i (c.id)}
            <!-- svelte-ignore a11y_click_events_have_key_events -->
            <div role="option" tabindex="-1" id="addsug-o{i}" aria-selected={i === hi} onmousedown={(e) => (e.preventDefault(), pick(c))}>
              <b class="tk">{#if c.image && !noLogo[c.image]}<img src={c.image} alt="" width="20" height="20" onerror={() => (noLogo[c.image ?? ''] = true)} />{:else}<i class="lg" aria-hidden="true">{c.symbol.slice(0, 1)}</i>{/if}{c.symbol}</b><span class="nm">{c.name}</span>{#if c.price_usd != null}<span class="has">{at(c.price_usd)}</span>{:else}<span></span>{/if}
            </div>
          {/each}
          {#if sugs.some((c) => c.price_usd != null)}<div class="cr"><Credit kind="price" /></div>{/if}
        </div>
      </div>
{/if}
{#if said}<p class="err" role="alert">{said}</p>{/if}
{#if added}
  <div class="added" role="status">
    <p><b>{name(added)}</b> is on your list. <a href="/coin/{encodeURIComponent(added.mint)}">Open {name(added)}</a></p>
    {#if worth}
      {#if !dives.open}<p class="faint">{dives.line}</p>
      {:else}
        <p class="dv">
          {#if !diveSaid}<button class="btn go" disabled={diving || dives.left === 0} aria-busy={diving} onclick={research}>{diving ? DIVE.busy : DIVE.go}</button>{/if}
          {#if diveSaid}<span>{diveSaid}</span>{/if}{#if dives.spent && !diveSaid}<span class="faint">{DIVE.none}</span>{:else if dives.leftWords}<span class="faint">{dives.leftWords}</span>{/if}
        </p>
        {#if !diveSaid}<p class="faint">{deep?.state !== 'ready' ? `Mandate has no research in depth on ${name(added)} yet.` : `The research in depth on ${name(added)} is old.`} It takes one of your deep dives for today.</p>{/if}
      {/if}
    {:else if again}
      <p class="dv"><button class="btn go" disabled>{DIVE.go}</button>{#if dives.leftWords}<span class="faint">{dives.leftWords}</span>{/if}</p>
      <p class="faint">{again}</p>
    {/if}
  </div>
{/if}

<style>
  .addlook { max-width: 520px; margin-top: 20px; }
  .add { max-width: none; }
  .add .btn { height: 52px; }
  .err { padding: 12px 0 0; color: var(--red); }
  .added { margin-top: 16px; padding: 14px 16px; border: 1px solid var(--rule); border-radius: var(--r-lg); max-width: 520px; }
  .added p + p { margin-top: 8px; }
  .added a { color: var(--ink); font-weight: 600; margin-left: 6px; }
  .dv { display: flex; flex-wrap: wrap; gap: 12px; align-items: center; }
  @media (max-width: 860px) { .add input { flex: none; } }
</style>
