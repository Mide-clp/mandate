// The wallet in view, and the wallets that this browser checked.
// The wallet in view is the last one picked in this tab, else the signed-in wallet.
// Your coins, Activity and Record follow it, and say whose wallet it is.
// Mandate never lists a coin that nobody brought. Thus, with no wallet in view, the first place is the front door.
// This browser keeps the checked wallets, newest first, with their last total value and count of coins that need the person.
// Signed in, the labelled wallets come from Mandate (GET /api/me/wallets).
import { api, send } from '$lib/api';
import { app } from './app.svelte';

const KEY = 'm-view';
const CHECKED = 'm-checked';
const MAX = 12;

export type Checked = { address: string; at: string; total_usd?: number | null; need_you?: number | null; label?: string | null; saved?: boolean; checked_at?: string; own?: boolean };
export type MyTeam = { id: string; name: string; multisig: string; vault?: string | null; vault_total_usd?: number | null; line?: string };

class View {
  entered = $state<string | null>(null);
  /** True when the wallet menu in the bar is open. Change on a page also opens it. */
  menu = $state(false);
  checked = $state<Checked[]>([]);
  /** The Squads teams of the signed-in wallet, from Mandate. Empty until read. */
  teams = $state<MyTeam[]>([]);
  /** The signed-in wallet's last stored value, and its coins that need the person. Null until read. */
  own = $state<Checked | null>(null);
  private readFor = '\u0000';
  constructor() {
    try {
      addEventListener('pagehide', () => this.flush());
      this.entered = sessionStorage.getItem(KEY);
      this.checked = JSON.parse(localStorage.getItem(CHECKED) ?? '[]');
    } catch {
      /* private mode */
    }
  }
  /** The wallet whose coins the places show. */
  get address(): string | null {
    return this.entered ?? app.wallet;
  }
  /** True when the wallet in view is the signed-in one. */
  get mine(): boolean {
    return !!app.wallet && this.address === app.wallet;
  }
  /** The path of Your coins. */
  get home(): string {
    return this.entered && this.entered !== app.wallet ? `/wallet/${encodeURIComponent(this.entered)}` : '/';
  }
  /** The label the person gave a wallet, if any. */
  label(address: string | null | undefined): string {
    return (address && this.checked.find((c) => c.address === address)?.label) || '';
  }
  /** Picks the wallet in view. null goes back to the signed-in wallet, or to none. */
  enter(address: string | null) {
    this.entered = address && address !== app.wallet ? address : null;
    try {
      if (this.entered) sessionStorage.setItem(KEY, this.entered);
      else sessionStorage.removeItem(KEY);
    } catch {
      /* private mode */
    }
  }
  /** Puts a wallet with a read page at the top of the checked wallets, with the page's figures. */
  remember(address: string, total_usd: number | null, need_you: number | null) {
    if (address === app.wallet) return;
    const old = this.checked.find((c) => c.address === address);
    // A failed read keeps the wallet's last figures, or none, and still moves the wallet to the top.
    const read = total_usd != null || need_you != null ? { total_usd, need_you } : {};
    this.checked = [{ ...old, address, at: new Date().toISOString(), ...read }, ...this.checked.filter((c) => c.address !== address)].slice(0, MAX);
    this.keep();
  }
  /** The last removed wallet. Undo can bring it back for 10 seconds. After that time, Mandate gets the removal. */
  removed = $state<{ c: Checked; at: number; i: number; entered: boolean } | null>(null);
  private gone: ReturnType<typeof setTimeout> | undefined;
  /** Mandate forgets a checked wallet for this person. The screen changes at once. The account changes after 10 seconds.
   *  Undo stops the removal. The signed-in wallet is never removed. Shared research and coins on the list stay. */
  remove(address: string) {
    if (address === app.wallet) return;
    this.flush();
    const i = this.checked.findIndex((c) => c.address === address);
    if (i < 0) return;
    const entered = this.entered === address;
    this.removed = { c: this.checked[i], at: Date.now(), i, entered };
    this.checked = this.checked.filter((c) => c.address !== address);
    if (entered) this.enter(null);
    this.keep();
    this.gone = setTimeout(() => this.flush(), 10_000);
  }
  /** Puts the last removed wallet back in its old position. */
  undo() {
    const r = this.removed;
    if (!r) return;
    clearTimeout(this.gone);
    this.removed = null;
    const rest = this.checked.filter((c) => c.address !== r.c.address);
    this.checked = [...rest.slice(0, r.i), r.c, ...rest.slice(r.i)].slice(0, MAX);
    if (r.entered) this.enter(r.c.address);
    this.keep();
  }
  /** Sends a pending removal to Mandate now: the time ended, another removal came, or the page closes. */
  flush() {
    const r = this.removed;
    if (!r) return;
    clearTimeout(this.gone);
    this.removed = null;
    if (app.signedIn) api(`/api/me/wallets/${encodeURIComponent(r.c.address)}`, { ...send('DELETE'), keepalive: true }).catch(() => {});
  }
  forget(address: string) {
    this.remove(address);
  }
  /** Saves a checked wallet with a label, for the signed-in wallet. On failure, returns the sentence to print. */
  async save(address: string, label: string): Promise<string> {
    try {
      await api(`/api/me/wallets/${encodeURIComponent(address)}`, send('PUT', { name: label }));
    } catch (e) {
      return (e as { sentence?: string })?.sentence || 'The wallet was not saved. Try again in a minute.';
    }
    const old = this.checked.find((c) => c.address === address);
    this.checked = [{ at: new Date().toISOString(), ...old, address, label, saved: true }, ...this.checked.filter((c) => c.address !== address)].slice(0, MAX);
    this.keep();
    return '';
  }
  /** Reads the signed-in wallet's saved wallets and teams, one time for each wallet.
   *  If the core does not list them, the browser's list stays, and the teams come from /api/me. */
  read() {
    const w = app.wallet ?? '';
    if (w === this.readFor) return;
    this.readFor = w;
    this.teams = [];
    if (!w) return;
    api<{ own?: { address: string; value_usd?: number | null; needs?: number | null; read_at?: string | null }; checked?: { address: string; name?: string; value_usd?: number | null; needs?: number | null; checked_at?: string }[]; teams?: MyTeam[] }>('/api/me/wallets').then(
      (x) => {
        if (app.wallet !== w) return;
        this.teams = x.teams ?? [];
        this.own = x.own ? { address: x.own.address, at: x.own.read_at ?? '', total_usd: x.own.value_usd ?? null, need_you: x.own.needs ?? null } : null;
        const kept = (x.checked ?? []).filter((c) => c.address !== w).map((c) => ({ address: c.address, at: c.checked_at ?? '', total_usd: c.value_usd ?? null, need_you: c.needs ?? null, label: c.name || null, saved: !!c.name }));
        const here = this.checked.filter((c) => !kept.some((k) => k.address === c.address));
        this.checked = [...kept, ...here].sort((a, b) => (b.at ?? '').localeCompare(a.at ?? '')).slice(0, MAX);
        this.keep();
      },
      () => {}
    );
  }
  private keep() {
    try {
      localStorage.setItem(CHECKED, JSON.stringify(this.checked));
    } catch {
      /* private mode */
    }
  }
}

export const view = new View();
