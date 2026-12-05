<!-- Pass-through (decision D23): RailButton lives in platform/ui; this path stays so no screen changes. -->
<script lang="ts">
  import type { ComponentProps } from 'svelte';
  import Shared from '@platform/ui/components/RailButton.svelte';
  let props: ComponentProps<typeof Shared> = $props();
</script>

<Shared {...props} />
