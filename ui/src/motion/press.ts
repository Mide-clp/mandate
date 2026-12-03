/**
 * Arming the press entrance (entrance.ts) at first paint. The research console does this in an inline script in
 * app.html so the sheet covers the very first frame; pressScript() returns that script for any console's app.html,
 * and armPress() does the same from code (for a single page app whose first frame is its own). Never under reduced
 * motion, never twice a browser session, never with ?still in the address (screenshots), and always cleared after
 * SAFETY_MS so the page can never stay hidden.
 */
export const SAFETY_MS = 3200;

export function armPress({ key = 'longtail.press', when = () => true }: { key?: string; when?: () => boolean } = {}): boolean {
  if (typeof window === 'undefined') return false;
  try {
    const reduce = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    const seen = sessionStorage.getItem(key) === '1';
    const root = document.documentElement;
    const motionPref = root.dataset.motion;
    if (reduce || seen || (motionPref && motionPref !== 'full') || /[?&]still\b/.test(location.search) || !when()) return false;
    root.classList.add('press', 'intro');
    setTimeout(() => root.classList.remove('press', 'pressing', 'intro'), SAFETY_MS);
    return true;
  } catch {
    return false;
  }
}

/** The inline first-paint script, for a console's app.html. path is the one pathname the entrance plays on. */
export const pressScript = (key: string, path: string) =>
  `try{var r=window.matchMedia&&window.matchMedia('(prefers-reduced-motion: reduce)').matches;var s=sessionStorage.getItem(${JSON.stringify(key)})==='1';` +
  `if(location.pathname===${JSON.stringify(path)}&&!r&&!s&&!/[?&]still\\b/.test(location.search)){document.documentElement.classList.add('press','intro');` +
  `setTimeout(function(){document.documentElement.classList.remove('press','pressing','intro')},${SAFETY_MS})}}catch(e){}`;
