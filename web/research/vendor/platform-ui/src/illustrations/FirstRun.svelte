<!--
  FirstRun: the console's one illustration, "the empty in-tray" (empty states skill). Six ink strokes, no fills, 2 px
  on screen at 240 by 160 and 180 by 120 (non-scaling stroke), fg.muted on paper, decorative (the heading labels it).
  Props: small (180 by 120, under 640 px).
-->
<script lang="ts">
  let { small = false }: { small?: boolean } = $props();
</script>

<svg class="tray" viewBox="0 0 240 160" width={small ? 180 : 240} height={small ? 120 : 160} fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">
  <path d="M76 36 H204" vector-effect="non-scaling-stroke" />
  <path d="M76 36 L36 92" vector-effect="non-scaling-stroke" />
  <path d="M204 36 L164 92" vector-effect="non-scaling-stroke" />
  <path d="M36 92 H164 V116 H36 Z" vector-effect="non-scaling-stroke" />
  <path d="M50 80 H168" vector-effect="non-scaling-stroke" />
  <path d="M44 124 H172" vector-effect="non-scaling-stroke" />
</svg>

<style>
  .tray { display: block; color: var(--fg-muted); }
</style>
