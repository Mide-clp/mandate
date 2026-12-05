/**
 * Pointer life for the Home stage (docs/design/wireframes/home-stage-3d.md, after Feather Atlas). tilt: the hovered
 * element leans up to `max` degrees toward the pointer (perspective 640 px); with magnet, an element marked
 * data-cursor="true" (the selected row) also pulls up to 3 px across and 1 px down toward it. Eased by a 160 ms
 * transform transition, written once per frame at most, and released on leave. Fine pointers that hover only; under
 * reduced motion nothing moves. Uses transform only, so it never fights the rows' own opacity and height motion.
 */
import { motion } from './motion.svelte';

export function tilt(node: HTMLElement, opts: { max?: number; magnet?: boolean } = {}) {
  if (typeof window === 'undefined' || !window.matchMedia('(hover: hover) and (pointer: fine)').matches) return {};
  let max = opts.max ?? 1.5, magnet = opts.magnet ?? false, raf = 0, px = 0, py = 0;
  const paint = () => {
    raf = 0;
    if (motion.reduced) { node.style.transform = ''; return; }
    const pull = magnet && node.dataset.cursor === 'true';
    if (!max && !pull) { node.style.transform = ''; return; }
    node.style.transform = `perspective(640px) rotateX(${(-py * max).toFixed(2)}deg) rotateY(${(px * max).toFixed(2)}deg)${pull ? ` translate(${(px * 6).toFixed(1)}px, ${(py * 2).toFixed(1)}px)` : ''}`;
  };
  const moveTo = (e: PointerEvent) => {
    const r = node.getBoundingClientRect();
    px = Math.max(-0.5, Math.min(0.5, (e.clientX - r.left) / r.width - 0.5));
    py = Math.max(-0.5, Math.min(0.5, (e.clientY - r.top) / r.height - 0.5));
    if (!raf) raf = requestAnimationFrame(paint);
  };
  const leave = () => { px = 0; py = 0; if (raf) cancelAnimationFrame(raf); raf = 0; node.style.transform = ''; };
  node.style.transition = 'transform 160ms cubic-bezier(0.2, 0, 0.38, 0.9)';
  node.style.transformOrigin = '50% 50%';
  node.addEventListener('pointermove', moveTo);
  node.addEventListener('pointerleave', leave);
  return {
    update(o: { max?: number; magnet?: boolean } = {}) { max = o.max ?? 1.5; magnet = o.magnet ?? false; },
    destroy() { leave(); node.removeEventListener('pointermove', moveTo); node.removeEventListener('pointerleave', leave); node.style.transition = ''; },
  };
}
