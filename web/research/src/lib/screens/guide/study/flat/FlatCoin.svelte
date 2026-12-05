<!--
  FlatCoin: a generic coin seen face on in the flat direction (no real token's mark): a rim offset to the right for
  thickness, an inner ring, a plain five-point star, a warm highlight arc at the top left. Props: x, y (centre), r, tilt
  (degrees, for a rolling coin).
-->
<script lang="ts">
  import { star } from '../../kit/shapes';
  let { x, y, r = 24, tilt = 0 }: { x: number; y: number; r?: number; tilt?: number } = $props();
</script>

<g transform="translate({x} {y}) rotate({tilt})">
  <circle class="sa3" cx={r * 0.16} cy={r * 0.06} {r} />
  <circle class="sa2" {r} />
  <circle class="sa3" r={r * 0.72} opacity="0.35" />
  <circle class="sa1 ln" r={r * 0.72} stroke-width={r * 0.06} opacity="0.9" />
  <path class="sa3" d={star(r * 0.4)} />
  <path class="sa1" d="M0 {-r * 0.4} L{-r * 0.12} {-r * 0.13} L0 0Z" opacity="0.8" />
  <path class="lit ln" stroke-width={r * 0.08} opacity="0.85" d="M{-r * 0.78} {-r * 0.22} A{r * 0.82} {r * 0.82} 0 0 1 {-r * 0.24} {-r * 0.78}" />
</g>
