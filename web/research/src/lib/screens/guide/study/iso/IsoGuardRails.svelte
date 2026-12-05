<!--
  Isometric, scene d: the guard rails, drawn as a fenced control deck (the rails are literal). The daily budget is a
  glass jar of coins with a red limit line and a sun tag for the day; the AI switches are two levers on a panel, one
  on (its lamp lit) and one off; the big stop button stands on a striped pedestal with its guard cover flipped up,
  and the operator keeps a hand near it.
-->
<script lang="ts">
  import Illo from '../Illo.svelte';
  import IsoBox from './IsoBox.svelte';
  import IsoPerson from './IsoPerson.svelte';
  import { P, pts, TOP } from './iso';
  const posts = [-140, -100, -60, -20, 20, 60, 100, 140];
  const postsR = [80, 40, 0, -40];
</script>

<Illo kind="iso">
  {#snippet children(uid)}
    <defs>
      <linearGradient id="{uid}-glass" x1="0" x2="1"><stop offset="0" class="sl1" stop-opacity="0.75" /><stop offset="0.3" class="lit" stop-opacity="0.5" /><stop offset="1" class="sl2" stop-opacity="0.45" /></linearGradient>
      <linearGradient id="{uid}-ped" x1="0" x2="1"><stop offset="0" class="sl2" /><stop offset="1" class="ink" /></linearGradient>
      <linearGradient id="{uid}-dome" x1="0" x2="1"><stop offset="0" class="rd2" /><stop offset="1" class="rd3" /></linearGradient>
      <pattern id="{uid}-hz" width="10" height="10" patternUnits="userSpaceOnUse" patternTransform="rotate(35)"><rect class="sa2" width="10" height="10" /><rect class="ink" width="5" height="10" /></pattern>
      <radialGradient id="{uid}-halo"><stop offset="0" class="rd1" stop-opacity="0.9" /><stop offset="1" class="rd1" stop-opacity="0" /></radialGradient>
      <radialGradient id="{uid}-on"><stop offset="0" class="sg1" stop-opacity="1" /><stop offset="1" class="sg1" stop-opacity="0" /></radialGradient>
    </defs>
    <circle class="gnd" cx="240" cy="156" r="150" />
    <ellipse class="shd" opacity="0.14" cx="240" cy="294" rx="196" ry="14" filter="url(#{uid}-blur)" />
    <path class="sl2 ln" stroke-width="1.6" d="M70 60 h8 M74 56 v8 M420 52 h8 M424 48 v8" />

    <IsoBox x={-140} y={-80} z={-12} w={280} d={160} h={12} ramp="sl" top="flr" />
    <g transform={TOP(-140, -80, 0)} class="ppr ln" stroke-width="0.8" opacity="0.8"><path d="M70 0 V160 M140 0 V160 M210 0 V160 M0 80 H280" /></g>

    <!-- back rails -->
    {#each posts as x (x)}<polyline class="sl3 ln" stroke-width="2" points={pts(P(x, -80, 0), P(x, -80, 20))} />{/each}
    <polyline class="sl2 ln" stroke-width="2.6" points={pts(P(-140, -80, 20), P(140, -80, 20))} />
    <polyline class="sl2 ln" stroke-width="1.6" points={pts(P(-140, -80, 10), P(140, -80, 10))} />

    <!-- the daily budget jar -->
    <g transform="translate({P(-80, -36)[0]} {P(-80, -36)[1]})">
      <ellipse class="shd" opacity="0.16" cx="14" cy="4" rx="38" ry="14" />
      <ellipse class="sl3" cx="0" cy="0" rx="30" ry="15" opacity="0.5" />
      {#each [0, 6, 12, 18, 24, 30] as k (k)}
        <path class="sa3" d="M-26 {-k} v-4 a26 13 0 0 0 52 0 v4 a26 13 0 0 1 -52 0z" />
        <ellipse class="sa2" cx="0" cy={-k - 4} rx="26" ry="13" />
      {/each}
      <ellipse class="sa1 ln" cx="0" cy="-34" rx="18" ry="9" stroke-width="1.4" />
      <path d="M-30 0 V-58 a30 15 0 0 0 60 0 V0 a30 15 0 0 1 -60 0z" fill="url(#{uid}-glass)" />
      <path class="rd2 ln" stroke-width="2.2" stroke-dasharray="5 4" d="M-30 -46 a30 15 0 0 0 60 0" />
      <ellipse class="sl1 ln" cx="0" cy="-58" rx="30" ry="15" stroke-width="2.4" />
      <path class="lit ln" stroke-width="3" opacity="0.8" d="M-22 -8 V-46" />
      <g transform="translate(14 -84) rotate(-18)"><ellipse class="sa3" cx="1.6" cy="0" rx="6" ry="9" /><ellipse class="sa2" rx="6" ry="9" /><path class="sa1 ln" stroke-width="1.2" d="M-1 -4 v8" /></g>
      <!-- the day tag -->
      <path class="ink ln" stroke-width="1.4" d="M30 -50 l12 -6" />
      <g transform="translate(52 -60) rotate(-8)"><rect class="ppr" x="-12" y="-9" width="24" height="18" rx="3" /><circle class="sa2" cx="0" cy="0" r="4" /><path class="sa3 ln" stroke-width="1.4" d="M0 -7 v1.6 M0 5.4 v1.6 M-7 0 h1.6 M5.4 0 h1.6 M-5 -5 l1.1 1.1 M3.9 3.9 l1.1 1.1 M5 -5 l-1.1 1.1 M-3.9 3.9 l-1.1 1.1" /></g>
    </g>

    <!-- the AI switch panel -->
    <IsoBox x={10} y={-72} w={70} d={18} h={50} ramp="ppr" shadow={22}>
      {#snippet onLeft()}
        <rect class="sl1" x="4" y="4" width="62" height="42" rx="3" />
        {#each [[20, true], [50, false]] as [u, on] (u)}
          <g transform="translate({u} 0)">
            <circle cx="0" cy="9" r={on ? 10 : 0} fill="url(#{uid}-on)" />
            <circle class={on ? 'sg2' : 'sl2'} cx="0" cy="9" r="3.2" />
            <rect class={on ? 'sg3' : 'sl3'} x="-7.5" y="16" width="15" height="28" rx="7.5" />
            <circle class="shd" opacity="0.25" cx="0.8" cy={on ? 24.4 : 36.4} r="6" />
            <circle class="ppr" cx="0" cy={on ? 23.5 : 36.5} r="5.8" />
            <circle class="lit" cx="-1.6" cy={on ? 21.8 : 34.8} r="2" />
          </g>
        {/each}
      {/snippet}
    </IsoBox>
    {#each [[37, true], [67, false]] as [x, on] (x)}
      <g transform="translate({P(x as number, -63, 58)[0]} {P(x as number, -63, 58)[1]})">
        <circle class={on ? 'sg1' : 'gnd'} r="9" filter="url(#{uid}-lift)" />
        <path class={on ? 'sg3' : 'sl2'} d="M0 -5.6 c0.5 3.4 1 4 4.6 4.6 c-3.6 0.6 -4.1 1.2 -4.6 4.6 c-0.5 -3.4 -1 -4 -4.6 -4.6 c3.6 -0.6 4.1 -1.2 4.6 -4.6z" transform="translate(0 0.6)" />
        {#if !on}<path class="sl3 ln" stroke-width="1.6" d="M-5 5 L5 -5" />{/if}
      </g>
    {/each}

    <!-- the stop button -->
    <g transform="translate({P(36, 36)[0]} {P(36, 36)[1]})">
      <ellipse class="shd" opacity="0.18" cx="16" cy="4" rx="40" ry="14" />
      <circle cx="0" cy="-44" r="46" fill="url(#{uid}-halo)" />
      <path d="M-28 0 v-30 h56 v30 a28 14 0 0 1 -56 0z" fill="url(#{uid}-ped)" />
      <path d="M-28 -12 v-10 a28 14 0 0 0 56 0 v10 a28 14 0 0 1 -56 0z" fill="url(#{uid}-hz)" />
      <ellipse class="sl3" cx="0" cy="-30" rx="28" ry="14" />
      <ellipse class="ink" cx="0" cy="-31" rx="20" ry="10" />
      <!-- the flipped-up cover, hinged at the back -->
      <path class="sl1" opacity="0.5" d="M-20 -32 C-22 -64 22 -64 20 -32 C14 -50 -14 -50 -20 -32z" />
      <path class="lit ln" stroke-width="1.6" opacity="0.8" d="M-14 -46 C-10 -56 6 -58 12 -50" />
      <path d="M-16 -32 v-8 a16 8 0 0 0 32 0 v8 a16 8 0 0 1 -32 0z" fill="url(#{uid}-dome)" />
      <ellipse class="rd2" cx="0" cy="-40" rx="16" ry="8" />
      <ellipse class="rd1" cx="-5" cy="-42" rx="6" ry="2.6" opacity="0.8" />
    </g>

    <IsoPerson x={P(88, 26)[0]} y={P(88, 26)[1]} dir={-1} shirt="pl" pants="sl" skin="sk3" hair="ink" hairStyle="short" near={[4, -32, 15, -34]} far={[8, -32, 8, -23]} />

    <!-- front rails -->
    {#each posts as x (x)}<polyline class="sl3 ln" stroke-width="2.2" points={pts(P(x, 80, 0), P(x, 80, 22))} />{/each}
    {#each postsR as y (y)}<polyline class="sl3 ln" stroke-width="2.2" points={pts(P(140, y, 0), P(140, y, 22))} />{/each}
    <polyline class="sl2 ln" stroke-width="3" points={pts(P(-140, 80, 22), P(140, 80, 22), P(140, -80, 22))} />
    <polyline class="lit ln" stroke-width="1" opacity="0.8" points={pts(P(-140, 80, 23.4), P(140, 80, 23.4), P(140, -80, 23.4))} />
    <polyline class="sl2 ln" stroke-width="1.8" points={pts(P(-140, 80, 11), P(140, 80, 11), P(140, -80, 11))} />
  {/snippet}
</Illo>
