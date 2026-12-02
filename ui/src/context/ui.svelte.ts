/**
 * The few pieces of console state the shared components read (platform/ui, decision D23). Each console writes them
 * from its own stores in its layout; nothing here fetches. Defaults keep a component sensible when a console never
 * sets them (stories, a console without a pause).
 *
 * - paused: the app is paused or halted; a primary Button renders neutral unless it is the one that resumes.
 * - state, stateWords: the app's state key and the word the Masthead dateline prints for it.
 * - blocking: open dialogs other than the shortcut sheet; a console's keyboard registry ignores character keys while
 *   it is above zero. ConfirmDialog and Sheet call block() and release on close.
 * - quietUntil: no highlighter flash before this time (a console's own action or catch-up refetch).
 * - inspectorDocked: a docked Inspector is open, so a shell can collapse its side navigation.
 */
import { untrack } from 'svelte';

class Ui {
  paused = $state(false);
  state = $state('running');
  stateWords = $state<Record<string, string>>({ running: 'Running', paused: 'Paused', stopping: 'Stopping', unknown: 'State unknown' });
  /** States the dateline prints in the alert colour. */
  alertStates = $state<string[]>(['paused', 'stopped', 'halted', 'budget']);
  blocking = $state(0);
  inspectorDocked = $state(false);
  /** Until when (ms since epoch) no figure flashes: the operator's own action, a reconnect refetch. Written by the console. */
  quietUntil = $state(0);
  /** Increments blocking; call the returned function to release. Untracked, so an effect that blocks never reruns
   *  because of its own block. */
  block(): () => void {
    untrack(() => { this.blocking++; });
    let done = false;
    return () => { if (!done) { done = true; untrack(() => { this.blocking = Math.max(0, this.blocking - 1); }); } };
  }
}
export const ui = new Ui();
