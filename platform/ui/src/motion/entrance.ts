/**
 * The once-per-session press entrance (component-effects-studio "Press" and "Entrance"; operator decision 11 Oct
 * 2026; shared by platform/ui, decision D23). press.ts (or the console's app.html) adds html.press.intro at first
 * paint on the first load of a browser session (never under reduced motion) and the page shows PressSheet: ten ink
 * columns over a title card. When the page has its data, runEntrance() adds html.pressing: the columns part over
 * 700 ms (50 ms stagger) and the title fades; from 520 ms the content is set like type: [data-enter] blocks rise
 * 8 px, the hero headline is revealed through a mask line by line, rows rise 4 px and tiles 6 px. Any key (not Tab)
 * or pointer down finishes everything at once. At the end every animation is cancelled and the classes removed, so
 * the page is fully static. A 3.2 s safety timeout (armPress) guarantees the page can never stay hidden.
 *
 * The selectors default to the research Home's; a console passes its own.
 */
const TYPE = 'cubic-bezier(.16, 1, .3, 1)';
const RISE = 'cubic-bezier(.22, 1, .36, 1)';

export type EntranceTargets = {
  /** Session storage key that marks the entrance as seen. */
  key?: string;
  /** Blocks that rise 8 px, 50 ms apart, from 520 ms. */
  blocks?: string;
  /** The hero headline, revealed through a mask from 560 ms. */
  head?: string;
  /** The headline's lines (spans), each lifted 0.6 em, 70 ms apart. */
  headLines?: string;
  /** Rows that rise 4 px, 30 ms apart, from 820 ms. */
  rows?: string;
  /** Tiles that rise 6 px, 40 ms apart, from 900 ms. */
  tiles?: string;
};

export const RESEARCH_HOME: Required<EntranceTargets> = {
  key: 'longtail.press',
  blocks: '[data-enter]',
  head: '[data-component="HomeHero"] .head',
  headLines: '[data-component="HomeHero"] .head > span',
  rows: '[data-block="queue"] [data-rows] > [data-row]',
  tiles: '[data-block="tiles"] [data-tile]',
};

export function runEntrance(targets: EntranceTargets = {}): void {
  const t = { ...RESEARCH_HOME, ...targets };
  const root = document.documentElement;
  if (!root.classList.contains('press')) return;
  try { sessionStorage.setItem(t.key, '1'); } catch { /* private window */ }
  const anims: Animation[] = [];
  const at = (els: Iterable<Element>, keys: Keyframe[], dur: number, start: number, stagger = 0, easing = RISE) => {
    let i = 0;
    for (const el of els) anims.push(el.animate(keys, { duration: dur, delay: start + i++ * stagger, easing, fill: 'both' }));
  };
  const q = (s: string) => document.querySelectorAll(s);
  root.classList.add('pressing');
  at(q(t.blocks), [{ opacity: 0, translate: '0 8px' }, { opacity: 1, translate: '0 0' }], 420, 520, 50);
  at(q(t.head), [{ clipPath: 'inset(0 -0.12em 100% -0.12em)' }, { clipPath: 'inset(-0.3em -0.12em -0.3em -0.12em)' }], 620, 560, 0, TYPE);
  at(q(t.headLines), [{ translate: '0 0.6em' }, { translate: '0 0' }], 620, 560, 70, TYPE);
  at(q(t.rows), [{ opacity: 0, translate: '0 4px' }, { opacity: 1, translate: '0 0' }], 300, 820, 30);
  at(q(t.tiles), [{ opacity: 0, translate: '0 6px' }, { opacity: 1, translate: '0 0' }], 360, 900, 40);

  let done = false;
  const finish = () => {
    if (done) return;
    done = true;
    for (const a of anims) a.cancel();
    root.classList.remove('press', 'pressing', 'intro');
    removeEventListener('keydown', onKey, true);
    removeEventListener('pointerdown', finish, true);
  };
  const onKey = (e: KeyboardEvent) => { if (e.key !== 'Tab') finish(); };
  addEventListener('keydown', onKey, true);
  addEventListener('pointerdown', finish, true);
  const last = anims.reduce<Animation | null>((m, a) => {
    const tm = a.effect?.getComputedTiming();
    const end = (Number(tm?.delay) || 0) + (Number(tm?.activeDuration) || 0);
    const mt = m?.effect?.getComputedTiming();
    return !m || end > (Number(mt?.delay) || 0) + (Number(mt?.activeDuration) || 0) ? a : m;
  }, null);
  if (last) last.finished.then(finish, finish);
  else setTimeout(finish, 1200);
}
