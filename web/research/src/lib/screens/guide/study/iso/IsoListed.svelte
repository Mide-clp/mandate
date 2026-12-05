<!--
  Isometric, scene a: a coin is listed and passes the safety checkpoint. The listing machine on the left drops a new
  coin onto the belt (sparkles: it is new), the belt carries it through the checkpoint arch and its scanning curtain,
  and on the far side it wears the green tick while the inspector signs it off on a clipboard.
-->
<script lang="ts">
  import Illo from '../Illo.svelte';
  import IsoBox from './IsoBox.svelte';
  import IsoPerson from './IsoPerson.svelte';
  import Coin from './Coin.svelte';
  import { P, pts, TOP } from './iso';
  const spark = 'M0 -6 C0.7 -1.2 1.2 -0.7 6 0 C1.2 0.7 0.7 1.2 0 6 C-0.7 1.2 -1.2 0.7 -6 0 C-1.2 -0.7 -0.7 -1.2 0 -6Z';
</script>

<Illo kind="iso">
  {#snippet children(uid)}
    <defs>
      <linearGradient id="{uid}-beam" x1="0" y1="0" x2="0" y2="1">
        <stop offset="0" class="sg1" stop-opacity="0.15" /><stop offset="0.7" class="sg2" stop-opacity="0.55" /><stop offset="1" class="sg2" stop-opacity="0.75" />
      </linearGradient>
      <radialGradient id="{uid}-glow"><stop offset="0" class="sg1" stop-opacity="0.9" /><stop offset="1" class="sg1" stop-opacity="0" /></radialGradient>
      <radialGradient id="{uid}-pot" cx="0.3" cy="0.3" r="0.9"><stop offset="0" class="sa1" /><stop offset="1" class="sa3" /></radialGradient>
    </defs>
    <!-- backdrop -->
    <circle class="gnd" cx="246" cy="150" r="146" />
    <g class="sl1" opacity="0.9">
      <path d="M60 64 h8 M64 60 v8 M420 48 h8 M424 44 v8 M440 120 h6 M443 117 v6" class="sl2 ln" stroke-width="1.6" />
    </g>
    <path class="ppr" opacity="0.9" d="M356 70 c-2-12 14-18 22-10 c4-10 22-8 22 4 c10 0 12 14 2 16 h-42 c-8 0-10-10-4-10z" />
    <ellipse class="shd" opacity="0.14" cx="244" cy="292" rx="196" ry="16" filter="url(#{uid}-blur)" />

    <!-- the stage -->
    <IsoBox x={-150} y={-70} z={-14} w={300} d={140} h={14} ramp="sl" top="flr" />
    <g transform={TOP(-150, -70, 0)} class="ppr ln" stroke-width="0.8" opacity="0.8">
      <path d="M50 0 V140 M100 0 V140 M150 0 V140 M200 0 V140 M250 0 V140 M0 35 H300 M0 105 H300" />
    </g>

    <!-- plant, back right -->
    <ellipse class="shd" opacity="0.14" cx="408" cy="204" rx="16" ry="6" />
    <path d="M388 196 v-16 a12 6 0 0 0 24 0 v16 a12 6 0 0 1 -24 0z" fill="url(#{uid}-pot)" />
    <ellipse class="sa3" cx="400" cy="180" rx="12" ry="6" />
    <path class="sg3" d="M400 178 c-14-4-18-20-10-30 c6 8 10 18 10 30z" />
    <path class="sg2" d="M401 178 c2-16 10-28 22-30 c0 14-8 26-22 30z" />
    <path class="sg2" d="M399 178 c-4-18 0-34 8-42 c4 12 2 30-8 42z" />
    <path class="sg1 ln" stroke-width="1" d="M405 140 c-3 10-4 24-6 36" opacity="0.8" />

    <!-- the gate, back pillar -->
    <IsoBox x={10} y={-38} w={12} d={12} h={78} ramp="pl" shadow={22} />

    <!-- listing machine -->
    <IsoBox x={-142} y={-26} w={36} d={52} h={46} ramp="sa" shadow={26}>
      {#snippet onLeft()}
        <rect class="sa3" x="5" y="9" width="26" height="18" rx="2" />
        <rect class="ink" x="7" y="11" width="22" height="14" rx="1.5" />
        <path class="sa1 ln" stroke-width="1.4" d="M10 21 l4-5 l3 3 l5-7 l4 4" />
        <circle class="sg2" cx="10" cy="34" r="2" /><circle class="sa3" cx="16" cy="34" r="2" />
      {/snippet}
      {#snippet onRight()}
        <rect class="ink" x="10" y="26" width="30" height="16" rx="3" />
        <rect class="sa3" x="10" y="26" width="30" height="4" rx="2" />
      {/snippet}
    </IsoBox>
    <g transform="translate({P(-124, 0, 46)[0]} {P(-124, 0, 46)[1]})">
      <rect class="ink" x="-1" y="-22" width="2" height="22" />
      <circle class="sg2" cx="0" cy="-24" r="4" />
      <circle cx="0" cy="-24" r="11" fill="url(#{uid}-glow)" />
    </g>

    <!-- belt -->
    <IsoBox x={-106} y={-16} w={236} d={32} h={10} ramp="sl" top="sl3" shadow={8}>
      {#snippet onLeft()}
        {#each [8, 34, 60, 86, 112, 138, 164, 190, 216] as u (u)}<circle class="sl3" cx={u} cy="5" r="3" /><circle class="sl1" cx={u} cy="5" r="1.1" />{/each}
      {/snippet}
    </IsoBox>
    <g transform={TOP(-106, -16, 10)} class="sl2 ln" stroke-width="1.4" opacity="0.8">
      {#each [12, 30, 48, 66, 84, 102, 120, 138, 156, 174, 192, 210, 228] as u (u)}<path d="M{u} 3 V29" />{/each}
    </g>

    <!-- the new coin, sparkling -->
    <ellipse class="shd" opacity="0.2" cx="186" cy="132" rx="16" ry="5" />
    <Coin x={178} y={109} r={20} />
    <path class="sa2" d={spark} transform="translate(150 84) scale(1.1)" />
    <path class="lit" d={spark} transform="translate(206 76) scale(0.8)" />
    <path class="sa2" d={spark} transform="translate(214 104) scale(0.55)" />

    <!-- the scanning curtain -->
    <polygon fill="url(#{uid}-beam)" points={pts(P(16, -26, 10), P(16, 26, 10), P(16, 26, 78), P(16, -26, 78))} />
    <polyline class="sg1 ln" stroke-width="2" opacity="0.95" points={pts(P(16, -26, 46), P(16, 26, 46))} />

    <!-- front pillar and lintel -->
    <IsoBox x={10} y={26} w={12} d={12} h={78} ramp="pl" shadow={22}>
      {#snippet onLeft()}<rect class="pl3" x="3" y="10" width="6" height="24" rx="3" /><circle class="sg2" cx="6" cy="16" r="2" /><circle class="pl1" cx="6" cy="24" r="2" />{/snippet}
    </IsoBox>
    <IsoBox x={8} y={-40} z={78} w={16} d={78} h={14} ramp="pl">
      {#snippet onRight()}
        <path class="ppr" d="M39 2.2 l6.4 2 v4 c0 3.6-3 5.4-6.4 6.6 c-3.4-1.2-6.4-3-6.4-6.6 v-4z" />
        <path class="sg3 ln" stroke-width="1.5" d="M36.4 8.2 l2 2 l3.6-4" />
        {#each [8, 16, 62, 70] as u (u)}<circle class="pl1" cx={u} cy="7" r="1.6" />{/each}
      {/snippet}
    </IsoBox>
    <g transform="translate({P(16, 0, 92)[0]} {P(16, 0, 92)[1]})">
      <circle cx="0" cy="-4" r="16" fill="url(#{uid}-glow)" />
      <path class="sg3" d="M-6 0 v-4 a6 3 0 0 1 12 0 v4 a6 3 0 0 1 -12 0z" />
      <ellipse class="sg1" cx="0" cy="-4" rx="6" ry="3" />
    </g>

    <!-- the coin that passed -->
    <ellipse class="shd" opacity="0.2" cx="312" cy="195" rx="16" ry="5" />
    <Coin x={304} y={172} r={20} />
    <g transform="translate(330 128)" filter="url(#{uid}-lift)">
      <circle class="sg2" r="12" />
      <path class="ppr ln" stroke-width="3" d="M-5 0.5 l3.4 3.4 l6.6 -7" />
    </g>

    <!-- inspector -->
    <IsoPerson x={262} y={238} dir={-1} shirt="sg" pants="sl" skin="sk2" hair="ink" hairStyle="bun" near={[-2, -30, 9, -31]} far={[8, -34, 13, -36]}>
      {#snippet hold()}
        <g transform="rotate(-10 12 -32)">
          <rect class="sa3" x="7" y="-41" width="12" height="16" rx="1.6" />
          <rect class="ppr" x="8.5" y="-38.5" width="9" height="12" rx="0.8" />
          <rect class="ink" x="10.5" y="-42" width="5" height="3" rx="1" />
          <path class="sl2 ln" stroke-width="0.9" d="M10 -35 h6 M10 -32.4 h4" />
          <path class="sg3 ln" stroke-width="1.4" d="M10.4 -29.6 l1.4 1.4 l3 -3" />
        </g>
      {/snippet}
    </IsoPerson>
  {/snippet}
</Illo>
