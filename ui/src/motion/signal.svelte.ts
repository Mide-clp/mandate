/**
 * The signal of the app for stale figures.
 * It watches the event stream of the app and writes :root[data-stream] = live | lost | back.
 * "lost" waits 2 s first, so a short reconnect does not flash.
 * "back" lasts 220 ms (the resolve keyframe), then it goes to "live".
 * While lost, figures marked .signal show the chromatic split and moving scanlines (effects.css).
 * Words always go with the effect (a Masthead prints "Signal lost n s ago", a top bar "Reconnecting").
 *
 * Each app gives its own stream: signal.start(() => stream.status === 'open').
 * The function is read inside an effect. Thus it must read reactive state, so the signal follows it.
 */
export const GRACE_MS = 2000;
export const BACK_MS = 220;

export type StreamState = 'live' | 'lost' | 'back';

export class Signal {
  state = $state<StreamState>('live');
  /** The time when the stream dropped (ms since epoch), for "Signal lost n s ago". */
  since = $state<number | null>(null);
  private started = false;
  private stop: (() => void) | null = null;

  start(isOpen: () => boolean) {
    if (this.started || typeof document === 'undefined') return;
    this.started = true;
    let grace: ReturnType<typeof setTimeout> | null = null;
    let back: ReturnType<typeof setTimeout> | null = null;
    const write = (s: StreamState) => { this.state = s; document.documentElement.dataset.stream = s; };
    write('live');
    this.stop = $effect.root(() => {
      $effect(() => {
        const open = isOpen();
        if (!open) {
          if (this.state === 'live' && !grace) {
            const dropped = Date.now();
            grace = setTimeout(() => { grace = null; this.since = dropped; write('lost'); }, GRACE_MS);
          }
          return;
        }
        if (grace) { clearTimeout(grace); grace = null; }
        if (this.state === 'lost') {
          write('back');
          this.since = null;
          if (back) clearTimeout(back);
          back = setTimeout(() => write('live'), BACK_MS);
        }
      });
    });
  }

  /** Stops the watch (tests, or an app that changes its stream). */
  reset() {
    this.stop?.();
    this.stop = null;
    this.started = false;
    this.state = 'live';
    this.since = null;
    if (typeof document !== 'undefined') delete document.documentElement.dataset.stream;
  }
}

export const signal = new Signal();
