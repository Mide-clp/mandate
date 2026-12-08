/**
 * The few items of app state that the shared components read.
 * Each app writes them from its own stores in its layout. Nothing here fetches.
 * The defaults keep a component correct when an app never sets them (stories, an app without a pause).
 *
 * - paused: the app is paused or halted. A primary Button renders as neutral, unless it is the button that resumes.
 * - state, stateWords: the state key of the app, and the word that the Masthead dateline prints for it.
 * - blocking: the open dialogs other than the shortcut sheet. While it is above zero, the keyboard registry of an app
 *   ignores character keys. ConfirmDialog and Sheet call block() and release on close.
 * - quietUntil: no highlighter flash before this time (an action of the app, or a catch-up refetch).
 * - inspectorDocked: a docked Inspector is open, so a shell can collapse its side navigation.
 * - showKeys: tooltips (Tip, TipLayer) print their keyboard shortcut as a keycap. Off by default.
 *   The words and the drawing of a screen explain it, not key chips. The command bar and the shortcut sheet always show keys.
 */
import { untrack } from 'svelte';

class Ui {
  paused = $state(false);
  state = $state('running');
  stateWords = $state<Record<string, string>>({ running: 'Running', paused: 'Paused', stopping: 'Stopping', unknown: 'State unknown' });
  /** The states that the dateline prints in the alert colour. */
  alertStates = $state<string[]>(['paused', 'stopped', 'halted', 'budget']);
  blocking = $state(0);
  inspectorDocked = $state(false);
  /** Tooltips print their shortcut keys (the keys of Tip, the "(Esc)" of TipLayer). Off by default. An app turns it on. */
  showKeys = $state(false);
  /** No figure flashes until this time (ms since epoch): an action of the operator, a reconnect refetch. The app writes it. */
  quietUntil = $state(0);
  /** Increments blocking. Call the returned function to release. It is untracked, so an effect that blocks does not
   *  run again because of its own block. */
  block(): () => void {
    untrack(() => { this.blocking++; });
    let done = false;
    return () => { if (!done) { done = true; untrack(() => { this.blocking = Math.max(0, this.blocking - 1); }); } };
  }
}
export const ui = new Ui();
