<!-- RulesTable (S04): Rule, Now, Limit, Last 7 days, Status, Checked. A 45 px sticky header on stock, 14 px weight
     500, sentence case, sort chevrons; broken rows first; every column sorts; the whole row opens the rule. Under
     Now and Limit one BulletBar on a labelled scale. On phone the cells stack in the same order with small labels,
     and the header row gives way to one Sort by select (44 px). -->
<script lang="ts">
  import type { Line } from '$lib/types';
  import Icon from '$lib/ui/Icon.svelte';
  import Help from '$lib/ui/Help.svelte';
  import BulletBar from './BulletBar.svelte';
  import WeekLine from './WeekLine.svelte';
  import StatusCell from './StatusCell.svelte';
  import { ceiling, fmtv, limitCell, margin, rank, reading, stateOf, text } from './rule';
  import { hhmm } from '$lib/format';
  import { ruleName, SORT_BY } from '$lib/words';
  let { lines, width, onopen }: { lines: Line[]; width: number; onopen: (l: Line) => void } = $props();
  type Col = { id: string; label: string; num?: boolean; help?: string; key: (l: Line) => number | string };
  const COLS: Col[] = [
    { id: 'rule', label: 'Rule', help: 'rule', key: (l) => ruleName(l) },
    { id: 'now', label: 'Now', num: true, key: (l) => margin(l) },
    { id: 'limit', label: 'Limit', num: true, key: (l) => l.threshold },
    { id: 'd7', label: 'Last 7 days', key: (l) => margin(l) },
    { id: 'status', label: 'Status', help: 'rule.status', key: (l) => rank[stateOf(l)] },
    { id: 'checked', label: 'Checked', key: (l) => (stateOf(l) === 'unchecked' ? 0 : 1) }
  ];
  let sort = $state<{ col: string; dir: 1 | -1 }>({ col: 'status', dir: 1 });
  const rows = $derived.by(() => {
    const col = COLS.find((k) => k.id === sort.col) ?? COLS[4];
    return lines.slice().sort((a, b) => {
      const ka = col.key(a), kb = col.key(b);
      const c = ka > kb ? 1 : ka < kb ? -1 : rank[stateOf(a)] - rank[stateOf(b)] || margin(a) - margin(b);
      return c * sort.dir;
    });
  });
  const phone = $derived(width < 700);
  const bw = $derived(phone ? Math.max(120, Math.floor(width - 40)) : 168);
  const sw = $derived(phone ? Math.max(120, Math.floor(width - 40)) : 132);
  const broken = $derived(lines.filter((l) => stateOf(l) === 'breach').length);
  function setSort(id: string) {
    sort = { col: id, dir: sort.col === id ? (sort.dir === 1 ? -1 : 1) : 1 };
  }
  const label = (s: string) => (s === 'breach' ? 'Broken' : s === 'tripping' ? 'Outside the limit' : s === 'unchecked' ? 'Could not check' : 'Within limit');
</script>

<div class="rtable" role="table" aria-label="Your rules, {broken} broken">
  <!-- on a phone the cards label their own values, so one Sort by select stands for the header row (cross-check finding 8) -->
  <label class="rt-sortp"><span>{SORT_BY}</span><select value={sort.col} onchange={(e) => (sort = { col: e.currentTarget.value, dir: 1 })}>{#each COLS as k (k.id)}<option value={k.id}>{k.label}</option>{/each}</select></label>
  <div class="rt-head" role="row">
    {#each COLS as k (k.id)}
      <span class="rt-h c-{k.id}" class:num={k.num} role="columnheader" aria-sort={sort.col === k.id ? (sort.dir > 0 ? 'ascending' : 'descending') : 'none'}>
        <button onclick={() => setSort(k.id)}>{k.label}<Icon name={sort.col === k.id ? (sort.dir > 0 ? 'down' : 'up') : 'sort'} /></button><Help label={k.label} />
      </span>
    {/each}
  </div>
  {#each rows as l, i (l.id)}
    {@const s = stateOf(l)}
    {@const v = reading(l)}
    <div class="rt-row rise-in {s === 'breach' ? 'breach' : s === 'holds' ? 'holds' : 'unchecked'}" role="row" tabindex="0" style="--i:{i}" aria-label="{ruleName(l)}. {label(s)}. Open the rule." onclick={() => onopen(l)} onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (onopen(l), e.preventDefault())}>
      <span class="c-rule" role="cell"><b>{ruleName(l)}</b><span>{text(l, lines)}</span></span>
      <span class="c-now num" class:breach={s === 'breach' || s === 'tripping'} role="cell"><span class="lab-ph">Now</span>{#if v == null}<span class="faint">Could not check</span>{:else}{fmtv(l, v)}{/if}</span>
      <span class="c-limit num" role="cell"><span class="lab-ph">Limit</span>{limitCell(l)}</span>
      <span class="c-bul" role="cell"><BulletBar {l} width={bw} /></span>
      <span class="c-d7" role="cell"><span class="lab-ph">Last 7 days</span><WeekLine {l} width={sw} /></span>
      <span class="c-status" role="cell"><StatusCell {l} /></span>
      <span class="c-checked num faint" role="cell"><span class="lab-ph">Checked</span>{s === 'unchecked' ? 'Tried ' : ''}{hhmm(l.checked_at ?? l.reading?.at)}</span>
    </div>
  {/each}
</div>
