<!--
  KnobForm: one section of typed settings (GET /api/settings/knobs), each drawn by its kind. A switch or a choice
  saves at once (rung 1) with an Undo toast; a number, time, text or list saves with its own Save button, or Enter,
  once changed. The server validates every value and its refusal is shown under the field as it is. Each row says
  in plain words what the setting does and who reads it, and offers "Back to default" when it was changed.
  Props: section (KnobSection), skip (keys drawn elsewhere on the page).
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import Segmented from '../controls/Segmented.svelte';
  import Toggle from '../controls/Toggle.svelte';
  import { useSettingsWrite } from '../write';
  import { putKnob, type Knob, type KnobSection } from '#lib/api/settings';

  let { section, skip = [] }: { section: KnobSection; skip?: string[] } = $props();
  const w = useSettingsWrite();
  const knobsShown = $derived(section.knobs.filter((k) => !skip.includes(k.key)));

  let drafts = $state<Record<string, string>>({});
  let errors = $state<Record<string, string>>({});
  let busy = $state<Record<string, boolean>>({});

  const text = (k: Knob): string => {
    const v = k.value;
    if (k.kind === 'list') return Array.isArray(v) ? v.join('\n') : '';
    if (k.kind === 'json') return JSON.stringify(v ?? {}, null, 1);
    return v === null || v === undefined ? '' : String(v);
  };
  const shown = (k: Knob) => drafts[k.key] ?? text(k);
  const dirty = (k: Knob) => k.key in drafts && drafts[k.key] !== text(k);
  const optLabel = (k: Knob, v: unknown) => k.options?.find((o) => o.value === v)?.label ?? String(v);
  const say = (k: Knob, v: unknown): string => {
    if (k.kind === 'boolean') return v ? 'on' : 'off';
    if (k.kind === 'choice') return optLabel(k, v);
    if (k.kind === 'list') return Array.isArray(v) && v.length ? v.map((x) => optLabel(k, x)).join(', ') : 'none';
    if (k.kind === 'time') return v ? String(v) : 'off';
    return `${v}${k.unit ? ` ${k.unit}` : ''}`;
  };

  async function save(k: Knob, value: unknown) {
    errors[k.key] = '';
    busy[k.key] = true;
    const r = await w.run(() => putKnob(k.key, value), `${k.label}: ${say(k, value)}.`, `Undone. ${k.label} is back to ${say(k, k.value)}.`);
    busy[k.key] = false;
    if (r.ok) delete drafts[k.key];
    else errors[k.key] = r.error;
  }
  function parsed(k: Knob): unknown {
    const t = shown(k).trim();
    if (k.kind === 'integer' || k.kind === 'number') return t === '' ? null : Number(t.replace(/[,\s]/g, ''));
    if (k.kind === 'list') return t.split(/[\n,]+/).map((x) => x.trim()).filter(Boolean);
    if (k.kind === 'json') { try { return JSON.parse(t); } catch { return t; } }
    return t;
  }
  function submit(k: Knob) {
    const v = parsed(k);
    if ((k.kind === 'integer' || k.kind === 'number') && (v === null || Number.isNaN(v))) { errors[k.key] = `${k.label} must be a number.`; return; }
    void save(k, v);
  }
  function toggleOption(k: Knob, opt: string) {
    const cur = Array.isArray(k.value) ? (k.value as string[]) : [];
    const next = cur.includes(opt) ? cur.filter((x) => x !== opt) : [...cur, opt];
    void save(k, next);
  }
  const nonce = $props.id();
  const fid = (k: Knob) => `${nonce}-${k.key}`;
</script>

