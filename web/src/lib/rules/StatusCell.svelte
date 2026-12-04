<!-- StatusCell: word, glyph and colour, with the detail under it: "Broken, since 11:00, 3 checks in a row",
     "Could not check" with why, "Holds, 6% to spare". The word is plain (never a control); its help is the "?" beside it. -->
<script lang="ts">
  import type { Line } from '$lib/types';
  import Icon from '$lib/ui/Icon.svelte';
  import Help from '$lib/ui/Help.svelte';
  import { status } from './rule';
  let { l }: { l: Line } = $props();
  const s = $derived(status(l));
</script>

<span class="st-w {s.cls}"><Icon name={s.icon} /><span><b><Help label={s.word}>{s.word}</Help></b><small>{s.small}</small></span></span>
