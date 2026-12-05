<!-- The coin page's four tabs, each its own address: The call, Facts, Conditions (one condition is
     /coin/{id}/conditions/{n}) and Past calls. -->
<script lang="ts">
  let { q, cur }: { q: string; cur: 'call' | 'facts' | 'conditions' | 'calls' } = $props();
  const base = $derived(`/coin/${encodeURIComponent(q)}`);
  const TABS = [
    ['call', 'The call', ''],
    ['facts', 'Facts', '/facts'],
    ['conditions', 'Conditions', '/conditions'],
    ['calls', 'Past calls', '/calls']
  ] as const;
</script>

<nav class="tabs ctabs" aria-label="This coin">
  {#each TABS as [id, label, path] (id)}
    <a class="tab" href={base + path} aria-current={cur === id ? 'page' : undefined}>{label}</a>
  {/each}
</nav>

<style>
  .ctabs a { text-decoration: none; }
  .ctabs a[aria-current='page'] { color: var(--ink); font-weight: 600; box-shadow: inset 0 -2px 0 var(--accent); }
</style>
