<!--
  Arm: a jointed arm for a close-up. Use it in place of the near arm of a Person (Person hideN) when the hand must
  reach, hover and press. It has an upper arm that turns at the shoulder and a forearm that turns at the elbow.
  Each is a separate moving part. Thus the film can put the hand at any point in reach.
  Angles are in degrees from the right direction. The forearm angle is relative to the upper arm.
  It uses the same sleeve, skin and scale as the person.
  Props: x, y (the shoulder), a1, a2 (rest angles), l1, l2 (lengths), w (sleeve width), tone (sleeve ramp), skin,
  k (data-k prefix: `${k}-up`, `${k}-fore`, `${k}-wrist`), wrist (the rest turn of the hand, so a held tool can stay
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
