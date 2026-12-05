<!--
  Isometric, scene c: waiting on you. A corner office. The case shoots out of the chute on the back wall and lands on
  your desk (it is still settling, its shadow under it); the waiting lamp glows; the desk's front carries the three
  answers as big buttons: Watch (an eye), Reject (a cross, the one red), Not now (a clock). The operator weighs it.
-->
<script lang="ts">
  import Illo from '../Illo.svelte';
  import IsoBox from './IsoBox.svelte';
  import IsoPerson from './IsoPerson.svelte';
  import { P, pts, TOP, LEFT, RIGHT } from './iso';
  const F = 95;
</script>

<Illo kind="iso">
  {#snippet children(uid)}
    <defs>
      <linearGradient id="{uid}-glass" x1="0" y1="0" x2="1" y2="1"><stop offset="0" class="sl1" /><stop offset="1" class="sl2" /></linearGradient>
      <radialGradient id="{uid}-lamp"><stop offset="0" class="sa1" stop-opacity="1" /><stop offset="1" class="sa1" stop-opacity="0" /></radialGradient>
      <radialGradient id="{uid}-pot" cx="0.3" cy="0.3" r="0.9"><stop offset="0" class="pl1" /><stop offset="1" class="pl3" /></radialGradient>
    </defs>
    <circle class="gnd" cx="240" cy="160" r="150" />
    <ellipse class="shd" opacity="0.14" cx="240" cy="304" rx="170" ry="12" filter="url(#{uid}-blur)" />
    <g transform="translate(0 30)">
      <!-- room: floor slab, two walls -->
      <IsoBox x={-F} y={-F} z={-10} w={2 * F} d={2 * F} h={10} ramp="sl" top="flr" />
      <polygon class="sl1" points={pts(P(-F, -F, 0), P(-F, F, 0), P(-F, F, 84), P(-F, -F, 84))} />
      <polygon class="sa1" points={pts(P(-F, -F, 0), P(F, -F, 0), P(F, -F, 84), P(-F, -F, 84))} />
      <polygon class="sl2" points={pts(P(-F - 8, -F - 8, 84), P(-F - 8, F, 84), P(-F, F, 84), P(-F, -F, 84))} />
      <polygon class="sa2" points={pts(P(-F - 8, -F - 8, 84), P(F, -F - 8, 84), P(F, -F, 84), P(-F, -F, 84))} />
      <polygon class="sl3" points={pts(P(-F, F, 84), P(-F - 8, F, 84), P(-F - 8, F, -10), P(-F, F, -10))} />
      <polygon class="sa3" points={pts(P(F, -F, 84), P(F, -F - 8, 84), P(F, -F - 8, -10), P(F, -F, -10))} />
      <polyline class="ks" stroke-width="1" opacity="0.12" points={pts(P(-F, -F, 0), P(-F, -F, 84))} />
      <!-- skirting -->
      <polygon class="sl2" points={pts(P(-F, -F, 0), P(-F, F, 0), P(-F, F, 5), P(-F, -F, 5))} />
      <polygon class="sa2" points={pts(P(-F, -F, 0), P(F, -F, 0), P(F, -F, 5), P(-F, -F, 5))} />

      <!-- left wall: window and a shelf of binders -->
      <g transform={RIGHT(-F, F, 70)}>
        <rect class="ppr" x="104" y="6" width="56" height="40" rx="2" />
        <rect x="108" y="10" width="48" height="32" fill="url(#{uid}-glass)" />
        <path class="ppr ln" stroke-width="3" d="M132 10 V42 M108 26 H156" />
        <path class="lit ln" stroke-width="2" opacity="0.7" d="M112 22 l8 -8 M114 34 l18 -18" />
        <rect class="sl3" x="20" y="34" width="56" height="4" rx="1" />
        {#each [[24, 'pl2', 22], [31, 'sg2', 20], [38, 'sa2', 24], [45, 'sl3', 18], [52, 'pl3', 22]] as [u, c, hh] (u)}
          <rect class={c as string} x={u as number} y={34 - (hh as number)} width="6" height={hh as number} rx="1" />
        {/each}
        <path class="sa3" d="M60 34 l10 -14 l4 2 l-9 12z" />
      </g>

      <!-- back wall: the chute, the waiting lamp -->
      <g transform={LEFT(-F, -F, 70)}>
        <circle cx="70" cy="22" r="24" fill="url(#{uid}-lamp)" />
        <circle class="sa3" cx="70" cy="22" r="10" />
        <circle class="sa2" cx="70" cy="22" r="8" />
        <circle class="lit" cx="68" cy="20" r="4.4" />
        <rect class="ppr" x="12" y="4" width="34" height="24" rx="2" />
        <path class="sg2 ln" stroke-width="2" d="M16 22 l6 -6 l5 4 l7 -9 l6 4" />
      </g>
      <IsoBox x={34} y={-F} z={64} w={14} d={10} h={20} ramp="sl" />
      <IsoBox x={28} y={-F} z={46} w={26} d={18} h={18} ramp="sl" shadow={0}>
        {#snippet onLeft()}<rect class="ink" x="4" y="4" width="18" height="11" rx="2" /><path class="ppr" d="M7 15 l2 -8 h10 l-1 8z" />{/snippet}
      </IsoBox>
      <path class="sl3 ln" stroke-width="1.6" stroke-dasharray="1 5" d="M{P(41, -77, 52).join(' ')} Q300 92 {P(-12, 0, 44).join(' ')}" />

      <!-- rug -->
      <g transform={TOP(-70, -60, 0)}><rect class="pl1" width="130" height="120" rx="14" /><rect class="pl2 ln" x="8" y="8" width="114" height="104" rx="10" stroke-width="1.4" stroke-dasharray="3 4" opacity="0.7" /></g>

      <!-- chair and operator, behind the desk -->
      <IsoBox x={-60} y={-12} z={14} w={8} d={24} h={30} ramp="pl" shadow={0} />
      <IsoPerson x={P(-46, 2)[0]} y={P(-46, 2)[1] + 12} shirt="sg" pants="sl" skin="sk2" hair="ink" hairStyle="short" near={[2, -32, 5, -45]} far={[9, -32, 14, -34]} />

      <!-- desk -->
      <IsoBox x={-32} y={-46} w={42} d={92} h={28} ramp="sa" shadow={24}>
        {#snippet onRight()}
          <rect class="sa2" x="4" y="4" width="84" height="20" rx="3" opacity="0.5" />
          <g transform="translate(18 14)"><ellipse class="ink" cx="1" cy="1.6" rx="10.6" ry="10.6" opacity="0.2" /><circle class="sl3" r="10" /><circle class="sl2" r="8.4" />
            <path class="ppr" d="M-5.4 0 c2.6 -4 8.2 -4 10.8 0 c-2.6 4 -8.2 4 -10.8 0z" /><circle class="sl3" r="2" /></g>
          <g transform="translate(46 14)"><ellipse class="ink" cx="1" cy="1.6" rx="10.6" ry="10.6" opacity="0.2" /><circle class="rd3" r="10" /><circle class="rd2" r="8.4" />
            <path class="ppr ln" stroke-width="2.6" d="M-3.4 -3.4 l6.8 6.8 M3.4 -3.4 l-6.8 6.8" /></g>
          <g transform="translate(74 14)"><ellipse class="ink" cx="1" cy="1.6" rx="10.6" ry="10.6" opacity="0.2" /><circle class="sa3" r="10" /><circle class="sa1" r="8.4" />
            <circle class="sa3 ln" r="4.6" stroke-width="1.6" /><path class="sa3 ln" stroke-width="1.6" d="M0 -2.6 V0 l2 1.4" /></g>
        {/snippet}
      </IsoBox>
      <!-- desk top: a mug, a pen, the landing case -->
      <g transform={TOP(-28, 26, 28)}><circle class="shd" cx="6" cy="6" r="6" opacity="0.12" /></g>
      <g transform="translate({P(-24, 30, 28)[0]} {P(-24, 30, 28)[1]})">
        <path class="ppr" d="M-5 0 v-9 h10 v9 a5 2.5 0 0 1 -10 0z" />
        <ellipse class="gnd" cx="0" cy="-9" rx="5" ry="2.5" /><ellipse class="sa3" cx="0" cy="-9" rx="3.6" ry="1.6" />
        <path class="ppr ln" stroke-width="1.6" d="M5 -7 c3 0 3 4 0 4" />
      </g>
      <g transform={TOP(-20, -16, 28)}><polygon class="shd" opacity="0.18" points="4,6 28,4 30,34 6,36" /></g>
      <g transform={TOP(-22, -22, 40)}>
        <path class="pl3" d="M0 3 a3 3 0 0 1 3 -3 h8 l3 3 h12 a3 3 0 0 1 3 3 v28 a3 3 0 0 1 -3 3 h-23 a3 3 0 0 1 -3 -3z" />
        <rect class="ppr" x="3" y="5" width="24" height="28" rx="1" transform="rotate(-4 15 19)" />
        <path class="pl2" d="M0 9 a3 3 0 0 1 3 -3 h23 a3 3 0 0 1 3 3 v25 a3 3 0 0 1 -3 3 h-23 a3 3 0 0 1 -3 -3z" />
        <circle class="sa2" cx="15" cy="21" r="6" /><circle class="sa1 ln" cx="15" cy="21" r="4" stroke-width="1" />
        <path class="pl1 ln" stroke-width="1.2" d="M5 31 h12" />
      </g>

      <!-- plant, front right -->
      <g transform="translate({P(70, -60)[0]} {P(70, -60)[1]})">
        <ellipse class="shd" opacity="0.15" cx="8" cy="2" rx="14" ry="5" />
        <path d="M-11 0 v-18 h22 v18 a11 5.5 0 0 1 -22 0z" fill="url(#{uid}-pot)" />
        <ellipse class="pl3" cx="0" cy="-18" rx="11" ry="5.5" />
        <path class="sg3" d="M0 -20 c-16 -6 -20 -24 -12 -34 c8 8 12 20 12 34z" />
        <path class="sg2" d="M1 -20 c2 -18 12 -30 24 -32 c0 16 -10 28 -24 32z" />
        <path class="sg2" d="M-1 -20 c-4 -20 0 -38 8 -46 c4 14 2 34 -8 46z" />
      </g>
    </g>
  {/snippet}
</Illo>
