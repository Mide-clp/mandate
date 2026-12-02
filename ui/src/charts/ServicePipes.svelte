<!--
  ServicePipes: the AI services as pipes the work flows through (Activity desk card "AI services"). One row per
  company: its name, then a pipe. A usable pipe carries a steady flow of dashes left to right; a paused pipe is cut,
  with a closed valve, and the jobs waiting for it pile up as dots before the cut (up to eight drawn, the rest
  counted). A company with no key is drawn as an empty dashed pipe. The word after each pipe says the same thing,
  so the drawing is never the only signal. The flow runs only under motion; standing still it is a solid line.
  Props: services ({ name, state, waiting, cause }[]).
Shared by platform/ui (decision D23): it marks itself for its first-sight pile; Meme Desk passes its feeds (on schedule, late with signals piled at the cut, off). words maps each state to its word; a row may carry its own word.
  Props also: words ({ usable, paused, no_key }), waitingWord.
-->
<script lang="ts">
  import { reveal } from '../motion/reveal';
  let { services, words = { usable: 'usable', paused: 'paused', no_key: 'no key' }, waitingWord = 'waiting' }: {
    services: { name: string; state: 'usable' | 'paused' | 'no_key'; waiting: number; cause?: string; word?: string }[];
    words?: { usable: string; paused: string; no_key: string }; waitingWord?: string;
  } = $props();
  const word = (s: { state: string; cause?: string; word?: string }) => s.word ?? (s.state === 'usable' ? words.usable : s.state === 'no_key' ? words.no_key : (s.cause || words.paused).toLowerCase());
</script>

<ul class="pipes" data-component="ServicePipes" {@attach reveal(0)}>
  {#each services as s, i (s.name)}
    <li data-state={s.state} style:--d={`${i * 90}ms`}>
      <span class="nm">{s.name}</span>
      <span class="pipe" aria-hidden="true">
        {#if s.state === 'paused'}
          <span class="pile">{#each Array.from({ length: Math.min(8, s.waiting) }) as _, k (k)}<b style:--k={k}></b>{/each}</span>
          <span class="seg"></span><span class="valve"></span><span class="seg dead"></span>
        {:else}
          <span class="seg flow"><i></i></span>
        {/if}
      </span>
      <span class="w t-caption">{word(s)}{#if s.state === 'paused' && s.waiting}{` · ${s.waiting} ${waitingWord}`}{/if}</span>
    </li>
  {/each}
</ul>

<style>
  .pipes { display: grid; gap: var(--size-3); margin: 0; padding: 0; list-style: none; }
  li { display: grid; grid-template-columns: minmax(0, 80px) minmax(0, 1fr); grid-template-rows: auto auto; column-gap: var(--size-3); align-items: center; }
  .nm { grid-row: 1 / span 2; font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .pipe { position: relative; display: flex; align-items: center; height: 14px; }
  .seg { position: relative; flex: 1; height: 4px; border-radius: var(--radius-pill); background: var(--border); overflow: hidden; }
  .seg.flow { background: var(--fg-success); }
  .seg.flow i { position: absolute; inset: 0 0 0 -12px; background-image: repeating-linear-gradient(90deg, transparent 0 8px, var(--bg-app) 8px 12px); opacity: 0.55; }
  .seg.dead { background: transparent; box-shadow: inset 0 0 0 1px var(--border); }
  li[data-state="no_key"] .seg { background: transparent; box-shadow: inset 0 0 0 1px var(--fg-warning); }
  .valve { flex: none; width: 12px; height: 12px; margin: 0 var(--size-1); border-radius: var(--radius-pill); box-shadow: inset 0 0 0 2px var(--fg-danger); position: relative; }
  .valve::after { content: ""; position: absolute; left: 2px; right: 2px; top: 5px; height: 2px; background: var(--fg-danger); rotate: 45deg; }
  .pile { display: flex; gap: 2px; margin-right: var(--size-1); }
  .pile b { width: 5px; height: 5px; border-radius: var(--radius-pill); background: var(--fg); }
  .w { color: var(--fg-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  li[data-state="paused"] .w { color: var(--fg-danger); }
  .valve { transition: rotate 260ms var(--ease-studio); }
  @media (hover: hover) { :global(.pop:hover) .valve { rotate: 90deg; } }
  @media (prefers-reduced-motion: no-preference) {
    .seg.flow i { animation: ac-pipe-flow 900ms linear infinite; }
    :global([data-reveal="wait"]) .pile b { opacity: 0; }
    :global([data-reveal="in"]) .pile b { animation: ac-pile 320ms calc(260ms + var(--d) + var(--k) * 45ms) var(--ease-spring) backwards; }
  }
  @keyframes -global-ac-pipe-flow { to { translate: 12px 0; } }
  @keyframes -global-ac-pile { from { opacity: 0; translate: -14px 0; } }
</style>
