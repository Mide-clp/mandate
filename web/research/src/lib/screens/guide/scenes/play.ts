/**
 * Plays one of the Guide's scene pictures (scenes/*.svelte): the scene's keyframe tracks (film/motion's Timeline, the
 * same easing vocabulary as the film) become Web Animations on its [data-k] parts, all on one clock that loops while
 * the picture is at least a third in view and pauses when it leaves, so nothing is drawn off screen. Each loop ends
 * on a rest, so the story reads once and then breathes before it repeats.
 * Reduced motion (the system's or the console's own Motion setting): nothing animates; the parts are painted at the
 * scene's `still` moment, the frame chosen to tell the whole story at once.
 * Hooks: the node gets data-scene-state = "playing" | "paused" | "still", and __scene { seek(t), length } for frame
 * captures.
 */
import type { Attachment } from 'svelte/attachments';
import { keyframes, paint, type Track } from '../film/motion';
import { motion } from '#lib/motion.svelte';

export type SceneMotion = { length: number; tracks: Track[]; still: number };

export function play(m: SceneMotion): Attachment<HTMLElement> {
  return (node) => {
    const parts = (k: string) => node.querySelector<SVGElement>(`[data-k="${k}"]`);
    if (motion.reduced) {
      for (const tr of m.tracks) { const el = parts(tr.k); if (el) paint(el, tr, m.still); }
      node.dataset.sceneState = 'still';
      return () => { delete node.dataset.sceneState; };
    }
    const anims: Animation[] = [];
    for (const tr of m.tracks) {
      const el = parts(tr.k);
      if (!el) continue;
      const a = el.animate(keyframes(tr, m.length), { duration: m.length * 1000, iterations: Infinity, fill: 'both' });
      a.pause();
      anims.push(a);
    }
    const set = (on: boolean) => {
      for (const a of anims) { if (on) a.play(); else a.pause(); }
      node.dataset.sceneState = on ? 'playing' : 'paused';
    };
    set(false);
    let seen = false;
    const io = new IntersectionObserver(([e]) => { seen = e.isIntersecting; set(seen && document.visibilityState === 'visible'); }, { threshold: 0.34 });
    io.observe(node);
    const vis = () => set(seen && document.visibilityState === 'visible');
    document.addEventListener('visibilitychange', vis);
    Object.assign(node, { __scene: { length: m.length, seek: (t: number) => { set(false); for (const a of anims) a.currentTime = t * 1000; } } });
    return () => { io.disconnect(); document.removeEventListener('visibilitychange', vis); for (const a of anims) a.cancel(); delete node.dataset.sceneState; };
  };
}
