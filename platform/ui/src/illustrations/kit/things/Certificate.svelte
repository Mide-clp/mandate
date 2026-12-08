<!--
  Certificate: one position on paper. A paper certificate with a rising line and a sand seal, on a small stand.
  A paper coin is next to it. It shows practice money, not real money. It is drawn at its own origin.
-->
<script lang="ts">
  import Box from '../Box.svelte';
  import Coin from '../Coin.svelte';
  import { LEFT, P } from '../iso';
  const c = P(20, 22, 12);
</script>

<Box x={-26} y={-6} w={46} d={12} h={4} ramp="sa" shadow={14} />
<g transform={LEFT(-24, 4, 50)}>
  <rect class="shd" opacity="0.14" x="2" y="2" width="42" height="46" rx="2" />
  <rect class="ppr" width="42" height="46" rx="2" />
  <rect class="sl1 ln" x="3" y="3" width="36" height="40" rx="1" stroke-width="1" />
  <path class="sl2 ln" stroke-width="1.6" d="M8 10 h22 M8 15 h14" />
  <path class="sg2 ln" stroke-width="2" d="M8 33 l7 -5 l6 3 l9 -9" />
  <circle class="sa3" cx="32" cy="36" r="5" /><circle class="sa1 ln" cx="32" cy="36" r="3" stroke-width="1" />
</g>
<g transform="translate({c[0]} {c[1]})"><Coin r={12} tone="paper" /></g>
