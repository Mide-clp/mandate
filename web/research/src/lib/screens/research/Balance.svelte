<!--
  Balance: the Claims stage. One row per asset: claims against grow left from a centre rule, claims for grow right;
  direct data drawn solid, other sources lighter. Hover tips the row; click or Up and Down pick it (the picked row
  is in ink with a halo that breathes when the stage is idle). Changing set slides rows in from the side you went.
  Props: items ({ key, label, pro, con, proDirect, conDirect }), picked, dir, setKey, label, onpick(key).
-->
<script lang="ts">
  import { motion } from '#lib/motion.svelte';
  export type BalanceItem = { key: string; label: string; pro: number; con: number; proDirect: number; conDirect: number };
  let { items, picked = null, dir = 1, setKey = '', label, onpick }: { items: BalanceItem[]; picked?: string | null; dir?: number; setKey?: string; label: string; onpick: (k: string) => void } = $props();
  const max = $derived(Math.max(1, ...items.flatMap((i) => [i.pro, i.con])));
  const w = (n: number) => `${(n / max) * 82}%`;
  function keys(e: KeyboardEvent) {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    e.preventDefault();
    const i = items.findIndex((x) => x.key === picked);
    const n = items[Math.max(0, Math.min(items.length - 1, (i < 0 ? 0 : i) + (e.key === 'ArrowDown' ? 1 : -1)))];
    if (n) onpick(n.key);
  }
  function enter(_n: Element) {
    if (motion.reduced) return { duration: 0 };
    return { duration: 420, css: (t: number) => { const e = 1 + 2.2 * (t - 1) ** 3 + 1.2 * (t - 1) ** 2; return `opacity: ${Math.min(1, t * 2)}; transform: translateX(${(1 - e) * dir * 40}px);`; } };
  }
</script>

<div class="bal" data-component="Balance" role="listbox" tabindex="0" aria-label={label} onkeydown={keys}>
  <div class="hd t-label" aria-hidden="true"><span></span><span class="l">Against</span><span class="r">For</span><span></span></div>
  {#key setKey}
    <div in:enter>
      {#each items as it (it.key)}
        <div class="row" class:on={it.key === picked} role="option" tabindex="-1" aria-selected={it.key === picked} aria-label={`${it.label}: ${it.pro} for, ${it.con} against`}
          onclick={() => onpick(it.key)} onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') onpick(it.key); }}>
          <span class="nm">{it.label}</span>
          <span class="side con" style:--w={w(it.con)}><i class="soft" style:width={w(it.con)}></i><i class="hard" style:width={w(it.conDirect)}></i><b class="t-data">{it.con || ''}</b></span>
          <span class="side pro" style:--w={w(it.pro)}><i class="soft" style:width={w(it.pro)}></i><i class="hard" style:width={w(it.proDirect)}></i><b class="t-data">{it.pro || ''}</b></span>
          <span class="t-data tot">{it.pro + it.con}</span>
        </div>
      {/each}
    </div>
  {/key}
</div>

<style>
  .bal { display: grid; outline: none; }
  .bal:focus-visible { box-shadow: 0 0 0 2px var(--ring); border-radius: var(--radius-md); }
  .hd, .row { display: grid; grid-template-columns: minmax(0, 220px) minmax(0, 1fr) minmax(0, 1fr) 48px; align-items: center; column-gap: 0; }
  .hd { padding-bottom: var(--size-2); color: var(--fg-muted); border-bottom: 1px solid var(--fg); }
  .hd .l { text-align: right; padding-right: var(--size-3); }
  .hd .r { padding-left: var(--size-3); }
  .row { position: relative; height: 36px; border-bottom: 1px solid var(--border-subtle); cursor: default; }
  .row::after { content: ""; position: absolute; inset: 0; background: var(--fg); opacity: 0; pointer-events: none; }
  .row:hover::after { opacity: var(--layer-hover); }
  .row.on::after { opacity: var(--layer-focus); }
  .row.on { box-shadow: inset 2px 0 0 var(--fg); }
  :global([data-idle]) .row.on::after { animation: breathe 2400ms var(--ease-in-place) infinite; }
  @media (prefers-reduced-motion: reduce) { :global([data-idle]) .row.on::after { animation: none; } }
  .nm { padding-left: var(--size-3); min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 500; }
  .side { position: relative; display: flex; align-items: center; height: 100%; }
  .con { justify-content: flex-end; border-right: 1px solid var(--fg); }
  .side i { position: absolute; top: 11px; height: 14px; }
  .con i { right: 0; }
  .pro i { left: 0; }
  .soft { background: var(--fg); opacity: .28; }
  .con .soft { background: var(--fg-danger); }
  .con .hard { background: var(--fg-danger); }
  .pro .hard { background: var(--fg); }
  .side { overflow: visible; }
  .side b { position: absolute; z-index: 1; font-weight: 500; }
  .con b { right: calc(var(--w) + 6px); }
  .pro b { left: calc(var(--w) + 6px); }
  .tot { text-align: right; color: var(--fg-muted); }
  @media (width < 1024px) { .hd, .row { grid-template-columns: minmax(0, 34%) minmax(0, 1fr) minmax(0, 1fr) 28px; } .nm { padding-left: var(--size-2); } }
</style>
