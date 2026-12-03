import { describe, expect, test } from 'vitest';
import { toast, dismissToast, toastState, TOAST_DURATION } from '../../src/shell/toast.svelte.js';

describe('toast store', () => {
  test('one at a time: a new toast replaces the current one', () => {
    toast('Receipt saved.');
    const first = toastState.current!;
    expect(first.message).toBe('Receipt saved.');
    expect(first.duration).toBe(TOAST_DURATION);
    toast('Budget updated.', { duration: 2000 });
    expect(toastState.current!.message).toBe('Budget updated.');
    expect(toastState.current!.duration).toBe(2000);
    expect(toastState.current!.id).toBeGreaterThan(first.id);
  });
  test('dismissToast closes it', () => {
    toast('Saved.');
    dismissToast();
    expect(toastState.current).toBeNull();
  });
});
