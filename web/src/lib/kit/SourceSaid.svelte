<!-- Where a number came from: the source and the time it was read. -->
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
</script>

<Dialog title="Where this number came from" {onclose}>
  <p class="muted">Mandate keeps what each source said, with the time it was read, so the number can be checked later.</p>
  {#if err}<p>{err}</p>
  {:else if !res}<p class="faint">Loading…</p>
  {:else}
    <dl class="kv">
      <dt>From</dt><dd>{sourceName[res.source] ?? res.source}</dd>
      <dt>Read</dt><dd>{day(res.fetched_at)}, {hms(res.fetched_at)} UTC</dd>
    </dl>
  {/if}
  <div class="acts"><button class="btn" onclick={onclose}>Close</button></div>
</Dialog>

<style>
  .kv { display: grid; grid-template-columns: 96px 1fr; gap: 4px 10px; margin: 14px 0 0; font-size: 14px; }
  .kv dt { color: var(--ink-3); }
  .kv dd { margin: 0; overflow-wrap: anywhere; }
</style>
