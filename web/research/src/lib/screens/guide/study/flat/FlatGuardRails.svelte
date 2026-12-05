<!--
  Flat editorial, scene d: the guard rails, drawn behind a literal rail. The daily budget is a glass jar filling with
  coins up to a red limit line, tagged with the day's sun; the AI switches are two big toggles (one on, one off),
  each under its spark; the big stop button sits on a striped pedestal with its guard cover flipped open, and the
  operator stands ready beside it.
-->
<script lang="ts">
  import Illo from '../Illo.svelte';
  import FlatPerson from './FlatPerson.svelte';
  const spark = 'M0 -9 C1 -2 2 -1 9 0 C2 1 1 2 0 9 C-1 2 -2 1 -9 0 C-2 -1 -1 -2 0 -9Z';
</script>

<Illo kind="flat">
  {#snippet children(uid)}
    <defs>
      <linearGradient id="{uid}-glass" x1="0" x2="1"><stop offset="0" class="sl1" stop-opacity="0.8" /><stop offset="0.25" class="lit" stop-opacity="0.55" /><stop offset="1" class="sl2" stop-opacity="0.4" /></linearGradient>
      <pattern id="{uid}-hz" width="14" height="14" patternUnits="userSpaceOnUse" patternTransform="rotate(40)"><rect class="sa2" width="14" height="14" /><rect class="ink" width="7" height="14" /></pattern>
      <radialGradient id="{uid}-halo"><stop offset="0" class="rd1" stop-opacity="0.9" /><stop offset="1" class="rd1" stop-opacity="0" /></radialGradient>
      <clipPath id="{uid}-jar"><rect x="64" y="132" width="84" height="128" rx="18" /></clipPath>
    </defs>
    <g filter="url(#{uid}-grain)">
      <path class="gnd" d="M30 160 C24 80 110 30 236 30 C360 30 452 76 452 160 C452 244 374 292 240 292 C104 292 36 242 30 160Z" />
      <ellipse class="flr" cx="240" cy="270" rx="216" ry="20" />

      <!-- the daily budget jar -->
      <ellipse class="shd" opacity="0.18" cx="110" cy="262" rx="50" ry="6" />
      <g clip-path="url(#{uid}-jar)">
        {#each [0, 1, 2, 3, 4, 5, 6] as k (k)}
          <rect class="sa3" x="66" y={244 - k * 11} width="80" height="12" rx="6" />
          <ellipse class="sa2" cx="106" cy={244 - k * 11} rx="40" ry="6" />
          <ellipse class="sa1 ln" cx="106" cy={244 - k * 11} rx="24" ry="3" stroke-width="1.2" opacity="0.8" />
        {/each}
      </g>
      <rect x="64" y="132" width="84" height="128" rx="18" fill="url(#{uid}-glass)" />
      <path class="lit ln" stroke-width="5" opacity="0.7" d="M76 150 V236" />
      <path class="rd2 ln" stroke-width="3" stroke-dasharray="7 5" d="M58 160 H154" />
      <path class="rd2" d="M154 152 l12 8 l-12 8z" />
      <rect class="sl2" x="70" y="120" width="72" height="16" rx="5" />
      <rect class="sl1" x="74" y="122" width="40" height="4" rx="2" opacity="0.8" />
      <g transform="translate(110 92) rotate(-20)"><ellipse class="sa3" cx="2" rx="9" ry="12" /><ellipse class="sa2" rx="9" ry="12" /><path class="sa1 ln" stroke-width="1.6" d="M-1.4 -6 v12" /></g>
      <path class="sl3 ln" stroke-width="2" d="M106 108 v-4 M96 112 l-3 -3 M116 112 l3 -3" />
      <path class="ink ln" stroke-width="1.6" d="M142 128 Q156 126 166 116" />
      <g transform="translate(176 108) rotate(10)"><rect class="ppr" x="-15" y="-12" width="30" height="24" rx="4" /><circle class="sa2" r="5.4" />
        <path class="sa3 ln" stroke-width="1.8" d="M0 -9.6 v2 M0 7.6 v2 M-9.6 0 h2 M7.6 0 h2 M-6.8 -6.8 l1.4 1.4 M5.4 5.4 l1.4 1.4 M6.8 -6.8 l-1.4 1.4 M-5.4 5.4 l-1.4 1.4" /></g>

      <!-- the AI switches -->
      <path class="ink ln" stroke-width="5" d="M220 228 V262 M282 228 V262" />
      <rect class="shd" opacity="0.14" x="200" y="136" width="108" height="100" rx="12" />
      <rect class="ppr" x="194" y="130" width="108" height="100" rx="12" />
      <rect class="gnd" x="194" y="216" width="108" height="14" rx="7" opacity="0.8" />
      {#each [[220, true], [276, false]] as [cx, on] (cx)}
        <g transform="translate({cx} 0)">
          <circle class={on ? 'sg1' : 'gnd'} cy="156" r="14" />
          <path class={on ? 'sg3' : 'sl2'} d={spark} transform="translate(0 156)" />
          {#if !on}<path class="sl3 ln" stroke-width="2.4" d="M-9 165 L9 147" />{/if}
          <rect class={on ? 'sg2' : 'sl1'} x="-14" y="180" width="28" height="44" rx="14" />
          <rect class="shd" opacity="0.12" x="-14" y="180" width="28" height="6" rx="3" />
          <circle class="shd" opacity="0.2" cx="1.4" cy={on ? 197.4 : 210.4} r="11" />
          <circle class="ppr" cy={on ? 194 : 208} r="11" />
          <circle class="lit" cx="-3" cy={on ? 190 : 204} r="3.4" />
        </g>
      {/each}

      <!-- the stop button -->
      <circle cx="372" cy="150" r="56" fill="url(#{uid}-halo)" />
      <ellipse class="shd" opacity="0.2" cx="376" cy="266" rx="44" ry="6" />
      <path class="sl3" d="M340 180 h64 v80 a32 8 0 0 1 -64 0z" />
      <path class="ink" d="M376 180 h28 v80 a32 8 0 0 1 -28 8z" opacity="0.35" />
      <rect x="340" y="206" width="64" height="22" fill="url(#{uid}-hz)" />
      <rect class="shd" opacity="0.25" x="376" y="206" width="28" height="22" />
      <ellipse class="sl2" cx="372" cy="180" rx="32" ry="8" />
      <ellipse class="ink" cx="372" cy="178" rx="24" ry="6" />
      <path class="sl1" opacity="0.55" d="M350 176 C346 128 398 124 396 176 C390 150 356 150 350 176z" />
      <path class="lit ln" stroke-width="2.4" opacity="0.8" d="M356 160 C360 142 380 140 388 150" />
      <path class="rd3" d="M352 176 v-10 a20 18 0 0 1 40 0 v10 a20 5 0 0 1 -40 0z" />
      <path class="rd2" d="M352 166 a20 18 0 0 1 40 0 a20 5 0 0 1 -40 0z" />
      <ellipse class="rd1" cx="364" cy="158" rx="7" ry="3.4" opacity="0.85" transform="rotate(-18 364 158)" />

      <FlatPerson x={440} y={266} dir={-1} scale={1.02} shirt="pl" pants="sl" skin="sk3" hair="ink" hairStyle="crop" mood="focus"
        armN={[16, -92, 34, -104]} armF={[18, -88, 14, -66]} />

      <!-- the rail, in front of everything -->
      {#each [42, 130, 218, 306, 394] as px (px)}
        <rect class="sl3" x={px} y="248" width="7" height="48" rx="3" />
      {/each}
      <rect class="sl2" x="24" y="244" width="432" height="10" rx="5" />
      <rect class="lit" x="30" y="245" width="420" height="3" rx="1.5" opacity="0.7" />
      <rect class="sl2" x="24" y="272" width="432" height="7" rx="3.5" />
      <ellipse class="shd" opacity="0.14" cx="240" cy="300" rx="216" ry="5" />
    </g>
  {/snippet}
</Illo>
