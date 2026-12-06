<!-- Toaster, restyled: the one toast, bg.popover with a border.subtle hairline, 12 px radius,
     360 px wide, 14 px sentence text, no rich colours, no close button, no type icons (the sentence carries the
     meaning); motion comes from the unlayered override in app.css. Theme follows data-theme through theme.resolved. -->
<script lang="ts">
	import { theme } from "#lib/theme.svelte";
	import { Toaster as Sonner, type ToasterProps as SonnerProps } from "svelte-sonner";

	let { ...restProps }: SonnerProps = $props();
</script>

<Sonner
	theme={theme.resolved === "night" ? "dark" : "light"}
	class="toaster"
	containerAriaLabel="Messages"
	hotkey={[]}
	style="--normal-bg: var(--bg-popover); --normal-text: var(--fg); --normal-border: var(--border-subtle); --border-radius: var(--radius-lg); --width: 360px; --toast-icon-margin-start: 0; --toast-icon-margin-end: 0;"
	toastOptions={{ unstyled: false, classes: { toast: "mandate-toast t-body", actionButton: "mandate-toast-action" } }}
	{...restProps}
/>

<style>
	:global(.mandate-toast) { font-family: var(--font-sans); font-size: var(--text-body); line-height: var(--text-body-lh); box-shadow: var(--shadow-ambient); }
	:global(.mandate-toast .mandate-toast-action) { background: none; color: var(--fg); font-family: var(--font-sans); font-size: var(--text-body); font-weight: 400; text-decoration: underline; text-decoration-thickness: 1px; text-underline-offset: 2px; cursor: pointer; }
</style>
