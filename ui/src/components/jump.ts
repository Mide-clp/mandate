/**
 * Goes to a view on the page. It waits up to 3 s for the heading with this id, while the page data arrives.
 * It scrolls the heading below the top bar and moves focus to it, for keyboard and screen reader users.
 * It marks the heading data-landed for one flash, so the eye finds it.
 * The flash CSS is in layers.css. Reduced motion keeps only the focus.
 * Mark each sticky element at the top that the heading must clear with data-sticky-top.
 * The TopBar, AppBar and OnThisPage do not need the mark.
 */
export function jumpTo(id: string, { focus = true, wait = 3000 }: { focus?: boolean; wait?: number } = {}): Promise<boolean> {
  const t0 = performance.now();
  return new Promise((resolve) => {
    const tick = () => {
      const el = document.getElementById(id);
      if (!el) { if (performance.now() - t0 < wait) requestAnimationFrame(tick); else resolve(false); return; }
      const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;
      // Clear each element that sticks to the top (the top bar, and the On this page rail when the page has one).
      const sticky = [...document.querySelectorAll<HTMLElement>('[data-component="TopBar"], [data-component="AppBar"], [data-sticky-top], [data-component="OnThisPage"]')];
      const under = Math.max(0, ...sticky.map((s) => s.getBoundingClientRect().height + (getComputedStyle(s).position === 'sticky' ? parseFloat(getComputedStyle(s).top) || 0 : 0)));
      scrollTo({ top: el.getBoundingClientRect().top + scrollY - under - 16, behavior: reduce ? 'auto' : 'smooth' });
      if (focus) { if (!el.hasAttribute('tabindex')) el.setAttribute('tabindex', '-1'); el.focus({ preventScroll: true }); }
      el.dataset.landed = '';
      setTimeout(() => { delete el.dataset.landed; }, 1200);
      resolve(true);
    };
    tick();
  });
}
