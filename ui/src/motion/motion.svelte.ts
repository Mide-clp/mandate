/** Reduced-motion preference as a rune-backed boolean; listens for change so a mid-session toggle applies. The
 *  console's own Motion setting (Settings, console_motion: full, reduced or none) can only ask for less motion than
 *  the system: reduced or none turns every script-driven entrance off, and CSS motion is cut by the layout's
 *  data-motion attribute (app.css). */
class Motion {
  system = $state(false);
  pref = $state<'full' | 'reduced' | 'none'>('full');
  get reduced() { return this.system || this.pref !== 'full'; }
  private started = false;
  start() {
    if (this.started || typeof window === 'undefined') return;
    this.started = true;
    const mq = window.matchMedia('(prefers-reduced-motion: reduce)');
    this.system = mq.matches;
    mq.addEventListener('change', (e) => { this.system = e.matches; });
  }
}
export const motion = new Motion();
export const reducedMotion = () => motion.reduced;
