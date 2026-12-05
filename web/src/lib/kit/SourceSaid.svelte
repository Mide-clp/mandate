<!-- What the source said: the answer behind a number, kept exactly as it arrived, so the number can be checked later. -->
<script lang="ts">
  import { api, ApiError } from '$lib/api';
  import type { StoredAnswer } from '$lib/types';
  import { day, hms, sourceName } from '$lib/format';
  import Dialog from './Dialog.svelte';
  let { base, hash, onclose }: { base: string; hash: string; onclose: () => void } = $props();
  let res = $state<StoredAnswer | null>(null);
  let err = $state('');
  // svelte-ignore state_referenced_locally
  api<StoredAnswer>(`${base}responses/${hash}`).then((r) => (res = r), (e) => (err = e instanceof ApiError ? e.sentence : 'Mandate could not load what the source said just now.'));
  const body = $derived(res ? JSON.stringify(res.body, null, 2) : '');
  const MAX = 6000;
</script>

<Dialog title="What the source said" {onclose}>
  <p class="muted">This is the answer exactly as it arrived, so anyone can check the number later.</p>
  {#if err}<p>{err}</p>
  {:else if !res}<p class="faint">Loading…</p>
  {:else}
    <dl class="kv">
      <dt>From</dt><dd>{sourceName[res.source] ?? res.source}</dd>
      <dt>{res.source === 'solana_rpc' ? 'Looked up at' : 'Asked'}</dt><dd class="mono">{res.endpoint}</dd>
      <dt>Answered</dt><dd>{day(res.fetched_at)}, {hms(res.fetched_at)} UTC</dd>
      <dt>Fingerprint</dt><dd class="mono">sha256 {res.hash.slice(0, 4)}…{res.hash.slice(-4)}</dd>
    </dl>
    {#if res.pruned}<p>Mandate deletes full answers after 180 days. The number and where it came from are still kept.</p>
    {:else}<pre class="mono">{body.length > MAX ? body.slice(0, MAX) + '\n...' : body}</pre>{/if}
  {/if}
  <div class="acts"><button class="btn" onclick={onclose}>Close</button></div>
</Dialog>

<style>
  .kv { display: grid; grid-template-columns: 96px 1fr; gap: 4px 10px; margin: 14px 0 0; font-size: 14px; }
  .kv dt { color: var(--ink-3); }
  .kv dd { margin: 0; overflow-wrap: anywhere; }
  pre { background: var(--sunk); padding: 12px; margin: 14px 0 0; overflow: auto; max-height: 40vh; font-size: 12px; line-height: 1.6; border-radius: var(--r); white-space: pre; }
</style>
