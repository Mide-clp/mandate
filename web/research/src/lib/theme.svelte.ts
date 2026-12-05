/**
 * The edition (theme) store: one dark source, the data-theme attribute on <html>.
 * The operator's choice is paper, night or system; system resolves to paper or night from
 * prefers-color-scheme at boot and on change, and data-theme is always written.
 * localStorage key mandate.theme holds the choice; an absent key means paper (the memo's default edition);
 * app.html reads it before first paint.
 * A change the operator makes cross-fades the whole page once over 600 ms through the View Transitions API (one
 * compositor snapshot, not a colour transition on every element); it never runs at boot or under reduced motion.
 */
import { flushSync } from 'svelte';
export type Edition = 'paper' | 'night';
export type Choice = Edition | 'system';
const KEY = 'mandate.theme';
const SHARED = 'm-theme';

class ThemeStore {
  choice = $state<Choice>('paper');
  system = $state<Edition>('paper');
  readonly resolved: Edition = $derived(this.choice === 'system' ? this.system : this.choice);
  private started = false;

  start() {
    if (this.started || typeof window === 'undefined') return;
    this.started = true;
    // One choice for the whole of Mandate: the pages outside Research keep it under m-theme (day or night).
    try { this.choice = localStorage.getItem(KEY) === 'system' ? 'system' : localStorage.getItem(SHARED) === 'night' ? 'night' : 'paper'; } catch { /* private window */ }
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    this.system = mq.matches ? 'night' : 'paper';
    mq.addEventListener('change', (e) => { this.system = e.matches ? 'night' : 'paper'; });
    $effect.root(() => { $effect(() => { document.documentElement.dataset.theme = this.resolved; }); });
  }
  set(choice: Choice) {
    const apply = () => { this.choice = choice; flushSync(); document.documentElement.dataset.theme = this.resolved; };
    const reduce = typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    const doc = typeof document !== 'undefined' ? (document as Document & { startViewTransition?: (cb: () => void) => unknown }) : null;
    if (doc?.startViewTransition && !reduce) {
      document.documentElement.dataset.theming = '';
      const vt = doc.startViewTransition(apply) as { finished?: Promise<void> };
      vt.finished?.finally(() => { delete document.documentElement.dataset.theming; });
    } else if (doc) apply();
    else this.choice = choice;
    try { if (choice === 'system') localStorage.setItem(KEY, choice); else { localStorage.removeItem(KEY); localStorage.setItem(SHARED, choice === 'night' ? 'night' : 'day'); } } catch { /* ignore */ }
  }
  toggle() { this.set(this.resolved === 'paper' ? 'night' : 'paper'); }
}
export const theme = new ThemeStore();
