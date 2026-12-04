<!-- A state word: colour plus word plus glyph, always together. -->
<script lang="ts">
  import Icon from './Icon.svelte';
  import type { GlyphName } from './glyphs';
  const W: Record<string, [string, GlyphName, string]> = {
    holds: ['holds', 'check', 'Within limit'], breach: ['breach', 'alert', 'Broken'], unchecked: ['warn', 'gap', 'Could not check'], waiting: ['pen', 'pen', 'Waiting for a person'],
    paused: ['warn', 'pause', 'Paused'], stopped: ['breach', 'stop', 'Stopped'], running: ['holds', 'play', 'Running'], off: ['off', 'minus', 'Off'], done: ['holds', 'check', 'Done'], late: ['warn', 'clock', 'Late'], tripping: ['warn', 'alert', 'Outside the limit']
  };
  let { kind, text }: { kind: string; text?: string } = $props();
  const w = $derived(W[kind] ?? ['off', 'dot', kind]);
</script>

<span class="wd {w[0]}"><Icon name={w[1]} />{text ?? w[2]}</span>
