/**
 * The one keyboard registry (headers skill, WCAG 2.1.4). The layout's keydown handler calls
 * handle(); components register bindings and never add their own single-key listeners.
 * Character keys are inert inside editable targets and while a dialog other than the shortcut
 * sheet is open, and switch off with the Tune setting (mirrored to localStorage mandate_shortcuts).
 * Modifier shortcuts (mod+k, mod+b) are always on.
 */
import { untrack } from 'svelte';
import { chordScreens } from './screens';

export type Scope = 'global' | 'list' | 'queue';
export type Binding = { key: string; scope: Scope; run: (e: KeyboardEvent) => void; modifier?: boolean };
const KEY = 'mandate_shortcuts';
const CHORD_MS = 1000;

// A checkbox takes no typing, so X still selects from a focused row box; Space stays the box's own (see handle).
const checkbox = (t: EventTarget | null) => (t as HTMLElement | null)?.matches?.('input[type="checkbox"]') ?? false;
const editable = (t: EventTarget | null) => {
  const el = t as HTMLElement | null;
  if (!el || typeof el.closest !== 'function') return false;
  if (checkbox(el)) return false;
  return !!el.closest('input, textarea, select, [contenteditable=""], [contenteditable="true"], [role="textbox"], [role="searchbox"], [role="combobox"], [role="spinbutton"], [role="slider"]');
};

class Shortcuts {
  enabled = $state(true);
  /** Scopes with a live listener; a list registers 'list' while mounted. */
  activeScopes = $state<Scope[]>(['global']);
  /** Number of open dialogs that are not the shortcut sheet; character keys are inert while above zero. */
  blocking = $state(0);
  pendingChord = $state(false);
  private bindings = new Set<Binding>();
  /** Bumped on every register and unregister, so the sheet can tell which keys work on this page. */
  version = $state(0);
  private chordTimer: ReturnType<typeof setTimeout> | null = null;
  private chords = new Map<string, () => void>();

  start() {
    try { const s = localStorage.getItem(KEY); if (s === 'off') this.enabled = false; } catch { /* ignore */ }
  }
  setEnabled(v: boolean) {
    this.enabled = v;
    try { localStorage.setItem(KEY, v ? 'on' : 'off'); } catch { /* ignore */ }
  }
  register(b: Binding): () => void {
    if (import.meta.env.DEV && !b.modifier && !catalogued(b.key)) console.warn(`shortcut "${b.key}" is not in the shortcut catalogue (lib/nav/shortcuts.svelte.ts)`);
    this.bindings.add(b);
    untrack(() => { this.version += 1; });
    return () => { this.bindings.delete(b); untrack(() => { this.version += 1; }); };
  }
  /** True while some mounted component listens for this key in an active scope (the sheet marks the others). */
  live(key: string): boolean {
    void this.version; void this.activeScopes;
    const k = key === 'space' ? ' ' : key === 'esc' ? 'Escape' : key === 'enter' ? 'Enter' : key;
    for (const b of this.bindings) if (b.key.toLowerCase() === k.toLowerCase() && this.activeScopes.includes(b.scope)) return true;
    return false;
  }
  registerChord(letter: string, run: () => void): () => void { this.chords.set(letter, run); return () => { this.chords.delete(letter); }; }
  // Untracked, so a caller inside an $effect does not subscribe to the state it writes.
  pushScope(s: Scope): () => void { untrack(() => { this.activeScopes = [...this.activeScopes, s]; }); return () => untrack(() => { const i = this.activeScopes.lastIndexOf(s); if (i >= 0) this.activeScopes = this.activeScopes.filter((_, j) => j !== i); }); }
  block(): () => void { untrack(() => { this.blocking += 1; }); return () => untrack(() => { this.blocking = Math.max(0, this.blocking - 1); }); }

  private cancelChord() { this.pendingChord = false; if (this.chordTimer) clearTimeout(this.chordTimer); this.chordTimer = null; }

