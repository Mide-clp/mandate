<!-- Spinner, restyled (buttons and motion skills): the Lucide loader-circle three-quarter arc at 16 px, stroke 2, in
     currentColor, spinning at motion.spin linear; a static glyph in fg.muted under reduced motion. -->
<script lang="ts">
	import LoaderCircle from '@lucide/svelte/icons/loader-circle';
	import { cn } from "#lib/utils.js";

	let { class: className, role = "status", "aria-label": ariaLabel = "Loading" }: { class?: string; role?: string; "aria-label"?: string } = $props();
</script>

<LoaderCircle {role} size={16} strokeWidth={2} aria-label={ariaLabel} data-slot="spinner" class={cn("spinner", className)} />

<style>
	:global([data-slot="spinner"]) { display: inline-block; flex: none; animation: spin var(--motion-spin) linear infinite; }
	@media (prefers-reduced-motion: reduce) { :global([data-slot="spinner"]) { animation: none; color: var(--fg-muted); } }
</style>
