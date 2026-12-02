/**
 * Lands on an in-page view: waits (up to 3 s, while the page's data arrives) for the heading with this id, scrolls
 * it under the top bar, moves focus to it for keyboard and screen reader users, and marks it data-landed for one
 * flash so the eye finds it (the flash is CSS in platform/ui's layers.css; reduced motion keeps only the focus). Anything sticky at the top that
 * the heading must clear is marked data-sticky-top (or is the TopBar, AppBar or OnThisPage).
 */
export function jumpTo(id: string, { focus = true, wait = 3000 }: { focus?: boolean; wait?: number } = {}): Promise<boolean> {
  const t0 = performance.now();
  return new Promise((resolve) => {
    const tick = () => {
      const el = document.getElementById(id);
      if (!el) { if (performance.now() - t0 < wait) requestAnimationFrame(tick); else resolve(false); return; }
      const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;
      // Clear whatever sticks to the top (the top bar, and the On this page rail when the page has one).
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