  handle(e: KeyboardEvent) {
    const mod = e.metaKey || e.ctrlKey;
    if (mod && !e.altKey) {
      const key = `mod+${e.key.toLowerCase()}`;
      for (const b of this.bindings) if (b.modifier && b.key === key) { e.preventDefault(); b.run(e); return; }
      return;
    }
    if (e.key === 'Escape') { if (this.pendingChord) { this.cancelChord(); return; } for (const b of this.bindings) if (b.key === 'Escape' && this.activeScopes.includes(b.scope)) { b.run(e); return; } return; }
    if (e.key === 'Enter') { if (editable(e.target)) return; for (const b of this.bindings) if (b.key === 'Enter' && this.activeScopes.includes(b.scope)) { b.run(e); return; } return; }
    if (e.altKey || e.key.length !== 1) return;            // character keys only from here
    if (editable(e.target) || this.blocking > 0 || !this.enabled) return;
    if (e.key === ' ' && checkbox(e.target)) return;
    const key = e.key.toLowerCase();
    if (this.pendingChord) {
      this.cancelChord();
      const run = this.chords.get(key);
      if (run) { e.preventDefault(); run(); }
      return;
    }
    if (key === 'g' && !e.shiftKey) { this.pendingChord = true; this.chordTimer = setTimeout(() => this.cancelChord(), CHORD_MS); return; }
    for (const b of this.bindings) {
      if (b.modifier || b.key !== e.key) continue;
      if (!this.activeScopes.includes(b.scope)) continue;
      e.preventDefault(); b.run(e); return;
    }
  }
}
export const shortcuts = new Shortcuts();

/**
 * The shortcut catalogue: every key the console answers, in the sheet's order (headers skill). The sheet is built from
 * it plus the screens registry's chords, and register() warns in development about a key missing here, so the sheet
 * and the keys cannot drift apart. `where` names the screen a key works on; the sheet marks a row whose key is not
 * listening on the current page. A row whose keys all carry a modifier (or are Enter or Esc) stays on when single
 * keys are off. Each label is unique; a row with two keys shows both joined by "or".
 */
export type ShortcutRow = { group: string; label: string; keys: string[]; modifier?: boolean; where?: string };
export const catalogue: ShortcutRow[] = [
  { group: 'Command bar', label: 'Open the command bar', keys: ['mod+k', '/'] }, { group: 'Command bar', label: 'Close the command bar', keys: ['esc'], modifier: true },
  { group: 'Lists', label: 'Next row', keys: ['j'] }, { group: 'Lists', label: 'Previous row', keys: ['k'] },
  { group: 'Lists', label: 'Select the row', keys: ['x', 'space'] },
  { group: 'Lists', label: 'Open the row', keys: ['enter'], modifier: true }, { group: 'Lists', label: 'Close the inspector, then clear the cursor', keys: ['esc'], modifier: true },
  { group: 'Action items', label: 'First verb (accept)', keys: ['1'], where: 'Home' }, { group: 'Action items', label: 'Second verb (decline)', keys: ['2'], where: 'Home' },
  { group: 'Action items', label: 'Not now', keys: ['3', 'h'], where: 'Home' }, { group: 'Action items', label: 'Toggle read', keys: ['u'], where: 'Home' },
  { group: 'Action items', label: 'The case against, and back', keys: ['a'], where: 'Home' },
  { group: 'Charts and stages', label: 'Focus the stage or the case', keys: ['f'], where: 'Home, Research, Activity' },
  { group: 'Charts and stages', label: 'Previous and next in the stage', keys: ['[', ']'], where: 'Research, Activity' },
  { group: 'Charts and stages', label: 'Compare two assets', keys: ['c'], where: 'Research' },
  { group: 'Global', label: 'Open this sheet', keys: ['?'] }, { group: 'Global', label: 'Collapse or expand the sidebar', keys: ['mod+b'], modifier: true },
  { group: 'Global', label: 'Close a dialog or sheet', keys: ['esc'], modifier: true },
];
/** Every row the sheet and the Guide's keys list show: the G chords from the screens registry, then the catalogue. */
export const shortcutRows: ShortcutRow[] = [
  ...chordScreens().map((s) => ({ group: 'Navigate', label: `Go to ${s.id === 'guide' ? 'the Guide' : s.label}`, keys: [`g ${s.chord!.toLowerCase()}`] })),
  ...catalogue,
];
const catalogued = (key: string) => {
  const k = key === ' ' ? 'space' : key === 'Escape' ? 'esc' : key === 'Enter' ? 'enter' : key.toLowerCase();
  return catalogue.some((r) => r.keys.includes(k));
};
