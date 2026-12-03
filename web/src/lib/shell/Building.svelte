<!-- A screen body that is not built yet: a plain "Coming soon" state, Empty-style. The words live in words.ts. -->
<script lang="ts">
  import { soon } from '$lib/words';
  let { what = '' }: { what?: string } = $props();
</script>

<section class="sheet building" aria-label={soon.title}>
  <div class="pad">
    <p class="lab">{soon.title}</p>
    {#if what}<p class="say">{what}</p>{/if}
    <p class="faint small">{soon.line}</p>
  </div>
</section>
<div class="under"><span></span><span class="foot">Times are UTC</span></div>

<style>
  .building .pad { display: grid; gap: 6px; padding: 20px 24px; }
  .small { font-size: 13px; }
</style>
