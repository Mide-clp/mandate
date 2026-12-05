// App-wide state: who is signed in (/api/me), the service's mode (/api/mode), the theme, and the sign-in dialog.
import { api } from '$lib/api';
import type { Me, Mode } from '$lib/types';
import { setSample } from '$lib/format';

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
  /** The demo team's id, seen while signed out (the API's viewer access); null when there is none. */
  demoId = $state<number | null>(null);
  theme = $state<Theme>('day');
  /** sample: opened from the sample check-up (its time); the example team is the same team, after the fix. */
  signin = $state<{ open: boolean; state: SignInState; sample?: string; flow?: SignInFlow }>({ open: false, state: 'choose' });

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
  /** No keys: the app shows the recorded team under one banner. */
  get recorded() {
    return this.mode?.mode === 'replay';
  }

  async refresh() {
    const [me, mode] = await Promise.allSettled([api<Me>('/api/me'), api<Mode>('/api/mode')]);
    if (me.status === 'fulfilled') {
      this.me = me.value;
      if (me.value.team?.is_demo) this.demoId = me.value.team.id;
    }
    if (mode.status === 'fulfilled') {
      this.mode = mode.value;
      setSample(mode.value.mode === 'replay');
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

  openSignIn(state: SignInState = 'choose', sample?: string, flow?: SignInFlow) {
    this.signin = { open: true, state, sample, flow };
  }
  closeSignIn() {
    this.signin = { open: false, state: 'choose' };
  }
}

export const app = new AppState();
