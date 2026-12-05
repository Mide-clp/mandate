/** The console's own settings (Settings, section "This console"), read from GET /api/settings/knobs: motion level,
 *  density and the page that opens first. Applied by the layout to the root element (data-motion, data-density) and
 *  to the first navigation of a session. Number format and the Home card order are saved there for later use. */
import type { KnobSection } from '#lib/api/settings';
import { motion } from '#lib/motion.svelte';

const FIRST_KEY = 'mandate.first-page';

export function applyConsolePrefs(sections: KnobSection[] | undefined, path: string, go: (to: string) => void) {
  const sec = sections?.find((s) => s.id === 'console');
  if (!sec) return;
  const val = (k: string) => sec.knobs.find((x) => x.key === k)?.value;
  const m = val('console_motion');
  motion.pref = m === 'reduced' || m === 'none' ? m : 'full';
  const root = document.documentElement;
  root.dataset.motion = motion.pref;
  root.dataset.density = val('console_density') === 'compact' ? 'compact' : 'comfortable';
  const first = val('console_first_page');
  let seen = true;
  try { seen = sessionStorage.getItem(FIRST_KEY) === '1'; sessionStorage.setItem(FIRST_KEY, '1'); } catch { /* private window: no redirect */ }
  if (!seen && path === '/' && typeof first === 'string' && first !== '/' && first.startsWith('/')) go(first);
}
