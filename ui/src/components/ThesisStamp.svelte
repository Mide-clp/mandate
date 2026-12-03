<!--
  ThesisStamp: the thesis state as a rubber stamp (the asset page redesign, motion idea 3). INTACT, AT RISK or BROKEN in
  mono caps inside a double rule, set at a slight angle. When it first scrolls into view it inks in: it lands from
  1.06 to 1 with the angle settling, and the ink spreads (a soft glow that tightens); a broken stamp leaves a faint red
  bleed behind it. Under reduced motion it is simply there. The word is always text, so it reads without the colour.
  Shared by platform/ui (decision D23).
  Props: word (overrides the stamped word), id (optional, the summary bar's morph source), status ('intact' | 'at_risk' | 'broken' | 'unchecked' | 'none'), size ('lg' header, 'sm' summary bar).
  Hooks: [data-component="ThesisStamp"], [data-stamp={status}], [data-inked].
-->
<script lang="ts">
  import { motion } from '../motion/motion.svelte';
  import { onFirstSight } from '../motion/seen';

  type S = 'intact' | 'at_risk' | 'broken' | 'unchecked' | 'none';
  let { status, size = 'lg', id, word }: { status: S; size?: 'lg' | 'sm'; id?: string; /** The stamped word, when the console's differs ("Marked to zero", "Hit 14:02"). */ word?: string } = $props();
  const WORD: Record<S, string> = { intact: 'Intact', at_risk: 'At risk', broken: 'Broken', unchecked: 'Not checked yet', none: 'No thesis' };
  let inked = $state(false);

  function ink(node: HTMLElement) {
    if (size === 'sm' || motion.reduced || typeof IntersectionObserver === 'undefined') { inked = true; return; }
    return onFirstSight(node, (how) => {
      inked = true;
      if (how === 'jump') return;
      node.animate([
        { transform: 'scale(1.06) rotate(-5deg)', opacity: 0, filter: 'blur(1.5px)' },
        { transform: 'scale(0.99) rotate(-2.5deg)', opacity: 1, filter: 'blur(0.4px)', offset: 0.6 },
        { transform: 'scale(1) rotate(-2deg)', opacity: 1, filter: 'blur(0)' },
      ], { duration: 420, delay: 160, easing: 'cubic-bezier(0.22, 1, 0.36, 1)', fill: 'backwards' });
    });
  }
</script>

<span {id} class="stamp t-label" class:sm={size === 'sm'} data-component="ThesisStamp" data-stamp={status} data-inked={inked ? 'true' : undefined} {@attach ink}>
  {word ?? WORD[status]}
</span>

<style>
  .stamp { position: relative; display: inline-flex; align-items: center; height: var(--size-8); padding: 0 var(--size-3); white-space: nowrap; text-transform: var(--label-case);
    letter-spacing: var(--label-tracking); font-weight: 500; color: var(--fg); border: 2px solid currentColor; outline: 1px solid currentColor; outline-offset: 2px;
    border-radius: var(--radius-sm); rotate: -2deg; transform-origin: 50% 60%; }
  .stamp[data-stamp="intact"] { color: var(--fg-success-strong); }
  .stamp[data-stamp="at_risk"] { color: var(--fg-warning-strong); }
  .stamp[data-stamp="broken"] { color: var(--fg-danger-strong); }
  .stamp[data-stamp="unchecked"], .stamp[data-stamp="none"] { color: var(--fg-muted); }
  .stamp[data-stamp="broken"]::after { content: ""; position: absolute; inset: -10px -14px; z-index: -1; border-radius: 40%; background: radial-gradient(closest-side, var(--bg-danger-subtle), transparent); opacity: 0.9; pointer-events: none; }
  .sm { height: var(--size-6); padding: 0 var(--size-2); border-width: 1px; outline: 0; rotate: 0deg; }
  .sm::after { display: none; }
</style>
