<!-- Signatures as seats in pen blue: one circle per signature needed, filled for each one given. -->
<script lang="ts">
  let { signed, need }: { signed: number; need: number } = $props();
</script>

<span class="seats" role="img" aria-label="{signed} of {need} signatures">{#each Array.from({ length: need }) as _, i (i)}<i class={i < signed ? 'on' : 'need'}></i>{/each}</span>
