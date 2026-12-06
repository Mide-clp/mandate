<!-- The team bar: the first thing on every page of one Squads. The team's name and address at left, its places at
     right, the current one underlined. A Squads nobody keeps as rules has two places, Check-up and Treasury research. -->
<script lang="ts">
  import { short } from '$lib/format';
  type Place = 'now' | 'checkup' | 'coins' | 'proposals' | 'rules' | '';
  let { address, name = '', kept, cur, waiting = 0 }: { address: string; name?: string; kept: boolean; cur: Place; waiting?: number } = $props();
  const base = $derived(`/check/${encodeURIComponent(address)}`);
  const L = $derived<[Place, string, string][]>(
    kept
      ? [['now', 'Now', base], ['checkup', 'Check-up', `${base}/checkup`], ['coins', 'Treasury research', `${base}/coins`], ['proposals', 'Proposals', `${base}/proposals`], ['rules', 'Rules', `${base}/rules`]]
      : [['checkup', 'Check-up', base], ['coins', 'Treasury research', `${base}/coins`]]
  );
</script>

<nav class="teambar" aria-label="This Squads">
  <span class="tn"><b>{name || 'Squads'}</b><span class="mono">{short(address)}</span></span>
  <span class="tl">{#each L as [id, label, href] (id)}<a {href} aria-current={cur === id ? 'page' : undefined}>{label}{#if id === 'proposals' && waiting > 0}<i class="ct" aria-label="{waiting} waiting">{waiting}</i>{/if}</a>{/each}</span>
</nav>

<style>
  .teambar { display: flex; align-items: center; justify-content: space-between; gap: 24px; margin: 0 0 28px; border-bottom: 1px solid var(--rule-2); min-height: 48px; }
  .tn { display: flex; align-items: baseline; gap: 10px; white-space: nowrap; }
  .tn b { font: 500 19px var(--serif); }
  .tn .mono { font-size: 12.5px; color: var(--ink-3); }
  .tl { display: flex; gap: 22px; overflow-x: auto; scrollbar-width: none; }
  .tl::-webkit-scrollbar { display: none; }
  .tl a { display: inline-flex; align-items: center; gap: 6px; height: 48px; color: var(--ink-2); text-decoration: none; font-weight: 500; white-space: nowrap; }
  .tl a:hover { color: var(--ink); }
  .tl a[aria-current='page'] { color: var(--ink); font-weight: 600; box-shadow: inset 0 -2px 0 var(--ink); }
  .ct { font: 700 11.5px var(--sans); font-style: normal; min-width: 18px; height: 18px; padding: 0 5px; border-radius: 9px; background: var(--ink); color: var(--paper); display: inline-grid; place-items: center; }
  @media (max-width: 860px) {
    .teambar { flex-direction: column; align-items: stretch; gap: 2px; margin-bottom: 20px; }
    .tn { padding-top: 2px; }
    .tl { gap: 20px; margin: 0 calc(-1 * var(--gut)); padding: 0 var(--gut); }
  }
</style>
