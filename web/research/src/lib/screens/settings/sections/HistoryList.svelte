<!--
  HistoryList: every settings change, newest first (Settings plan section 9): what changed, from what to what, who
  and when, with Revert. Revert writes the old value back as a new change (so it can itself be undone) and names
  what it did. A change already reverted says so; a model's first price has nothing to go back to. New rows slide in.
  Props: changes (Change[]).
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import Button from '#lib/components/Button.svelte';
  import RelativeTime from '#lib/components/RelativeTime.svelte';
  import { useSettingsWrite } from '../write';
  import { revertChange, type Change } from '#lib/api/settings';

  let { changes }: { changes: Change[] } = $props();
  const w = useSettingsWrite();
  let errors = $state<Record<number, string>>({});
  let busy = $state<number | null>(null);

  function brief(v: unknown): string {
    if (v === null || v === undefined) return 'the default';
    if (typeof v === 'boolean') return v ? 'on' : 'off';
    if (typeof v === 'number' || typeof v === 'string') return String(v);
    if (Array.isArray(v)) return v.length ? v.map(brief).join(', ') : 'none';
    const o = v as Record<string, unknown>;
    if ('enabled' in o && 'provider' in o) return `${o.enabled ? 'on' : 'off'}${o.daily_cap_usd ? `, $${Number(o.daily_cap_usd).toFixed(2)} a day` : ''}`;
    if ('daily_usd' in o) return `$${Number(o.daily_usd).toFixed(2)} a day${o.monthly_usd ? `, $${Number(o.monthly_usd).toFixed(2)} a month` : ''}`;
    if ('version' in o && 'policy' in o) return `version ${o.version}`;
    if ('input_per_m' in o) return `$${Number(o.input_per_m).toFixed(2)} in, $${Number(o.output_per_m).toFixed(2)} out`;
    const s = JSON.stringify(v);
    return s.length > 60 ? `${s.slice(0, 57)}...` : s;
  }
  async function revert(c: Change) {
    busy = c.id;
    errors[c.id] = '';
    try {
      const r = await revertChange(c.id);
      await w.refresh();
      toast(`Reverted: ${c.label} is back to ${brief(c.old_value)} (change ${r.audit_id}).`);
    } catch (e) { errors[c.id] = (e as Error).message; }
    busy = null;
  }
</script>

<ol class="hist" data-component="HistoryList">
  {#each changes as c (c.id)}
    <li class="row fx-row" data-change={c.id}>
      <div class="what">
        <span class="t-body name">{c.label}</span>
        <span class="t-secondary muted">{brief(c.old_value)} to {brief(c.new_value)}{c.reason ? ` · ${c.reason}` : ''}</span>
        <span class="t-caption muted">By {c.actor} · <RelativeTime at={c.at} />{c.reverted_from ? ` · undid change ${c.reverted_from}` : ''}</span>
      </div>
      <div class="act">
        {#if c.reverted_by}
          <span class="t-caption muted">Undone by change {c.reverted_by}</span>
        {:else if c.can_revert}
          <Button size="sm" variant="neutral" pending={busy === c.id} pendingLabel="Reverting..." aria-label={`Revert change ${c.id}: ${c.label}`} onclick={() => revert(c)}>Revert</Button>
        {:else}
          <span class="t-caption muted">Nothing earlier to go back to</span>
        {/if}
        {#if errors[c.id]}<p class="t-caption err" role="alert">{errors[c.id]}</p>{/if}
      </div>
    </li>
  {:else}
    <li class="t-secondary muted empty">No change has been made here yet. Every change will show here with Revert.</li>
  {/each}
</ol>

<style>
  .hist { margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--size-2) var(--size-4); align-items: center; padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .what { display: grid; min-width: 0; gap: 2px; }
  .what .t-secondary { overflow-wrap: anywhere; }
  .name { font-weight: 500; }
  .muted { color: var(--fg-muted); }
  .act { display: grid; justify-items: end; gap: 2px; }
  .err { margin: 0; color: var(--fg-danger); }
  .empty { padding: var(--size-3) 0; }
  @media (prefers-reduced-motion: no-preference) { .row { animation: settings-row-in 360ms var(--ease-studio) both; } }
  @keyframes -global-settings-row-in { from { opacity: 0; translate: 0 6px; } }
</style>
