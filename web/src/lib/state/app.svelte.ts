// App-wide state: who is signed in (/api/me), the service's mode (/api/mode), the theme, and the sign-in dialog.
import { api } from '$lib/api';
import type { Me, Mode } from '$lib/types';

export type Theme = 'day' | 'night';
/** A flow's own words for the sign-in dialog (S16 "Check this every hour"): what to choose, and what happens once
    signed in. onSigned runs after sign-in; it returns the signed-in line and the next step, or null to close. */
export type SignInFlow = {
  kicker?: string;
  chooseSay: string;
  onSigned: () => Promise<{ say: string; next?: { label: string; href: string } } | null>;
};
export type SignInState = 'choose' | 'connecting' | 'waiting' | 'signed' | 'refused' | 'none' | 'expired' | 'failed';

class AppState {
  me = $state<Me | null>(null);
  mode = $state<Mode | null>(null);
  loaded = $state(false);
  theme = $state<Theme>('day');
  signin = $state<{ open: boolean; state: SignInState; flow?: SignInFlow }>({ open: false, state: 'choose' });

  get signedIn() {
    return !!this.me?.signed_in && !!this.me?.subject;
  }
  get wallet() {
    return this.me?.subject ?? null;
  }
  /** The wallet app used to sign in ("Phantom"), kept in this browser only; the server knows the address alone. */
  walletApp = $state<string | null>(null);
  setWalletApp(name: string | null) {
    this.walletApp = name;
    try {
      if (name) localStorage.setItem('m-wallet-app', name);
      else localStorage.removeItem('m-wallet-app');
    } catch {
      /* private mode */
    }
  }
  /** Keys are missing: every page shows the setup screen. */
  get setup() {
    return this.mode?.mode === 'setup';
  }

  async refresh() {
    // the mode first: while a copy is being set up, nothing else is asked for
    try {
      this.mode = await api<Mode>('/api/mode');
    } catch {
      /* the page says it could not load */
    }
    if (this.mode?.mode !== 'setup') {
      try {
        this.me = await api<Me>('/api/me');
      } catch {
        /* signed out */
      }
    }
    this.loaded = true;
  }

  initTheme() {
    try {
      this.walletApp = localStorage.getItem('m-wallet-app');
    } catch {
      /* private mode */
    }
    const t = document.documentElement.dataset.theme;
    this.theme = t === 'night' ? 'night' : 'day';
  }
  toggleTheme() {
    this.theme = this.theme === 'night' ? 'day' : 'night';
    document.documentElement.dataset.theme = this.theme;
    try {
      localStorage.setItem('m-theme', this.theme);
    } catch {
      /* private mode: the choice lasts for this page only */
    }
  }

  openSignIn(state: SignInState = 'choose', flow?: SignInFlow) {
    this.signin = { open: true, state, flow };
  }
  closeSignIn() {
    this.signin = { open: false, state: 'choose' };
  }
}

export const app = new AppState();
