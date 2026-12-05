// The wallet in view: the signed-in wallet, else the last address entered (kept for this tab only). Your coins,
// Activity and Record follow it. Mandate never lists a coin nobody brought, so with no wallet in view the first
// place is the front door.
import { app } from './app.svelte';

const KEY = 'm-view';

class View {
  entered = $state<string | null>(null);
  constructor() {
    try {
      this.entered = sessionStorage.getItem(KEY);
    } catch {
      /* private mode */
    }
  }
  /** The wallet whose coins the places show. */
  get address(): string | null {
    return app.wallet ?? this.entered;
  }
  /** True when the wallet in view is the signed-in one. */
  get mine(): boolean {
    return !!app.wallet;
  }
  /** Where Your coins is. */
  get home(): string {
    return app.wallet || !this.entered ? '/' : `/wallet/${encodeURIComponent(this.entered)}`;
  }
  enter(address: string | null) {
    this.entered = address;
    try {
      if (address) sessionStorage.setItem(KEY, address);
      else sessionStorage.removeItem(KEY);
    } catch {
      /* private mode */
    }
  }
}

export const view = new View();
