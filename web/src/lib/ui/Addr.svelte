<!-- A wallet or program address, always short (Abc1...xYz2) and always in the mono face: the only mono text. -->
<script lang="ts">
  import { short } from '$lib/format';
  let { address }: { address: string } = $props();
</script>

<span class="addr">{short(address)}</span>
