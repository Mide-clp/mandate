<!-- The team bar is at the top of every page of one Squads. The name and address are at left.
     The seven places are at right, with a line under the current place. Every Squads has all seven, for every visitor.
     On a phone, the name is above, and the places scroll sideways with the current place in view. -->
<script lang="ts">
  import { short } from '$lib/format';
  export type Place = 'now' | 'checkup' | 'coins' | 'members' | 'activity' | 'rules' | 'suggestions' | '';
  let { address, name = '', cur, waiting = 0 }: { address: string; name?: string; cur: Place; waiting?: number } = $props();
  const base = $derived(`/check/${encodeURIComponent(address)}`);
  const L = $derived<[Place, string, string][]>([
    ['now', 'Overview', base],
    ['checkup', 'Check-up', `${base}/checkup`],
    ['coins', 'Treasury research', `${base}/coins`],
    ['members', 'Members', `${base}/members`],
    ['activity', 'Activity', `${base}/activity`],
    ['rules', 'Rules', `${base}/rules`],
    ['suggestions', 'Suggestions', `${base}/suggestions`]
  ]);
  let bar: HTMLElement | undefined = $state();
  // Edge fades show that the places scroll. Right: more places are to the right. Left: the bar has scrolled.
  let fadeL = $state(false), fadeR = $state(false);
  const edges = () => {
    if (!bar) return;
    fadeL = bar.scrollLeft > 2;
    fadeR = bar.scrollLeft + bar.clientWidth < bar.scrollWidth - 2;
  };
  // The current place opens at the centre. It centres again when the open count makes its tab wider.
  $effect(() => {
    void cur;
    void waiting;
    const a = bar?.querySelector<HTMLElement>('[aria-current="page"]');
    if (a && bar && bar.scrollWidth > bar.clientWidth) bar.scrollLeft = a.offsetLeft - (bar.clientWidth - a.offsetWidth) / 2;
    edges();
  });
  $effect(() => {
    if (!bar) return;
    const ro = new ResizeObserver(edges);
    ro.observe(bar);
    return () => ro.disconnect();
  });
</script>

<nav class="teambar" aria-label="This Squads">
  <span class="tn"><b>{name || 'Squads'}</b><span class="mono">{short(address)}</span><a class="other" href="/check">Check another Squads</a></span>
  <span class="tl" class:fl={fadeL} class:fr={fadeR} bind:this={bar} onscroll={edges}>{#each L as [id, label, href] (id)}<a {href} aria-current={cur === id ? 'page' : undefined}>{label}{#if id === 'suggestions' && waiting > 0}<i class="ct" aria-label="{waiting} open">{waiting}</i>{/if}</a>{/each}</span>
</nav>

<style>
  .teambar { display: flex; align-items: center; justify-content: space-between; gap: 24px; margin: 0 0 28px; border-bottom: 1px solid var(--rule-2); min-height: 48px; }
  .tn { display: flex; align-items: baseline; gap: 10px; white-space: nowrap; min-width: 0; }
  .tn b { font: 500 19px var(--serif); overflow: hidden; text-overflow: ellipsis; }
  .tn .mono { font-size: 12.5px; color: var(--ink-3); }
  .tn .other { font-size: 13.5px; color: var(--ink-2); text-underline-offset: 3px; margin-left: 6px; }
  .tl { position: relative; display: flex; gap: 20px; overflow-x: auto; scrollbar-width: none; min-width: 0; }
  .tl::-webkit-scrollbar { display: none; }
  .tl.fr { mask-image: linear-gradient(to right, #000 calc(100% - 40px), transparent); }
  .tl.fl { mask-image: linear-gradient(to left, #000 calc(100% - 40px), transparent); }
  .tl.fl.fr { mask-image: linear-gradient(to right, transparent, #000 40px, #000 calc(100% - 40px), transparent); }
  .tl a { display: inline-flex; align-items: center; gap: 6px; height: 48px; color: var(--ink-2); text-decoration: none; font-weight: 500; white-space: nowrap; }
  .tl a:hover { color: var(--ink); }
  .tl a[aria-current='page'] { color: var(--ink); font-weight: 600; box-shadow: inset 0 -2px 0 var(--ink); }
  .ct { font: 700 11.5px var(--sans); font-style: normal; min-width: 18px; height: 18px; padding: 0 5px; border-radius: 9px; background: var(--ink); color: var(--paper); display: inline-grid; place-items: center; }
  @media (max-width: 1180px) {
    .teambar { flex-direction: column; align-items: stretch; gap: 2px; margin-bottom: 20px; }
    .tn { padding-top: 2px; }
    .tn .other { margin-left: auto; }
    .tl { gap: 20px; margin: 0 calc(-1 * var(--gut)); padding: 0 var(--gut); }
  }
</style>
