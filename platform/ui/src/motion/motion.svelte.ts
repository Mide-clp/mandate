/** The reduced-motion preference as a rune-backed boolean. It listens for change, so a change mid-session applies.
 *  The Motion setting of the app (Settings, console_motion: full, reduced or none) can only ask for less motion than
 *  the system. Reduced or none turns off each script-driven entrance.
 *  The data-motion attribute of the layout (app.css) stops CSS motion. */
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
