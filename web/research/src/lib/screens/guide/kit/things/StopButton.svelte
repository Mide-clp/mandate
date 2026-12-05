<!--
  StopButton: Stop everything, a big red button on a striped pedestal under a flip-up guard. Moving parts: cover, btn, ring.
  Drawn at its own origin (the point on the floor it stands on), so a station, a tour card or an icon can place it
  with one translate. Moving parts keep the data-k hooks the film animates.
-->
<script lang="ts">
  import { at } from '../iso';
  const uid = $props.id();
</script>

<defs>
  <linearGradient id="{uid}-ped" x1="0" x2="1"><stop offset="0" class="sl2" /><stop offset="1" class="sl3" /></linearGradient>
  <linearGradient id="{uid}-dome" x1="0" x2="1"><stop offset="0" class="rd2" /><stop offset="1" class="rd3" /></linearGradient>
  <pattern id="{uid}-hz" width="10" height="10" patternUnits="userSpaceOnUse" patternTransform="rotate(35)"><rect class="sa2" width="10" height="10" /><rect class="ink" width="5" height="10" /></pattern>
</defs>
<g transform="translate(-6 -37.0)">
    <!-- the stop button under its guard -->
    <g transform="translate({at(40, 34, 0)})">
      <ellipse class="shd" opacity="0.18" cx="16" cy="4" rx="40" ry="14" />
      <g data-k="ring" opacity="0" style="transform-box: view-box; transform-origin: 0px -30px"><ellipse class="rd2 ln" cx="0" cy="-30" rx="40" ry="20" stroke-width="4" /></g>
      <path d="M-28 0 v-30 h56 v30 a28 14 0 0 1 -56 0z" fill="url(#{uid}-ped)" />
      <path d="M-28 -12 v-10 a28 14 0 0 0 56 0 v10 a28 14 0 0 1 -56 0z" fill="url(#{uid}-hz)" />
      <ellipse class="sl3" cx="0" cy="-30" rx="28" ry="14" />
      <ellipse class="ink" cx="0" cy="-31" rx="20" ry="10" />
      <g data-k="btn" style="transform-box: view-box; transform-origin: 0px 0px">
        <path d="M-16 -32 v-8 a16 8 0 0 0 32 0 v8 a16 8 0 0 1 -32 0z" fill="url(#{uid}-dome)" />
        <ellipse class="rd2" cx="0" cy="-40" rx="16" ry="8" />
        <ellipse class="rd1" cx="-5" cy="-42" rx="6" ry="2.6" opacity="0.8" />
      </g>
      <g data-k="cover" style="transform-box: fill-box; transform-origin: 80% 100%">
        <path class="sl1" opacity="0.5" d="M-20 -32 C-22 -64 22 -64 20 -32 C14 -50 -14 -50 -20 -32z" />
        <path class="lit ln" stroke-width="1.6" opacity="0.8" d="M-14 -46 C-10 -56 6 -58 12 -50" />
      </g>
    </g>
</g>
