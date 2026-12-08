/**
 * The store of the status toast. Toast.svelte shows it. One toast at a time: a new toast replaces the current one.
 *   toast('Saved.')                       shows it for the default 4 s
 *   toast('Copied.', { duration: 2000 })  its own time on screen, in ms
 *   dismissToast()                        closes it now
 * The timer runs in Toast.svelte. It pauses while the toast is hovered or has focus.
 */
export type ToastItem = { id: number; message: string; duration: number };
export type ToastOptions = { duration?: number };

/** The default time on screen, in ms. */
export const TOAST_DURATION = 4000;

let seq = 0;
export const toastState = $state<{ current: ToastItem | null }>({ current: null });

export function toast(message: string, opts?: ToastOptions): void {
  toastState.current = { id: ++seq, message, duration: opts?.duration ?? TOAST_DURATION };
}

export function dismissToast(): void {
  toastState.current = null;
}
