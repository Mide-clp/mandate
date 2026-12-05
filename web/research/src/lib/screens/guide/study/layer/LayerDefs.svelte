<!--
  LayerDefs: the layered direction's shared gradients, one pair per ramp so every cut-paper shape is lit the same
  way (light from the top left): {uid}-g-{ramp} runs highlight to base (a lit face), {uid}-d-{ramp} runs base to
  shade (a turned face), {uid}-sky is the backdrop wash and {uid}-sun the warm key light.
-->
<script lang="ts">
  let { uid }: { uid: string } = $props();
  const ramps = ['sa', 'sg', 'sl', 'pl', 'rd', 'sk'];
</script>

<defs>
  {#each ramps as r (r)}
    <linearGradient id="{uid}-g-{r}" x1="0" y1="0" x2="0.7" y2="1"><stop offset="0" class="{r}1" /><stop offset="1" class="{r}2" /></linearGradient>
    <linearGradient id="{uid}-m-{r}" x1="1" y1="0" x2="0.3" y2="1"><stop offset="0" class="{r}1" /><stop offset="1" class="{r}2" /></linearGradient>
    <linearGradient id="{uid}-d-{r}" x1="0" y1="0" x2="0.7" y2="1"><stop offset="0" class="{r}2" /><stop offset="1" class="{r}3" /></linearGradient>
  {/each}
  <linearGradient id="{uid}-g-ppr" x1="0" y1="0" x2="0.7" y2="1"><stop offset="0" class="ppr" /><stop offset="1" class="gnd" /></linearGradient>
  <linearGradient id="{uid}-sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="sl1" /><stop offset="0.7" class="gnd" /><stop offset="1" class="sa1" /></linearGradient>
  <radialGradient id="{uid}-sun" cx="0.5" cy="0.5" r="0.5"><stop offset="0" class="lit" stop-opacity="0.95" /><stop offset="0.4" class="sa1" stop-opacity="0.55" /><stop offset="1" class="sa1" stop-opacity="0" /></radialGradient>
  <radialGradient id="{uid}-warm" cx="0.5" cy="0.5" r="0.5"><stop offset="0" class="sa1" stop-opacity="0.9" /><stop offset="1" class="sa1" stop-opacity="0" /></radialGradient>
  <linearGradient id="{uid}-beam" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="lit" stop-opacity="0.7" /><stop offset="1" class="lit" stop-opacity="0" /></linearGradient>
</defs>
