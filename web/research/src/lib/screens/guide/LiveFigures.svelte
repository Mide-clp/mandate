<!--
  LiveFigures: the "Right now" block under a Guide feature, the mandate's own figures read live (live.svelte.ts):
  sign-off's switch and what a deep dive usually costs, each step's switch, each AI step's budget against today's
  spend, the data sources and how often each checks, the nightly clock, the Themes switch. Every value is the core's
  (its own words where it has them, "Running", "$0.01 of $0.10 today"); nothing is computed beyond formatting. When
  the mandate has not answered, the block says so instead of showing a number.
  Props: block (which figures), live (the Guide's live figures).
  Hooks: [data-live={block}], [data-live-row].
-->
<script lang="ts">
  import { dollars, every, type Live } from './live.svelte';
  import type { LiveBlock } from './features';
  let { block, live }: { block: LiveBlock; live: Live } = $props();
  const fig = $derived(live.fig);
  const ai = $derived(live.stages.filter((s) => s.key !== 'all'));
  type Row = { k: string; v: string; note?: string; tone?: 'wait' | 'off' };
  const rows = $derived.by((): Row[] => {
    switch (block) {
      case 'signoff': {
        const out: Row[] = [];
        if (live.signoffOn !== undefined) out.push({ k: 'Sign-off', v: live.signoffOn ? 'On: asks before each deep dive' : 'Off: high picks go straight to deep research', tone: live.signoffOn ? undefined : 'off' });
        if (fig.typical) out.push({ k: 'A deep dive lately', v: `usually ${fig.typical}` });
        if (fig.cap) out.push({ k: 'The most one may spend', v: fig.cap });
        return out;
      }
      case 'controls':
        return ai.map((s) => ({ k: s.label, v: s.state, note: s.ai ? undefined : 'No AI', tone: s.paused || s.off || s.held ? 'off' : s.waiting || s.at_budget ? 'wait' : undefined }));
      case 'budgets': {
        const out: Row[] = ai.map((s) => ({ k: s.label, v: s.ai ? (s.spent ?? (s.budget_usd != null ? `${dollars(s.spent_usd)} of ${dollars(s.budget_usd)} today` : 'Shares the daily cap')) : 'No AI, no cost', note: s.at_budget ? 'Waiting for budget' : undefined, tone: s.at_budget ? 'wait' : s.ai ? undefined : 'off' }));
        if (fig.daily) out.unshift({ k: 'Daily cap, all steps', v: fig.daily });
        return out;
      }
      case 'feeds':
        return live.feeds.map((f) => ({ k: f.label, v: f.enabled ? (every(f.every_minutes) ?? 'on its own schedule') : 'Off', note: f.reads, tone: f.enabled ? undefined : 'off' }));
      case 'nightly': {
        const out: Row[] = [];
        if (fig.facts) out.push({ k: 'Fresh facts gathered', v: fig.facts.replace(/^at /, 'every night at ') });
        if (fig.monitor) out.push({ k: 'Every condition checked', v: fig.monitor.replace(/^at /, 'every night at ') });
        return out;
      }
      case 'themes': {
        const out: Row[] = [];
        if (live.themesOn !== undefined) out.push({ k: 'Themes', v: live.themesOn ? 'On' : 'Off: switch it on in Controls', tone: live.themesOn ? undefined : 'off' });
        if (fig.themes) out.push({ k: 'Daily scan', v: fig.themes });
        if (fig.drafts) out.push({ k: 'Drafts a day', v: fig.drafts });
        return out;
      }
    }
  });
</script>

<section class="figs" data-live={block} aria-label="Right now, read live from Mandate">
  <p class="head t-label"><span class="dot" aria-hidden="true"></span>Right now <span class="muted">read live from Mandate</span></p>
  {#if rows.length}
    <dl class:wide={block === 'feeds'}>
      {#each rows as r (r.k)}
        <div class="row" data-live-row data-tone={r.tone}>
          <dt>{r.k}</dt>
          <dd><span class="v">{r.v}</span>{#if r.note}<span class="note">{r.note}</span>{/if}</dd>
        </div>
      {/each}
    </dl>
  {:else}
    <p class="none t-secondary">{live.ready ? 'Mandate gave no figures for this yet.' : 'Waiting for Mandate. No figure is shown until it answers.'}</p>
  {/if}
</section>

<style>
  .figs { display: grid; color: var(--fg); gap: var(--size-2); margin-top: var(--size-2); padding: var(--size-3) var(--size-4); border: 1px solid var(--border); border-radius: var(--radius-md); }
  .head { display: flex; align-items: center; gap: var(--size-2); margin: 0; }
  .muted { color: var(--fg-muted); }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--fg-success); }
  dl { display: grid; gap: 0; margin: 0; }
  .row { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); gap: var(--size-3); padding: 6px 0; border-top: 1px solid var(--border-subtle); }
  .row:first-child { border-top: 0; }
  dt { font-weight: 500; color: var(--fg); }
  dd { display: grid; gap: 2px; margin: 0; }
  .v { font-family: var(--font-mono); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .note { color: var(--fg-muted); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); }
  .row[data-tone="off"] .v { color: var(--fg-muted); }
  .row[data-tone="wait"] .v { color: var(--fg-warning); }
  .wide .row { grid-template-columns: minmax(0, 1fr); gap: 2px; }
  .wide dd { grid-template-columns: minmax(0, 1fr); }
  .none { margin: 0; color: var(--fg-muted); }
</style>
