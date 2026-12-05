<!-- A state in text: its glyph and its word. -->
<script lang="ts">
  import Icon from './Icon.svelte';
  import { GLYPH, WORD, type St } from './icons';
  let { st, word }: { st: St; word?: string } = $props();
</script>

<span class="mk {st}"><Icon name={GLYPH[st]} />{word ?? WORD[st]}</span>
