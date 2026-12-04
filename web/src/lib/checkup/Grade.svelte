<!-- A part's grade on the check-up: Needs work, Good, Could not check, Not checked (a wallet's signers), Not shown, 2 market days or Not
     checked yet, as a status pill with its glyph. -->
<script lang="ts">
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import type { Grade } from '$lib/checkup';
  import type { GlyphName } from '$lib/ui/glyphs';
  let { g, shown = false }: { g: Grade | 'days'; shown?: boolean } = $props();
  const W: Record<Grade | 'days', [string, '' | 'ok' | 'warn' | 'ink', GlyphName]> = {
    work: ['Needs work', '', 'alert'],
    good: ['Good', 'ok', 'check'],
    unknown: ['Could not check', 'warn', 'clock'],
    none: ['Not checked', 'ink', 'dot'],
    days: ['2 market days', 'ink', 'calendar'],
    not_checked: ['Not checked yet', 'ink', 'clock']
  };
  // a row of the signing table that Solana does not show reads Not shown
  const w = $derived(shown && g === 'none' ? (['Not shown', 'ink', 'dot'] as const) : (W[g] ?? W.unknown));
</script>

<StatusPill text={w[0]} kind={w[1]} icon={w[2]} />
