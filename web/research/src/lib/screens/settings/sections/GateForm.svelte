<!--
  GateForm: the safety screen's thresholds (Settings plan, part 2), the quick checks every new find passes before any
  AI looks at it. A preset (Strict, Normal, Loose) fills the numbers; any number can then be changed. Before saving,
  the preview re-decides last week's finds under the new numbers ("9 of last week's 43 finds would have passed, up
  from 4"). Saving gives the thresholds a new version, stored on every screen run; Undo puts the old ones back.
  Props: gate (GateBody).
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import Segmented from '../controls/Segmented.svelte';
  import { useSettingsWrite } from '../write';
  import { putGate, previewGate, type GateBody, type GatePreview } from '#lib/api/settings';

  let { gate }: { gate: GateBody } = $props();
  const w = useSettingsWrite();

  type Field = { key: string; label: string; unit: string; pct?: boolean; int?: boolean };
  const FIELDS: Field[] = [
    { key: 'min_liquidity_usd', label: 'Least money in the trading pool', unit: 'USD' },
    { key: 'min_pair_age_days', label: 'Youngest trading pair', unit: 'days' },
    { key: 'max_top10_share', label: 'Most the top 10 holders may own', unit: '%', pct: true },
    { key: 'min_holders', label: 'Fewest holders', unit: 'holders', int: true },
    { key: 'min_vol_to_liq', label: 'Least daily trading against the pool', unit: 'times' },
    { key: 'max_vol_to_liq', label: 'Most daily trading against the pool', unit: 'times' },
    { key: 'min_lp_locked_pct', label: 'Least of the pool locked or burned', unit: '%' },
    { key: 'max_transfer_fee_pct', label: 'Highest transfer fee', unit: '%' },
    { key: 'min_tvl_usd', label: 'Least money a protocol holds (TVL)', unit: 'USD' },
    { key: 'max_tvl_drop_7d_pct', label: 'Biggest TVL drop in 7 days', unit: '%' },
    { key: 'min_commits_90d', label: 'Fewest code changes in 90 days', unit: 'commits', int: true },
    { key: 'min_market_cap_usd', label: 'Smallest market cap', unit: 'USD' },
    { key: 'max_market_cap_usd', label: 'Largest market cap', unit: 'USD' },
    { key: 'min_vol_to_mcap', label: 'Least daily trading against market cap', unit: 'times' },
    { key: 'soft_pass_share', label: 'Share of soft checks that must pass', unit: '%', pct: true },
  ];
  const shownOf = (f: Field, v: unknown) => (v === undefined || v === null ? '' : f.pct ? String(Math.round(Number(v) * 1000) / 10) : String(v));
  let draft = $state<Record<string, string>>({});
  let blocklist = $state<string | null>(null);
  const cur = (f: Field) => draft[f.key] ?? shownOf(f, gate.thresholds[f.key]);
  const blockText = $derived(blocklist ?? (gate.thresholds.blocklist ?? []).join('\n'));
  let preset = $state<string>('');
  let preview = $state<GatePreview | null>(null);
  let error = $state('');
  let busy = $state(false);

  function values(): Record<string, number | string[]> | null {
    const out: Record<string, number | string[]> = {};
    for (const f of FIELDS) {
      const t = cur(f).trim().replace(/[,\s]/g, '');
      if (!/^\d+(\.\d+)?$/.test(t)) { error = `${f.label} must be a number.`; return null; }
      out[f.key] = f.pct ? Number(t) / 100 : f.int ? Math.round(Number(t)) : Number(t);
    }
    out.blocklist = blockText.split(/[\n,]+/).map((x) => x.trim()).filter(Boolean);
    return out;
  }
  function applyPreset(p: string) {
    preset = p;
    const t = gate.presets[p];
    if (!t) return;
    const next: Record<string, string> = {};
    for (const f of FIELDS) next[f.key] = shownOf(f, t[f.key]);
    draft = next;
    void runPreview();
  }
  async function runPreview() {
    error = '';
    const v = values();
    if (!v) return;
    try { preview = await previewGate({ thresholds: v }); } catch (e) { error = (e as Error).message; }
  }
  async function save() {
    error = '';
    const v = values();
    if (!v) return;
    busy = true;
    const r = await w.run(() => putGate({ thresholds: v }), `Safety screen saved as a new version${preview ? `. ${preview.sentence}` : '.'}`, 'Undone. The previous thresholds are back.');
    busy = false;
    if (r.ok) { draft = {}; blocklist = null; preset = ''; } else error = r.error;
  }
  const dirty = $derived(Object.keys(draft).length > 0 || blocklist !== null);
  const nonce = $props.id();
</script>

<div class="gate" data-component="GateForm">
  <div class="top">
    <span class="t-label">Start from</span>
    <Segmented label="Start from a preset" value={preset} options={[{ value: 'strict', label: 'Strict' }, { value: 'normal', label: 'Normal' }, { value: 'loose', label: 'Loose' }]} onchange={applyPreset} />
    <span class="t-caption muted">Version in force: {gate.thresholds.version}{gate.custom ? ' (yours)' : ' (the defaults)'}</span>
  </div>
  <div class="grid">
    {#each FIELDS as f (f.key)}
      <label class="f" for={`${nonce}-${f.key}`}>
        <span class="t-secondary">{f.label}</span>
        <span class="inrow"><input id={`${nonce}-${f.key}`} class="in t-data" inputmode="decimal" value={cur(f)} oninput={(e) => (draft[f.key] = e.currentTarget.value)} /><span class="t-caption muted">{f.unit}</span></span>
      </label>
    {/each}
    <label class="f wide" for={`${nonce}-block`}>
      <span class="t-secondary">Never research these tokens or deployers, one per line</span>
      <textarea id={`${nonce}-block`} class="in area t-data" rows="3" value={blockText} oninput={(e) => (blocklist = e.currentTarget.value)}></textarea>
    </label>
  </div>
  {#if preview}<p class="t-body preview" aria-live="polite" data-preview="gate">{preview.sentence}</p>{/if}
  {#if error}<p class="t-caption err" role="alert">{error}</p>{/if}
  <div class="acts">
    <Button variant="neutral" onclick={runPreview}>Preview on last week's finds</Button>
    <Button pending={busy} pendingLabel="Saving..." unavailable={dirty ? undefined : 'Change a number or pick a preset to save.'} onclick={save}>Save the thresholds</Button>
    {#if dirty}<Button variant="link" onclick={() => { draft = {}; blocklist = null; preset = ''; preview = null; }}>Discard</Button>{/if}
  </div>
</div>

<style>
  .gate { display: grid; gap: var(--size-4); padding-top: var(--size-3); }
  .top, .acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3); }
  .muted { color: var(--fg-muted); }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(240px, 1fr)); gap: var(--size-3) var(--size-5); }
  .f { display: grid; gap: var(--size-1); align-content: start; min-width: 0; }
  .f.wide { grid-column: 1 / -1; }
  .inrow { display: flex; align-items: center; gap: var(--size-2); }
  .in { height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; width: 100%; max-width: 160px; min-width: 0; }
  .area { height: auto; max-width: 520px; padding: var(--size-2); resize: vertical; }
  .in:focus-visible { outline: 2px solid var(--ring); outline-offset: 1px; }
  @media (width < 1024px) { .in:not(.area) { height: var(--row-touch); } }
  .preview { margin: 0; padding: var(--size-3) var(--size-4); border-left: 2px solid var(--fg); background: var(--bg-subtle); }
  .err { margin: 0; color: var(--fg-danger); }
</style>
