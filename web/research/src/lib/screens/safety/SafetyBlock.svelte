<!--
  SafetyBlock: the token safety check in a few plain lines (M7; it replaces the old app's token intelligence). The
  heading "Safety" with the overall word stamped beside it (Looks clean, Worth a closer look, Red flags, Not checked:
  glyph, word and tone, never colour alone); one sentence per check (who can make more or freeze, the largest wallets,
  holders, money in the pools, a day's trading); the market cap; then when it was checked, RugCheck and Solscan for a
  closer look, and Check again. While the core reads the chain a scan line runs over three ruled lines; the sentences
  then ink in one after another and the verdict stamps down (reduced motion: they just appear). Read only: nothing
  here buys, sells or spends AI money.
  Props: subject (id), name (for the accessible names), compact (the coin panel's tighter spacing).
  Hooks: [data-safety={subject}], [data-safety-level], [data-safety-line={key}].
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import Glyph, { type GlyphName } from '#lib/components/Glyph.svelte';
  import { swapIn } from '#lib/motion/choreo';
  import { useSafety, useRecheck } from './query';
  import { OVERALL, line, marketLine, footer } from './words';
  import type { SafetyLevel } from './api';

  let { subject, name, compact = false }: { subject: string; name: string; compact?: boolean } = $props();
  const uid = $props.id();
  const q = useSafety(() => subject);
  const recheck = useRecheck();
  const r = $derived(q.data ?? null);
  const verdict = $derived(r && r.applicable ? OVERALL[r.level] : null);
  const MARK: Record<SafetyLevel, GlyphName> = { ok: 'check', watch: 'circle-alert', risk: 'octagon-alert', unknown: 'circle-help' };
  const WORD: Record<SafetyLevel, string> = { ok: 'fine', watch: 'worth a look', risk: 'red flag', unknown: 'not checked' };

  let busy = $state(false);
  let err = $state('');
  async function again() {
    if (busy) return;
    busy = true; err = '';
    try { await recheck(subject); } catch (e) { err = `Could not check again: ${(e as Error).message}.`; } finally { busy = false; }
  }
</script>

<section class="safety" class:compact data-safety={subject} data-safety-level={r?.level} aria-labelledby={`${uid}-h`} aria-busy={q.isPending}>
  <header class="head">
    <h3 id={`${uid}-h`} class="t-label bh">Safety</h3>
    {#if verdict}
      {#key r?.checked_at}<span class="verdict" data-tone={verdict.tone}><Glyph name={verdict.glyph} />{verdict.word}</span>{/key}
    {/if}
  </header>

  {#if q.isPending}
    <div class="scan" role="status" aria-label={`Reading ${name} from the chain`}><i></i><i></i><i></i></div>
  {:else if q.isError}
    <p class="t-secondary muted">The safety check is not answering: {(q.error as Error).message}.</p>
    <div class="foot"><Button variant="link" size="sm" onclick={() => q.refetch()}>Try again</Button></div>
  {:else if r && !r.applicable}
    <p class="t-secondary muted">{r.reason}</p>
  {:else if r}
    <ul class="lines" aria-label={`Safety of ${name}`}>
      {#each r.checks as c, i (c.key)}
        <li data-safety-line={c.key} data-level={c.level} in:swapIn={{ i }}>
          <span class="mark"><Glyph name={MARK[c.level]} label={WORD[c.level]} /></span><span>{line(c, r)}</span>
        </li>
      {/each}
    </ul>
    {#if marketLine(r)}<p class="t-caption muted">{marketLine(r)}</p>{/if}
    <div class="foot">
      <span class="t-caption muted" data-mask>{footer(r)}</span>
      <span class="links">
        {#each r.links.filter((l) => l.label !== 'DexScreener') as l (l.url)}
          <Button variant="neutral" size="sm" href={l.url} target="_blank" rel="noopener noreferrer" glyph="external-link">{l.label}</Button>
        {/each}
        <Button variant="ghost" size="sm" glyph="rotate-cw" pending={busy} pendingLabel="Checking..." onclick={again}>Check again</Button>
      </span>
    </div>
    {#if err}<p class="t-caption err" role="alert">{err}</p>{/if}
  {/if}
</section>

<style>
  .safety { display: grid; gap: var(--size-2); padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); min-width: 0; }
  .head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3); }
  .bh { margin: 0; color: var(--fg-muted); }
  p { margin: 0; }
  .muted { color: var(--fg-muted); }
  .err { color: var(--fg-danger); }
  .verdict { display: inline-flex; align-items: center; gap: 6px; padding: 2px 8px; border: 1px solid currentColor; font-size: var(--text-secondary); line-height: var(--text-secondary-lh); font-weight: 500;
    clip-path: polygon(4px 0, 100% 0, 100% calc(100% - 4px), calc(100% - 4px) 100%, 0 100%, 0 4px); }
  .verdict[data-tone="ok"] { color: var(--fg-success); }
  .verdict[data-tone="warning"] { color: var(--fg-warning); }
  .verdict[data-tone="danger"] { color: var(--fg-danger); }
  .verdict[data-tone="muted"] { color: var(--fg-muted); }
  .lines { display: grid; gap: var(--size-1); margin: 0; padding: 0; list-style: none; }
  .lines li { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--size-2); align-items: baseline; }
  .mark { display: inline-flex; align-self: center; }
  [data-level="ok"] .mark { color: var(--fg-success); }
  [data-level="watch"] .mark { color: var(--fg-warning); }
  [data-level="risk"] .mark { color: var(--fg-danger); }
  [data-level="unknown"] .mark { color: var(--fg-muted); }
  [data-level="risk"] { font-weight: 500; }
  .foot { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-2); }
  .links { display: flex; flex-wrap: wrap; gap: var(--size-2); }
  .compact { gap: var(--size-1); }
  .scan { position: relative; display: grid; gap: var(--size-2); padding: var(--size-1) 0; overflow: hidden; }
  .scan i { display: block; height: 10px; border-bottom: 1px solid var(--border-subtle); }
  .scan i:nth-child(2) { width: 80%; }
  .scan i:nth-child(3) { width: 60%; }
  .scan::after { content: ""; position: absolute; top: 0; bottom: 0; left: 0; width: 2px; background: var(--fg); opacity: 0.6; }
  @media (prefers-reduced-motion: no-preference) {
    .scan::after { animation: safety-scan 1200ms var(--ease-studio) infinite; }
    .verdict { animation: safety-stamp 260ms var(--ease-enter) 380ms both; }
  }
  @keyframes -global-safety-scan { from { translate: 0 0; } to { translate: 100cqw 0; } }
  @keyframes -global-safety-stamp { from { opacity: 0; scale: 1.18; rotate: -4deg; } to { opacity: 1; scale: 1; rotate: 0deg; } }
  .scan { container-type: inline-size; }
</style>
