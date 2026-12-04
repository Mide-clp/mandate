<!-- The stored answer: the response behind a figure, kept exactly as it arrived, so the figure can be checked later. -->
<script lang="ts">
  import { api, ApiError } from '$lib/api';
  import type { StoredAnswer } from '$lib/types';
  import { day, hms, sourceName } from '$lib/format';
  import Dialog from './Dialog.svelte';
  let { base, hash, path = null, onclose }: { base: string; hash: string; path?: string | null; onclose: () => void } = $props();
  let res = $state<StoredAnswer | null>(null);
  let err = $state('');
  // svelte-ignore state_referenced_locally
  api<StoredAnswer>(`${base}responses/${hash}`).then((r) => (res = r), (e) => (err = e instanceof ApiError ? e.sentence : 'Mandate could not load what the source said just now.'));
  const body = $derived(res ? JSON.stringify(res.body, null, 2) : '');
  const MAX = 6000;
</script>

<Dialog kicker="Where a number comes from" title="What the source said" {onclose}>
  <p class="muted">This is the answer exactly as it arrived, so anyone can check the number later.</p>
  {#if err}<p class="say">{err}</p>
  {:else if !res}<div class="skel" style="height:120px;border-radius:10px"></div>
  {:else}
    <dl class="kv">
      <dt>From</dt><dd>{sourceName[res.source] ?? res.source}</dd>
      <dt>{res.source === 'solana_rpc' ? 'Looked up at' : 'Asked'}</dt><dd class="addr">{res.endpoint}</dd>
      <dt>Fetched</dt><dd>{day(res.fetched_at)} {hms(res.fetched_at)}</dd>
      {#if path}<dt>Where in the answer</dt><dd class="addr">{path}</dd>{/if}
      <dt>Fingerprint</dt><dd class="addr">sha256 {res.hash.slice(0, 4)}...{res.hash.slice(-4)}</dd>
    </dl>
    {#if res.pruned}<p class="say">Mandate deletes full answers after 180 days. The number and where it came from are still kept.</p>
    {:else}<pre class="hash answer">{body.length > MAX ? body.slice(0, MAX) + '\n...' : body}</pre>{/if}
    {#if res.recorded}<p class="faint small">Sample data: this answer is from the day shown. Nothing here is live.</p>{/if}
  {/if}
  {#snippet actions()}<button class="btn alt" onclick={onclose}>Close</button>{/snippet}
</Dialog>

<style>
  .answer { background: var(--stock); padding: 12px; margin: 0; overflow: auto; max-height: 40vh; font-size: 12px; line-height: 1.6; border-radius: 10px; white-space: pre; }
  .small { font-size: 12px; }
</style>
