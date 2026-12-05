<!-- Pass-through (decision D23): Kbd lives in platform/ui; this path stays so no screen changes. -->
<script lang="ts">
  import type { ComponentProps } from 'svelte';
  import Shared from '@platform/ui/components/Kbd.svelte';
  let props: ComponentProps<typeof Shared> = $props();
</script>

<Shared {...props} />
