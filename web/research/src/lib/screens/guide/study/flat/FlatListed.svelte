<!--
  Flat editorial, scene a: a coin is listed and passes the safety checkpoint. The new coin pops out of the top row of
  the listings board (the new row glows sand), rolls under the checkpoint arch with the scanning light on and the
  barrier up, and earns its green tick; the guard waves it through with a thumbs up and the scanner paddle.
-->
<script lang="ts">
  import Illo from '../Illo.svelte';
  import FlatPerson from './FlatPerson.svelte';
  import FlatCoin from './FlatCoin.svelte';
  const spark = 'M0 -7 C0.8 -1.4 1.4 -0.8 7 0 C1.4 0.8 0.8 1.4 0 7 C-0.8 1.4 -1.4 0.8 -7 0 C-1.4 -0.8 -0.8 -1.4 0 -7Z';
</script>

<Illo kind="flat">
  {#snippet children(uid)}
    <defs>
      <linearGradient id="{uid}-cone" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sg1" stop-opacity="0.9" /><stop offset="1" class="sg1" stop-opacity="0.15" /></linearGradient>
      <clipPath id="{uid}-bar"><rect x="0" y="-5" width="78" height="10" rx="5" /></clipPath>
    </defs>
    <g filter="url(#{uid}-grain)">
      <path class="gnd" d="M52 128 C48 62 136 26 236 32 C338 38 432 58 438 142 C444 226 380 284 254 286 C132 288 56 226 52 128Z" />
      <circle class="sa1" cx="404" cy="72" r="24" />
      <ellipse class="flr" cx="244" cy="266" rx="214" ry="22" />
      <path class="sl1 ln" stroke-width="2" d="M96 40 h10 M101 35 v10 M446 196 h8 M450 192 v8" />

      <!-- listings board -->
      <rect class="shd" opacity="0.12" x="50" y="78" width="112" height="156" rx="10" />
      <path class="ink ln" stroke-width="4" d="M66 230 V266 M138 230 V266" />
      <rect class="ppr" x="42" y="68" width="112" height="156" rx="10" />
      <path class="sl3" d="M42 78 a10 10 0 0 1 10 -10 h92 a10 10 0 0 1 10 10 v10 h-112z" />
      <circle class="rd1" cx="56" cy="78" r="3" /><circle class="sa1" cx="66" cy="78" r="3" /><circle class="sg1" cx="76" cy="78" r="3" />
      <rect class="sa1" x="48" y="94" width="100" height="24" rx="6" />
      <circle class="sa2" cx="62" cy="106" r="7" />
      <rect class="sa3" x="74" y="102" width="40" height="5" rx="2.5" /><rect class="sa2" x="74" y="110" width="24" height="4" rx="2" />
      <path class="sa3" d={spark} transform="translate(136 106) scale(0.9)" />
      {#each [124, 148, 172, 196] as ry, i (ry)}
        <circle class={['sl1', 'sg1', 'pl1', 'sl1'][i]} cx="62" cy={ry + 10} r="7" />
        <rect class="gnd" x="74" y={ry + 6} width={[46, 36, 52, 30][i]} height="5" rx="2.5" /><rect class="gnd" x="74" y={ry + 14} width="22" height="4" rx="2" />
        <rect class="sg1" x="128" y={ry + 7} width="14" height="7" rx="3.5" opacity={i === 2 ? 0 : 1} />
        {#if i === 2}<rect class="rd1" x="128" y={ry + 7} width="14" height="7" rx="3.5" />{/if}
      {/each}
      <path class="sa3 ln" stroke-width="2" stroke-dasharray="2 6" d="M156 104 C190 104 196 180 214 232" />
      <path class="sa2" d={spark} transform="translate(176 84) scale(1.1)" />
      <path class="sa1" d={spark} transform="translate(196 116) scale(0.7)" />

      <!-- checkpoint arch -->
      <path d="M222 112 L292 112 L314 264 L200 264Z" fill="url(#{uid}-cone)" opacity="0.7" />
      <rect class="pl2" x="198" y="118" width="18" height="146" rx="5" />
      <rect class="pl3" x="208" y="118" width="8" height="146" rx="3" />
      <rect class="pl2" x="298" y="118" width="18" height="146" rx="5" />
      <rect class="pl3" x="308" y="118" width="8" height="146" rx="3" />
      <rect class="pl2" x="190" y="100" width="134" height="24" rx="10" />
      <rect class="pl3" x="190" y="114" width="134" height="10" rx="5" />
      <rect class="pl1" x="198" y="104" width="118" height="4" rx="2" opacity="0.7" />
      <circle class="sg1" cx="257" cy="96" r="14" opacity="0.6" />
      <path class="pl3" d="M246 100 a11 11 0 0 1 22 0z" /><circle class="sg2" cx="257" cy="98" r="6" /><circle class="lit" cx="255" cy="96" r="2" />
      <rect class="ink" x="202" y="150" width="10" height="26" rx="5" /><circle class="sg2" cx="207" cy="157" r="3" /><circle class="pl1" cx="207" cy="168" r="3" />
      <!-- the barrier, raised -->
      <g transform="translate(316 196) rotate(-90)">
        <g clip-path="url(#{uid}-bar)">
          <rect class="sa2" x="0" y="-5" width="78" height="10" />
          {#each [10, 30, 50, 70] as bx (bx)}<path class="ink" d="M{bx} -5 h8 l-6 10 h-8z" />{/each}
        </g>
      </g>
      <circle class="ink" cx="316" cy="196" r="7" /><circle class="sl2" cx="316" cy="196" r="3" />

      <!-- the coin rolling through -->
      <path class="sl2 ln" stroke-width="3" d="M190 222 h-18 M196 236 h-30 M190 250 h-14" />
      <ellipse class="shd" opacity="0.18" cx="262" cy="264" rx="26" ry="4.6" />
      <FlatCoin x={256} y={236} r={26} tilt={-14} />
      <g transform="translate(256 182)" filter="url(#{uid}-lift)">
        <circle class="sg2" r="14" />
        <path class="ppr ln" stroke-width="3.6" d="M-6 0.6 l4 4 l8 -8.4" />
      </g>

      <!-- the guard -->
      <FlatPerson x={384} y={262} dir={-1} scale={1.04} shirt="sl" pants="pl" skin="sk3" hair="sl3" hairStyle="cap" mood="grin"
        armN={[12, -90, 30, -94]} armF={[22, -96, 20, -122]}>
        {#snippet hold()}
          <path class="ink ln" stroke-width="4" d="M30 -94 L46 -98" />
          <ellipse class="sl3" cx="56" cy="-100" rx="10" ry="13" />
          <ellipse class="sl1" cx="55" cy="-100" rx="7" ry="10" />
          <path class="lit ln" stroke-width="1.6" d="M51 -106 a6 8 0 0 1 4 -3" />
          <path class="sa2" d="M-6 -102 l1.6 3.4 l3.6 0.4 l-2.7 2.4 l0.8 3.6 l-3.3 -1.9 l-3.3 1.9 l0.8 -3.6 l-2.7 -2.4 l3.6 -0.4z" />
        {/snippet}
      </FlatPerson>
      <rect class="sk3" x="360.6" y="123" width="4.6" height="9" rx="2.3" />

      <!-- foreground leaves -->
      <path class="sg3" d="M0 320 C6 280 28 262 52 258 C46 284 30 304 0 320Z" />
      <path class="sg2" d="M10 320 C30 300 58 296 84 302 C66 318 40 324 10 320Z" />
      <path class="sg2" d="M470 320 C468 292 452 274 432 270 C434 292 448 310 470 320Z" />
    </g>
  {/snippet}
</Illo>
