<!-- A state as a 22 px square: one a day on a condition's strip, one a condition on the Record. -->
<script lang="ts">
  import Icon from './Icon.svelte';
  import { GLYPH, WORD, type St } from './icons';
  let { st, title }: { st: St; title?: string } = $props();
</script>

<span class="cell {st}" title={title ?? WORD[st]}><Icon name={GLYPH[st]} /><span class="vh">{title ?? WORD[st]}</span></span>
