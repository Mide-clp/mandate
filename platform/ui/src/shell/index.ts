/** Shell parts (platform/ui, decisions D23 and D37). Each console keeps its own top bar and navigation layout (D21) and builds
 *  them from these: Banner, KillSwitch, ShortcutSheet, CommandBar, TipLayer (and SignInDialog once SignInArt lands). */
export { default as Banner } from './Banner.svelte';
export { default as KillSwitch } from './KillSwitch.svelte';
export { default as ShortcutSheet, type ShortcutRow } from './ShortcutSheet.svelte';
export { default as CommandBar, type CommandItem, type CommandGroup } from './CommandBar.svelte';
export { default as TipLayer } from './TipLayer.svelte';
// The one status toast: mount Toast once, call toast() or dismissToast() from anywhere.
export { default as Toast } from './Toast.svelte';
export { toast, dismissToast, type ToastOptions } from './toast.svelte.js';
export { default as SignInDialog } from './SignInDialog.svelte';
// The app and platform switcher, every app's bell and the app marks (decision D37): one of each for every console.
export { default as AppSwitcher } from './AppSwitcher.svelte';
export { default as AppMark } from './AppMark.svelte';
export { default as PlatformBell } from './PlatformBell.svelte';
export * from './platform';
// Wallet sign-in for users (PRODUCT-PRINCIPLES): no wallet library, the app passes the callbacks.
export { default as WalletSignIn, type WalletStep } from './WalletSignIn.svelte';
