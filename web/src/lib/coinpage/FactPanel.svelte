<!-- One fact in the panel: its label and number, its daily numbers, its source, and where the note uses it. -->
<script lang="ts">
  import Icon from '$lib/ui/Icon.svelte';
  import { getEvidence } from '$lib/state/evidence.svelte';
  import { ddt } from '$lib/desk';
  import { getCoinView } from './view.svelte';
  import Spark from './Spark.svelte';

  let { n }: { n: number } = $props();
  const v = getCoinView();
  const ev = getEvidence();
  const f = $derived(v.d?.facts.find((x) => x.n === n) ?? null);
  const ready = $derived(v.d?.state === 'ready');
  const src = $derived(v.sourceId(n));
  const used = $derived(
    (f?.used ?? []).map((u) => {
      if (u === 'for') return 'The case for';
      if (u === 'against') return 'The case against';
      const k = v.d?.conditions.find((c) => `cond:${c.n}` === u);
      return k ? `A condition: ${k.text}` : '';
    }).filter(Boolean)
  );
</script>

{#if f}
  <div><div class="lab">{f.label}</div><div class="big" style="margin-top:6px">{f.display}</div>{#if f.sub}<p class="muted" style="margin:6px 0 0;font-size:13px">{f.sub}</p>{/if}</div>
  {#if f.trend.length > 1}<div><div class="lab">Each day since Mandate began</div><div class="pchart" style="margin-top:6px"><Spark t={f.trend} w={320} h={56} /></div></div>{/if}
  <div><div class="lab">Source</div><dl class="kv" style="margin-top:2px"><dt>From</dt><dd>{f.source}</dd><dt>Answered</dt><dd>{ddt(f.as_of)}</dd>{#if f.where}<dt>Where</dt><dd class="wh">{f.where}</dd>{/if}</dl></div>
  <div style="display:flex;gap:8px;align-items:center;justify-content:space-between;flex-wrap:wrap">
    {#if src != null && ev}<button class="btn alt sm" onclick={() => ev.show(src)}><Icon name="look" />See what the source said</button>{/if}
    {#if f.source === 'CoinGecko'}<span class="faint" style="font-size:12px">Data by CoinGecko API</span>{/if}
  </div>
  {#if ready}
    <div><div class="lab">Used in this note</div>
      {#if used.length}<ul style="margin:6px 0 0;padding-left:18px;line-height:1.6">{#each used as u, i (i)}<li>{u}</li>{/each}</ul>
      {:else}<p class="muted" style="margin:6px 0 0">No claim or condition in the note rests on this fact.</p>{/if}
    </div>
  {/if}
{/if}

<style>
  .wh { word-break: break-word; font-size: 12px; }
</style>