<div class="knobs" data-component="KnobForm" data-section={section.id}>
  {#each knobsShown as k (k.key)}
    <div class="row fx-row" data-knob={k.key}>
      <div class="text">
        {#if k.kind === 'boolean'}
          <span class="t-body name" id={`${fid(k)}-l`}>{k.label}</span>
        {:else if k.kind === 'choice' || (k.kind === 'list' && k.options)}
          <span class="t-body name" id={`${fid(k)}-l`}>{k.label}</span>
        {:else}
          <label class="t-body name" for={fid(k)}>{k.label}</label>
        {/if}
        {#if k.help}<p class="t-secondary help" id={`${fid(k)}-h`}>{k.help}</p>{/if}
        <p class="t-caption meta">Read by {k.read_by}{k.is_default ? '' : ` · changed from the default (${say(k, k.default)})`}</p>
      </div>
      <div class="ctl">
        {#if k.kind === 'boolean'}
          <Toggle label={k.label} hideLabel checked={Boolean(k.value)} onchange={(v) => save(k, v)} />
        {:else if k.kind === 'choice' && (k.options?.length ?? 0) <= 3 && (k.options ?? []).every((o) => o.label.length <= 16)}
          <Segmented label={k.label} value={String(k.value)} options={k.options ?? []} onchange={(v) => save(k, v)} />
        {:else if k.kind === 'choice'}
          <select class="in sel" aria-labelledby={`${fid(k)}-l`} value={String(k.value)} onchange={(e) => save(k, e.currentTarget.value)}>
            {#each k.options ?? [] as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
          </select>
        {:else if k.kind === 'list' && k.options}
          <div class="chips" role="group" aria-labelledby={`${fid(k)}-l`}>
            {#each k.options as o (o.value)}
              {@const on = Array.isArray(k.value) && (k.value as string[]).includes(o.value)}
              <button type="button" class="chip" aria-pressed={on} onclick={() => toggleOption(k, o.value)}>{o.label}</button>
            {/each}
          </div>
        {:else}
          <div class="field">
            {#if k.kind === 'list' || k.kind === 'json'}
              <textarea id={fid(k)} class="in area t-data" rows={k.kind === 'json' ? 5 : 3} aria-describedby={k.help ? `${fid(k)}-h` : undefined}
                value={shown(k)} oninput={(e) => (drafts[k.key] = e.currentTarget.value)}></textarea>
            {:else}
              <input id={fid(k)} class="in t-data" class:short={k.kind !== 'text'} aria-describedby={k.help ? `${fid(k)}-h` : undefined}
                inputmode={k.kind === 'integer' || k.kind === 'number' ? 'decimal' : undefined} placeholder={k.kind === 'time' ? 'HH:MM' : undefined}
                value={shown(k)} oninput={(e) => (drafts[k.key] = e.currentTarget.value)} onkeydown={(e) => { if (e.key === 'Enter' && dirty(k)) submit(k); }} />
              {#if k.unit}<span class="t-secondary unit">{k.unit}</span>{/if}
            {/if}
            {#if dirty(k)}<Button size="sm" pending={busy[k.key]} pendingLabel="Saving..." onclick={() => submit(k)}>Save</Button>{/if}
          </div>
        {/if}
        {#if !k.is_default}<Button size="sm" variant="link" onclick={() => save(k, null)}>Back to default</Button>{/if}
        {#if errors[k.key]}<p class="t-caption err" role="alert">{errors[k.key]}</p>{/if}
      </div>
    </div>
  {/each}
</div>

<style>
  .knobs { display: grid; padding-top: var(--size-2); }
  .row { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: var(--size-2) var(--size-6); padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); align-items: start; }
  @media (width < 1024px) { .row { grid-template-columns: minmax(0, 1fr); } }
  .text { display: grid; gap: 2px; min-width: 0; }
  .name { font-weight: 500; }
  .help, .meta { margin: 0; color: var(--fg-muted); max-width: 60ch; }
  .ctl { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); min-width: 0; }
  .field { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); min-width: 0; width: 100%; }
  .in { height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; min-width: 0; width: 100%; max-width: 420px; }
  .in.short { max-width: 140px; }
  .area { height: auto; padding: var(--size-2); resize: vertical; }
  .sel { cursor: pointer; max-width: 320px; }
  .in:focus-visible { outline: 2px solid var(--ring); outline-offset: 1px; }
  @media (width < 1024px) { .in:not(.area) { height: var(--row-touch); } }
  .unit { color: var(--fg-muted); }
  .chips { display: flex; flex-wrap: wrap; gap: var(--size-1); }
  .chip { height: var(--size-8); padding: 0 var(--size-3); border: 1px solid var(--border); border-radius: var(--radius-pill); background: var(--bg-app); color: var(--fg-muted); font: inherit; font-size: var(--text-secondary); cursor: pointer; }
  .chip[aria-pressed="true"] { background: var(--fg); border-color: var(--fg); color: var(--bg-app); }
  .chip:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  @media (hover: hover) { .chip[aria-pressed="false"]:hover { color: var(--fg); border-color: var(--fg); } }
  @media (width < 1024px) { .chip { height: var(--row-touch); } }
  @media (prefers-reduced-motion: no-preference) { .chip[aria-pressed="true"] { animation: settings-chip-in 320ms var(--ease-studio) both; } }
  @keyframes -global-settings-chip-in { from { scale: 0.92; } }
  .err { margin: 0; width: 100%; color: var(--fg-danger); }
</style>
