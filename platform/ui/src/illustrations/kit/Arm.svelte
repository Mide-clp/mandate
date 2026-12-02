<!--
  Arm: a jointed arm for a close-up, drawn in place of a Person's near arm (Person hideN) when the hand has to reach,
  hover and press: an upper arm turning at the shoulder and a forearm turning at the elbow, each its own moving part,
  so the film can place the hand anywhere within reach. Angles are in degrees from pointing right, the forearm's
  relative to the upper arm. Drawn in the same sleeve and skin as the person, at the person's scale.
  Props: x, y (the shoulder), a1, a2 (resting angles), l1, l2 (lengths), w (sleeve width), tone (sleeve ramp), skin,
  k (data-k prefix: `${k}-up`, `${k}-fore`, `${k}-wrist`), wrist (the hand's resting turn, so a held tool can stay
  upright while the arm moves), hold (drawn in the hand).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  let { x, y, a1, a2, wrist = 0, l1 = 40, l2 = 38, w = 11, tone, skin, k, hold }: {
    x: number; y: number; a1: number; a2: number; wrist?: number; l1?: number; l2?: number; w?: number; tone: string; skin: string; k: string; hold?: Snippet;
  } = $props();
</script>

<g transform="translate({x} {y})">
  <g data-k="{k}-up" style="transform-box: view-box; transform-origin: 0px 0px; rotate: {a1}deg">
    <path class="{tone}2 ln" stroke-width={w} d="M0 0 L{l1} 0" />
    <g transform="translate({l1} 0)">
      <g data-k="{k}-fore" style="transform-box: view-box; transform-origin: 0px 0px; rotate: {a2}deg">
        <path class="{tone}2 ln" stroke-width={w * 0.86} d="M0 0 L{l2} 0" />
        <ellipse class={skin} cx={l2 + 3} cy="0" rx={w * 0.62} ry={w * 0.5} />
        <ellipse class={skin} cx={l2 + 1} cy={-w * 0.42} rx={w * 0.26} ry={w * 0.2} />
        {#if hold}<g transform="translate({l2 + 3} 0)"><g data-k="{k}-wrist" style="transform-box: view-box; transform-origin: 0px 0px; rotate: {wrist}deg">{@render hold()}</g></g>{/if}
      </g>
    </g>
  </g>
</g>
