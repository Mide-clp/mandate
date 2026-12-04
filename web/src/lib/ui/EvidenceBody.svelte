<!-- P1 in the panel: the figure, how it was worked out, what it is made of (each parent opens in turn, with a
     trail back), and where it was read, with the stored answer one click away. -->
<script lang="ts">
  import type { Evidence } from '$lib/state/evidence.svelte';
  import { day, hms, sourceName } from '$lib/format';
  import { plain } from '$lib/words';
  import Icon from './Icon.svelte';
  import StoredAnswer from './StoredAnswer.svelte';
  let { ev }: { ev: Evidence } = $props();
  // Solana is Looked up at, an API is Asked; anything else (a team setting, a published standard or report) is Where
  const where = (src: string) => (src === 'solana_rpc' ? 'Looked up at' : src === 'coingecko' || src === 'jupiter' ? 'Asked' : 'Where');
  let stored = $state<{ hash: string; path: string | null } | null>(null);
  const f = $derived(ev.fact);
  const label = (s: string) => plain(s).replace(/^Vault total$/, 'Treasury total').replace(/priced (vault|treasury)/g, 'treasury').replace(/^Largest position$/, "Biggest token's share");
</script>

{#if ev.error}<p class="say">{ev.error}</p>
{:else if !f || ev.loading}<div class="skel" style="height:60px"></div><div class="skel" style="height:120px"></div>
{:else}
  {#if ev.trail.length > 1}
    <nav class="trail" aria-label="Back to">{#each ev.trail.slice(0, -1) as t, i (i)}<button class="link" onclick={() => ev.back(i)}>{label(ev.labelOf(t) || 'Back')}</button><Icon name="right" />{/each}</nav>
  {/if}
  <div><div class="lab">{label(f.label)}</div><div class="big" style="margin-top:6px">{f.display || f.text_value || 'Could not check'}</div></div>
  {#if f.formula || f.worked}
    <div><div class="lab">How Mandate worked it out</div><p class="how">{label(f.worked || f.formula || '')}</p></div>
  {/if}
  {#if f.parents?.length}
    <div><div class="lab">The numbers it used</div>
      <table class="tbl" style="margin-top:4px"><tbody>
        {#each f.parents as p (p.id)}<tr><td>{label(p.label)}</td><td class="num"><button class="fig" onclick={() => ev.show(p.id, true)}>{p.display || p.text_value}</button></td></tr>{/each}
      </tbody></table>
    </div>
  {/if}
  {#if f.source !== 'derived'}
    <div><div class="lab">Source</div>
      <dl class="kv" style="margin-top:2px">
        <dt>From</dt><dd>{sourceName[f.source] ?? f.source}</dd>
        {#if f.endpoint}<dt>{where(f.source)}</dt><dd class:addr={where(f.source) !== 'Where'}>{f.endpoint}</dd>{/if}
        {#if f.fetched_at}<dt>Fetched</dt><dd>{day(f.fetched_at)}{#if where(f.source) !== 'Where'}{', ' + hms(f.fetched_at)}{/if}</dd>{/if}
        {#if f.slot}<dt>Slot</dt><dd>{f.slot.toLocaleString('en-US')}</dd>{/if}
        {#if f.response_hash}<dt>Fingerprint</dt><dd class="addr">sha256 {f.response_hash.slice(0, 4)}...{f.response_hash.slice(-4)}</dd>{/if}
      </dl>
    </div>
    <div class="row">
      {#if f.response_hash}<button class="btn alt sm" onclick={() => (stored = { hash: f.response_hash!, path: f.json_path })}><Icon name="look" />See what the source said</button>{:else}<span></span>{/if}
      {#if f.source === 'coingecko'}<span class="faint small">Data by CoinGecko API</span>{/if}
    </div>
  {:else if f.parents?.length}
    <p class="faint small">Worked out from the figures above. Select one to see where it came from.</p>
  {/if}
{/if}
{#if stored}<StoredAnswer base={ev.base} hash={stored.hash} path={stored.path} onclose={() => (stored = null)} />{/if}

<style>
  .trail { font-size: 12px; color: var(--ink-faint); display: flex; flex-wrap: wrap; align-items: center; gap: 4px; }
  .trail :global(svg) { width: 10px; height: 10px; }
  .how { margin-top: 4px; line-height: 1.5; }
  .row { display: flex; gap: 8px; align-items: center; justify-content: space-between; }
  .small { font-size: 12px; }
</style>
