/** Shell parts (platform/ui). Each console keeps its own top bar and navigation layout and builds
 *  them from these: Banner, KillSwitch, ShortcutSheet, CommandBar, TipLayer (and SignInDialog once SignInArt lands). */
export { default as Banner } from './Banner.svelte';
export { default as KillSwitch } from './KillSwitch.svelte';
export { default as ShortcutSheet, type ShortcutRow } from './ShortcutSheet.svelte';
export { default as CommandBar, type CommandItem, type CommandGroup } from './CommandBar.svelte';
export { default as TipLayer } from './TipLayer.svelte';
export { default as SignInDialog } from './SignInDialog.svelte';
// The app and platform switcher, every app's bell and the app marks: one of each for every console.
export { default as AppSwitcher } from './AppSwitcher.svelte';
export { default as AppMark } from './AppMark.svelte';
export { default as PlatformBell } from './PlatformBell.svelte';
export * from './platform';
