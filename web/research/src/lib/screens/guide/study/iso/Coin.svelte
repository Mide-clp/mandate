<!--
  Coin: a generic coin (no mark of any real token) standing on its edge in the isometric direction, its face in the
  x-z plane (looking down-left), with a stacked rim for thickness, an inner ring and a plain five-point star (the Guide's generic coin, kit/shapes.ts).
  Props: x, y (screen centre), r (radius), tone (sa for the gold coin, sl for a pale one still being looked at).
-->
<script lang="ts">
  import { star } from '../../kit/shapes';
  let { x, y, r = 20, tone = 'sa' }: { x: number; y: number; r?: number; tone?: string } = $props();
  const t = $derived(Math.max(3, Math.round(r / 4.5)));
</script>

<g transform="matrix(1 0.5 0 1 {x} {y})">
  {#each Array.from({ length: t }, (_, i) => t - i) as k (k)}
    <circle class="{tone}3" cx={k} cy={-k} {r} />
  {/each}
  <circle class="{tone}2" cx="0" cy="0" {r} />
  <circle class="{tone}1 ln" cx="0" cy="0" r={r * 0.74} stroke-width={r * 0.08} opacity="0.9" />
  <path class="{tone}3" d={star(r * 0.4)} />
  <path class="lit ln" opacity="0.75" d="M{-r * 0.62} {-r * 0.3} A{r * 0.7} {r * 0.7} 0 0 1 {-r * 0.12} {-r * 0.68}" stroke-width={r * 0.07} />
</g>
