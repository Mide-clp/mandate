<!--
  AlertRules: the price alert rule editor under the Watchlists alerts block (M7, forms skill rung 0 fields saved with
  one Save; the ConfirmDialog only for removing a list's own rule, which has no undo). Closed, it is one line saying
  the rule in plain words and a "Change the alert" control. Open, it reads as a sentence with the numbers in it:
  "Tell me when a coin falls [20]% or rises [50]% from where I added it, at most once every [6 hours], [to my phone]."
  Two targets: every list (the standing rule) or this list only, which is an extra rule on top of it. Leaving a field
  at 0 turns that direction off. Defaults for a new list rule copy the standing rule. Nothing here spends money.
  Props: rules (GET /api/alert-rules), list ({ id, name }).
  Hooks: [data-rule-editor], [data-rule-target], [data-rule-save].
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import Button from '#lib/components/Button.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import Segmented from '#lib/screens/settings/controls/Segmented.svelte';
  import { useSaveRule, useDeleteRule } from './query';
  import { apiWords } from './words';
  import type { AlertRule, RuleBody } from './api';

  let { rules, list }: { rules: AlertRule[] | undefined; list: { id: string; name: string } } = $props();
  const id = $props.id();
  const save = useSaveRule();
  const del = useDeleteRule();

  const standing = $derived(rules?.find((r) => r.type === 'price_vs_entry' && r.scope === 'global') ?? null);
  const own = $derived(rules?.find((r) => r.type === 'price_vs_entry' && r.scope === 'watchlist' && r.scope_id === list.id) ?? null);

  const EVERY = [{ v: 3600, label: 'hour' }, { v: 21600, label: '6 hours' }, { v: 86400, label: 'day' }];
  const SEND = [{ v: 'notify', label: 'to my phone' }, { v: 'digest', label: 'in the daily digest' }, { v: 'none', label: 'only on this page' }] as const;
  type Send = (typeof SEND)[number]['v'];

  const num = (v: unknown, d: number) => { const n = Number(v); return Number.isFinite(n) && n >= 0 ? n : d; };
  const sentence = (r: AlertRule | null): string => {
    if (!r) return 'No price alert is set.';
    if (!r.enabled) return 'Price alerts are off.';
    const down = num(r.params.down_pct, 0), up = num(r.params.up_pct, 0);
    const parts = [down > 0 ? `falls ${down}%` : '', up > 0 ? `rises ${up}%` : ''].filter(Boolean);
    if (!parts.length) return 'Price alerts are on but set to nothing.';
    const every = EVERY.find((e) => e.v === r.cooldown_seconds)?.label;
    const to = SEND.find((x) => x.v === r.channel)?.label ?? 'to my phone';
    return `You get a note when a coin ${parts.join(' or ')} from where you added it.${every ? ` At most once every ${every}, ${to.replace('my', 'your')}.` : ''}`;
  };

  let open = $state(false);
  let target = $state<'every' | 'list'>('every');
  let down = $state('20');
  let up = $state('50');
  let every = $state('21600');
  let send = $state<Send>('notify');
  let on = $state(true);
  let errs = $state<Record<string, string>>({});
  let formErr = $state('');

  function load(t: 'every' | 'list') {
    const r = t === 'list' ? (own ?? standing) : standing;
    down = String(num(r?.params.down_pct, 20));
    up = String(num(r?.params.up_pct, 50));
    every = String(r?.cooldown_seconds ?? 21600);
    send = (SEND.find((s) => s.v === r?.channel)?.v ?? 'notify') as Send;
    on = r?.enabled ?? true;
    errs = {}; formErr = '';
  }
  function start() { target = own ? 'list' : 'every'; load(target); open = true; }

  function check(): boolean {
    const e: Record<string, string> = {};
    const d = Number(down), u = Number(up);
    if (!/^\d+(\.\d+)?$/.test(down.trim()) || d > 95) e.down = 'Type a number from 0 to 95.';
    if (!/^\d+(\.\d+)?$/.test(up.trim()) || u > 1000) e.up = 'Type a number from 0 to 1000.';
    errs = e;
    return !Object.keys(e).length;
  }
  async function submit() {
    if (!check()) return;
    formErr = '';
    const body: RuleBody = { params: { down_pct: Number(down), up_pct: Number(up) }, channel: send, cooldown_seconds: Number(every), enabled: on };
    const rid = target === 'list' ? (own?.id ?? null) : (standing?.id ?? null);
    if (!rid) Object.assign(body, target === 'list' ? { scope: 'watchlist', scope_id: list.id, type: 'price_vs_entry' } : { scope: 'global', type: 'price_vs_entry' });
    try {
      await save.mutateAsync({ id: rid, body });
      open = false;
      toast(target === 'list' ? `Saved the alert for ${list.name}.` : 'Saved the alert for every list.');
    } catch (e) { formErr = `Not saved: ${apiWords((e as Error).message)}.`; }
  }
  let removeOpen = $state(false);
</script>

<div class="rules" data-rule-editor>
  {#if !open}
    <p class="t-secondary line">{sentence(standing)}{#if own} {list.name} also has its own: {sentence(own).replace(/^You get a note when/, 'a note when')}{/if}</p>
    <div><Button variant="link" size="sm" glyph="sliders-horizontal" aria-expanded={false} aria-controls={`${id}-form`} onclick={start}>Change the alert</Button></div>
  {:else}
    <form id={`${id}-form`} class="form" onsubmit={(e) => { e.preventDefault(); submit(); }} novalidate>
      <div class="target" data-rule-target={target}>
        <Segmented size="sm" label="Which lists the alert covers" bind:value={target} onchange={(v) => load(v)}
          options={[{ value: 'every', label: 'Every list' }, { value: 'list', label: `${list.name} only` }]} />
        <p class="t-caption muted">{target === 'list' ? `An extra alert for ${list.name}, on top of the one for every list.` : 'The alert every watched coin gets.'}</p>
      </div>
      <p class="sent t-body">
        <span>Tell me when a coin falls</span>
        <span class="num"><label class="sr-only" for={`${id}-down`}>Fall, in percent</label><input id={`${id}-down`} inputmode="decimal" bind:value={down} aria-invalid={!!errs.down} aria-describedby={errs.down ? `${id}-down-e` : undefined} />%</span>
        <span>or rises</span>
        <span class="num"><label class="sr-only" for={`${id}-up`}>Rise, in percent</label><input id={`${id}-up`} inputmode="decimal" bind:value={up} aria-invalid={!!errs.up} aria-describedby={errs.up ? `${id}-up-e` : undefined} />%</span>
        <span>from where I added it, at most once every</span>
        <span class="sel"><label class="sr-only" for={`${id}-every`}>How often at most</label>
          <select id={`${id}-every`} bind:value={every}>{#each EVERY as o (o.v)}<option value={String(o.v)}>{o.label}</option>{/each}</select></span>
        <span class="sel"><label class="sr-only" for={`${id}-send`}>Where it goes</label>
          <select id={`${id}-send`} bind:value={send}>{#each SEND as o (o.v)}<option value={o.v}>{o.label}</option>{/each}</select></span>.
      </p>
      {#if errs.down}<p id={`${id}-down-e`} class="t-caption err">The fall: {errs.down}</p>{/if}
      {#if errs.up}<p id={`${id}-up-e`} class="t-caption err">The rise: {errs.up}</p>{/if}
      <p class="t-caption muted">Leave a number at 0 to turn that direction off.</p>
      <label class="on t-secondary"><input type="checkbox" bind:checked={on} /> Alerts on</label>
      {#if formErr}<p class="t-caption err" role="alert">{formErr}</p>{/if}
      <div class="acts">
        <Button type="submit" variant="primary" size="sm" pending={save.isPending} pendingLabel="Saving..." data-rule-save>Save the alert</Button>
        <Button variant="link" size="sm" onclick={() => (open = false)}>Cancel</Button>
        {#if target === 'list' && own}<span class="spacer"></span><Button variant="destructive" size="sm" onclick={() => (removeOpen = true)}>Remove {list.name}'s alert</Button>{/if}
      </div>
    </form>
  {/if}
</div>

{#if own}
  <ConfirmDialog bind:open={removeOpen} key="rule-remove" kind="PRICE ALERT" title={`Remove the extra alert for ${list.name}?`}
    body={`Coins on ${list.name} keep the alert every list has. This cannot be undone; you can set a new one at any time.`}
    backOut="Keep it" confirm="Remove the alert" pendingLabel="Removing..."
    onconfirm={async () => { await del.mutateAsync({ id: own.id }); open = false; toast(`Removed the extra alert for ${list.name}.`); }} />
{/if}

<style>
  .rules { display: grid; gap: var(--size-2); }
  p { margin: 0; }
  .line, .muted { color: var(--fg-muted); }
  .err { color: var(--fg-danger); }
  .form { display: grid; gap: var(--size-3); padding: var(--size-3); border: 1px solid var(--fg); border-radius: var(--radius-md); box-shadow: 4px 4px 0 var(--card-shadow); }
  .target { display: grid; gap: var(--size-1); }
  .sent { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--size-1) var(--size-2); }
  .num { display: inline-flex; align-items: baseline; gap: 2px; }
  .num input { width: 4ch; padding: 0 2px; border: 0; border-bottom: 2px solid var(--fg); border-radius: 0; background: transparent; color: var(--fg); font: inherit; font-family: var(--font-mono); text-align: right; }
  .num input[aria-invalid="true"] { border-bottom-color: var(--fg-danger); }
  .sel select { padding: 0 2px; border: 0; border-bottom: 2px solid var(--fg); border-radius: 0; background: transparent; color: var(--fg); font: inherit; cursor: pointer; }
  input:focus-visible, select:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .on { display: inline-flex; align-items: center; gap: var(--size-2); cursor: pointer; }
  .on input { cursor: pointer; }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); }
  .spacer { flex: 1; }
</style>
