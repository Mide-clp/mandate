/** Shell parts (platform/ui). Each app keeps its own top bar and navigation layout and builds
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
// Wallet sign-in for users: no wallet library, the app passes the callbacks.
export { default as WalletSignIn, type WalletStep } from './WalletSignIn.svelte';
