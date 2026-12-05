<!--
  Flat editorial, scene c: waiting on you. The case shoots out of the tube and drops onto your desk; you lean in,
  chin on hand, to weigh it. The desk front holds the three answers as big physical buttons: Watch (an eye),
  Reject (a cross, the one red) and Not now (a clock). A lamp, a mug and a plant keep it a real desk.
-->
<script lang="ts">
  import Illo from '../Illo.svelte';
  import FlatPerson from './FlatPerson.svelte';
</script>

<Illo kind="flat">
  {#snippet children(uid)}
    <defs>
      <linearGradient id="{uid}-sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sl1" /><stop offset="1" class="sa1" /></linearGradient>
      <linearGradient id="{uid}-beam" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sa1" stop-opacity="0.9" /><stop offset="1" class="sa1" stop-opacity="0" /></linearGradient>
    </defs>
    <g filter="url(#{uid}-grain)">
      <path class="gnd" d="M34 156 C30 74 112 28 232 28 C352 28 448 70 448 156 C448 240 372 296 240 296 C108 296 38 240 34 156Z" />
      <!-- window -->
      <rect class="ppr" x="52" y="46" width="100" height="84" rx="8" />
      <rect x="60" y="54" width="84" height="68" rx="4" fill="url(#{uid}-sky)" />
      <circle class="sa2" cx="118" cy="78" r="9" />
      <path class="ppr" d="M66 112 c4 -10 18 -12 24 -4 c4 -6 16 -4 16 6z" opacity="0.9" />
      <rect class="ppr" x="100" y="54" width="4" height="68" />
      <rect class="sa2" x="46" y="128" width="112" height="8" rx="4" />
      <!-- the tube -->
      <path class="sl2 ln" stroke-width="20" d="M452 -10 V44 Q452 70 426 74 L408 76" />
      <path class="sl3 ln" stroke-width="5" opacity="0.6" d="M460 -10 V44 Q460 78 426 82" />
      <path class="sl1 ln" stroke-width="3" opacity="0.8" d="M446 -10 V40" />
      <rect class="sl3" x="388" y="62" width="24" height="28" rx="6" />
      <ellipse class="ink" cx="390" cy="76" rx="4" ry="11" />
      <path class="sl2 ln" stroke-width="2.4" stroke-dasharray="1 7" d="M380 80 C346 96 330 130 318 168" />
      <path class="sl2 ln" stroke-width="3" d="M352 92 l-8 -10 M366 104 l2 -12 M338 108 l-12 -4" />

      <!-- chair and you -->
      <rect class="pl3" x="182" y="140" width="76" height="92" rx="18" />
      <rect class="pl2" x="188" y="146" width="64" height="80" rx="14" />
      <FlatPerson x={214} y={294} scale={1.24} shirt="sg" pants="sl" skin="sk2" hair="ink" hairStyle="swoop" mood="wonder"
        armN={[18, -92, 10, -117]} armF={[26, -88, 40, -82]} />

      <!-- lamp -->
      <path d="M118 150 L176 210 L82 210Z" fill="url(#{uid}-beam)" opacity="0.8" />
      <path class="ink ln" stroke-width="4" d="M86 212 L74 168 L108 140" />
      <path class="pl2" d="M98 132 l26 -8 l10 24 l-36 12z" />
      <path class="pl3" d="M112 128 l12 -4 l10 24 l-12 4z" />
      <ellipse class="sa1" cx="118" cy="154" rx="16" ry="4" transform="rotate(-18 118 154)" />
      <rect class="ink" x="72" y="208" width="28" height="7" rx="3.5" />

      <!-- desk -->
      <rect class="sa2" x="36" y="212" width="408" height="16" rx="5" />
      <rect class="sa1" x="40" y="212" width="400" height="4" rx="2" opacity="0.85" />
      <rect class="sa3" x="48" y="228" width="384" height="72" />
      <rect class="shd" opacity="0.16" x="48" y="228" width="384" height="6" />
      <rect class="sa2" x="126" y="240" width="228" height="48" rx="24" opacity="0.55" />
      <!-- the three answers -->
      {#each [[158, 'sl'], [240, 'rd'], [322, 'sa']] as [bx, r] (bx)}
        <g transform="translate({bx} 264)">
          <circle class="shd" opacity="0.22" cx="2" cy="4" r="20" />
          <circle class="{r}3" r="20" />
          <circle class="{r}{r === 'sa' ? 1 : 2}" cy="-2" r="17" />
          <path class="lit" opacity="0.5" d="M-12 -10 a15 15 0 0 1 14 -7 a17 17 0 0 0 -14 7z" />
          {#if r === 'sl'}<path class="ppr" d="M-10 -2 c5 -7.4 15 -7.4 20 0 c-5 7.4 -15 7.4 -20 0z" /><circle class="sl3" cy="-2" r="4" /><circle class="ppr" cx="1.4" cy="-3.4" r="1.2" />
          {:else if r === 'rd'}<path class="ppr ln" stroke-width="4" d="M-6 -8 l12 12 M6 -8 l-12 12" />
          {:else}<circle class="sa3 ln" cy="-2" r="9" stroke-width="2.6" /><path class="sa3 ln" stroke-width="2.6" d="M0 -7 V-2 l4 3" />{/if}
        </g>
      {/each}
      <ellipse class="shd" opacity="0.14" cx="240" cy="302" rx="210" ry="6" />

      <!-- on the desk: the mug, the plant, the case landing -->
      <path class="ppr" d="M142 212 v-18 h18 v18 a3 3 0 0 1 -3 3 h-12 a3 3 0 0 1 -3 -3z" />
      <path class="ppr ln" stroke-width="3" d="M160 198 c7 0 7 9 0 9" />
      <path class="sa3 ln" stroke-width="1.6" opacity="0.7" d="M147 188 c-2 -4 2 -6 0 -10 M154 188 c-2 -4 2 -6 0 -10" />
      <path class="pl2" d="M394 212 l-4 -22 h28 l-4 22z" />
      <path class="sg3" d="M404 190 c-12 -6 -14 -22 -8 -30 c6 8 8 18 8 30z" />
      <path class="sg2" d="M405 190 c2 -14 10 -24 20 -26 c0 12 -8 22 -20 26z" />
      <ellipse class="shd" opacity="0.2" cx="306" cy="212" rx="34" ry="4" />
      <g transform="translate(306 186) rotate(-7)" filter="url(#{uid}-lift)">
        <path class="pl3" d="M-34 -14 a4 4 0 0 1 4 -4 h14 l5 5 h41 a4 4 0 0 1 4 4 v30 a4 4 0 0 1 -4 4 h-60 a4 4 0 0 1 -4 -4z" />
        <rect class="ppr" x="-28" y="-14" width="54" height="26" rx="2" transform="rotate(-4)" />
        <path class="pl2" d="M-34 -6 a4 4 0 0 1 4 -4 h60 a4 4 0 0 1 4 4 v25 a4 4 0 0 1 -4 4 h-60 a4 4 0 0 1 -4 -4z" />
        <circle class="sa2" cx="0" cy="6" r="8" /><circle class="sa1 ln" cx="0" cy="6" r="5.4" stroke-width="1.4" />
        <path class="pl1 ln" stroke-width="2" opacity="0.8" d="M-26 15 h14" />
      </g>
      <g transform="translate(340 166)"><circle class="sa2" r="7" /><circle class="sa1" r="3" /></g>
    </g>
  {/snippet}
</Illo>
