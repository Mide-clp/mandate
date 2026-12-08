<!--
  SignoffGate: the sign-off post next to the belt to the research hub. A small booth on its own pad.
  A striped barrier arm goes across the belt. When the arm is down, the find waits for you.
  A lamp on the roof becomes green when you say Research this.
  Its front face shows the two answers as lamps: a tick and a cross.
  Moving parts: so-bar (the arm, which turns about its hinge), so-lamp (the green light).
  It is drawn at its own origin (the centre of the pad on the floor).
  Props: open (draw the arm up and the lamp lit, for a still image that shows the yes), axis (the direction of the
  arm in the world: 'x' or '-x' (from the +x or -x face of the booth), across a belt along y; 'y', across a belt
  along x).
-->
<script module lang="ts">
  export const GATE_UP = { x: -112, '-x': 72, y: 112 } as const;
</script>

<script lang="ts">
  import Box from '../Box.svelte';
  import Prism from '../Prism.svelte';
  import { P, pts, ngon } from '../iso';
  let { open = false, axis = 'x' }: { open?: boolean; axis?: 'x' | '-x' | 'y' } = $props();
  const uid = $props.id();
  // The hinge is on the +x (or +y) face of the booth, 30 units up. The arm extends 52 along that axis, across the belt.
  const H = $derived(axis === 'x' ? P(9, 0, 30) : axis === '-x' ? P(-9, 0, 30) : P(0, 9, 30));
  const E = $derived(axis === 'x' ? P(61, 0, 30) : axis === '-x' ? P(-61, 0, 30) : P(0, 61, 30));
  const L = $derived(Math.hypot(E[0] - H[0], E[1] - H[1]));
  const A = $derived((Math.atan2(E[1] - H[1], E[0] - H[0]) * 180) / Math.PI);
  // Up is a turn toward the sky: back over the hinge for an arm that points down-right, forward for an arm that
  // points down-left, and a short turn for an arm that points up-left. It is exported so the film uses the same angle.
  const UP = $derived(GATE_UP[axis]);
</script>

<defs>
  <radialGradient id="{uid}-go"><stop offset="0" class="sg1" stop-opacity="1" /><stop offset="1" class="sg1" stop-opacity="0" /></radialGradient>
  <pattern id="{uid}-hz" width="12" height="6" patternUnits="userSpaceOnUse"><rect class="ppr" width="12" height="6" /><rect class="rd2" width="6" height="6" /></pattern>
</defs>
<Prism shape={ngon(0, 0, 17, 28)} z={-10} h={10} ramp="sl" top="flr" band={3} bandClass="sl1" shadow={10} />
<Box x={-9} y={-9} w={18} d={18} h={40} ramp="sa" shadow={18}>
  {#snippet onLeft()}
    <rect class="sa3" x="2" y="5" width="14" height="22" rx="2" />
    <circle class="sg2" cx="9" cy="11" r="3.6" /><path class="ppr ln" stroke-width="1.3" d="M7.4 11 l1.2 1.2 l2.2 -2.4" />
    <circle class="rd2" cx="9" cy="21" r="3.6" /><path class="ppr ln" stroke-width="1.3" d="M7.6 19.6 l2.8 2.8 M10.4 19.6 l-2.8 2.8" />
  {/snippet}
</Box>
<!-- The roof cap and its lamp. -->
<polygon class="sl2" points={pts(P(-11, -11, 40), P(11, -11, 40), P(11, 11, 40), P(-11, 11, 40))} />
<polygon class="sl3" points={pts(P(-11, 11, 40), P(11, 11, 40), P(11, 11, 37), P(-11, 11, 37))} />
<polygon class="sl3" opacity="0.7" points={pts(P(11, -11, 40), P(11, 11, 40), P(11, 11, 37), P(11, -11, 37))} />
<circle class="sl1" cx={P(0, 0, 46)[0]} cy={P(0, 0, 46)[1]} r="4.4" />
<g data-k="so-lamp" opacity={open ? 1 : 0}>
  <circle cx={P(0, 0, 46)[0]} cy={P(0, 0, 46)[1]} r="13" fill="url(#{uid}-go)" />
  <circle class="sg2" cx={P(0, 0, 46)[0]} cy={P(0, 0, 46)[1]} r="4.4" />
  <circle class="lit" cx={P(0, 0, 46)[0] - 1.4} cy={P(0, 0, 46)[1] - 1.6} r="1.4" />
</g>
<!-- The barrier arm: it goes down across the belt, and it turns up about its hinge to let the find through. -->
<g transform="translate({H[0]} {H[1]})">
  <g data-k="so-bar" style="transform-box: view-box; transform-origin: 0px 0px; rotate: {open ? UP : 0}deg">
    <g transform="rotate({A})">
      <rect x="0" y="-3.2" width={L} height="6.4" rx="3.2" fill="url(#{uid}-hz)" />
      <rect class="shd" opacity="0.18" x="0" y="1.2" width={L} height="2" rx="1" />
      <circle class="rd2" cx={L - 1} cy="0" r="3.6" />
    </g>
  </g>
  <circle class="sl3" r="4.6" /><circle class="sl1" r="2" />
</g>
