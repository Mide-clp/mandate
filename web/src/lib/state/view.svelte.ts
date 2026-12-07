// The wallet in view, and the wallets this browser has checked. The wallet in view is the one picked last (kept for
// this tab), else the signed-in wallet. Your coins, Activity and Record follow it, and say whose wallet it is.
// Mandate never lists a coin nobody brought, so with no wallet in view the first place is the front door.
// The wallets checked are kept in this browser, newest first, with what their page last said (total value and how
// many coins need the person). Signed in, the wallets saved with a label come from Mandate (GET /api/me/wallets).
import { api, send } from '$lib/api';
import { app } from './app.svelte';

const KEY = 'm-view';
const CHECKED = 'm-checked';
const MAX = 12;

export type Checked = { address: string; at: string; total_usd?: number | null; need_you?: number | null; label?: string | null; saved?: boolean; checked_at?: string; own?: boolean };
export type MyTeam = { id: string; name: string; multisig: string; vault?: string | null; vault_total_usd?: number | null; line?: string };

class View {
  entered = $state<string | null>(null);
  /** The wallet menu in the bar is open (Change on a page opens it too). */
  menu = $state(false);
  checked = $state<Checked[]>([]);
  /** Squads teams the signed-in wallet is a member of, as Mandate lists them; empty until read. */
  teams = $state<MyTeam[]>([]);
  /** The signed-in wallet's own last stored value and coins that need the person; null until read. */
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
  /** Where Your coins is. */
  get home(): string {
    return this.entered && this.entered !== app.wallet ? `/wallet/${encodeURIComponent(this.entered)}` : '/';
  }
  /** The label the person gave a wallet, if any. */
  label(address: string | null | undefined): string {
    return (address && this.checked.find((c) => c.address === address)?.label) || '';
  }
  /** Picks the wallet in view; null goes back to the signed-in wallet (or to none). */
  enter(address: string | null) {
    this.entered = address && address !== app.wallet ? address : null;
    try {
      if (this.entered) sessionStorage.setItem(KEY, this.entered);
      else sessionStorage.removeItem(KEY);
    } catch {
      /* private mode */
    }
  }
  /** Notes a wallet whose page was read, with what it said, at the top of the wallets checked. */
  remember(address: string, total_usd: number | null, need_you: number | null) {
    if (address === app.wallet) return;
    const old = this.checked.find((c) => c.address === address);
    // a read that failed keeps what the wallet showed last (or nothing yet), and still moves it to the top
    const read = total_usd != null || need_you != null ? { total_usd, need_you } : {};
    this.checked = [{ ...old, address, at: new Date().toISOString(), ...read }, ...this.checked.filter((c) => c.address !== address)].slice(0, MAX);
    this.keep();
  }
  /** The wallet removed last, which can be put back for 10 seconds; its removal reaches Mandate when that time ends. */
  removed = $state<{ c: Checked; at: number; i: number; entered: boolean } | null>(null);
  private gone: ReturnType<typeof setTimeout> | undefined;
  /** Mandate forgets a checked wallet for this person: at once on screen, and for the account after 10 seconds unless
   *  Undo is pressed. The signed-in wallet is never removed. Shared research and coins on the list stay. */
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
  /** Puts back the wallet removed last, where it was. */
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
  /** Sends a pending removal to Mandate now (the time ended, another removal, or the page is closing). */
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
  /** Saves a checked wallet with a label, for the signed-in wallet. Answers the sentence to print when it fails. */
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
  /** Reads the signed-in wallet's saved wallets and teams once per wallet. A Mandate that does not list them yet leaves
   *  this browser's list as it is, and the teams from who is signed in. */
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
