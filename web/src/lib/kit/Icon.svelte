<script lang="ts">
  import { PATHS, type IconName } from './icons';
  let { name, cls = '' }: { name: IconName; cls?: string } = $props();
</script>

<svg class="ic {cls}" viewBox="0 0 16 16" aria-hidden="true">{@html PATHS[name]}</svg>
