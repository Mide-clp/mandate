// Your Squads, for the signed-in wallet (GET /api/me/squads), each with its newest check-up.
// The list holds the Squads that the wallet saved, and the Squads that Solana lists it as a member of.
// A save takes the Squads address or a vault address. A member's Squads is never removed. Signed out, the list is empty.
import { api, send, ApiError } from '$lib/api';
import { app } from '$lib/state/app.svelte';
import { day } from '$lib/format';

export type MySquad = {
  multisig: string;
  name: string;
  saved: boolean;
  member: boolean;
  team_id: number | null;
  vault: string;
  vault_total_usd: number | null;
  line: string;
  checkup: { id: string; at: string; sentence: string; need_work: number } | null;
  added_at: string;
  /** Hidden from this person's lists. A member's Squads is hidden, never removed. The team does not change. */
  hidden?: boolean;
};

const noYear = (iso: string) => day(iso).replace(/ \d{4}$/, '');

/** The newest check-up in a few words: how many parts need work, and the time. */
export function gradeLine(s: MySquad): string {
  const c = s.checkup;
  if (!c) return 'Not checked yet';
  const n = c.need_work;
  return `${n ? `${n} ${n === 1 ? 'part needs' : 'parts need'} work` : 'Nothing needs work'} · checked ${noYear(c.at)}`;
}

/** When the newest check-up was made, in a few words. */
export const checkedOn = (s: MySquad): string => (s.checkup ? `Checked ${noYear(s.checkup.at)}` : 'Not checked yet');

class Mine {
  list = $state<MySquad[]>([]);
  /** True after the read of the list for the signed-in wallet, also when the read failed. */
  read = $state(false);
  private wallet = '';

  /** Reads the list one time for each signed-in wallet. force reads it again. */
  load(force = false) {
    if (!app.signedIn) {
      this.list = [];
      this.wallet = '';
      this.read = false;
      return;
    }
    if (!force && this.wallet === app.wallet) return;
    const w = (this.wallet = app.wallet ?? '');
    api<{ squads?: MySquad[] }>('/api/me/squads').then(
      (x) => w === this.wallet && ((this.list = x.squads ?? []), (this.read = true)),
      () => w === this.wallet && (this.read = true)
    );
  }
  /** The Squads in this person's lists, and the Squads that they hid. */
  get shown(): MySquad[] {
    return this.list.filter((s) => !s.hidden);
  }
  get hiddenOnes(): MySquad[] {
    return this.list.filter((s) => s.hidden);
  }
  /** True when this person hid a Squads or its vault. */
  isHidden(multisig: string): boolean {
    return !!this.of(multisig)?.hidden;
  }
  /** Hides a Squads from this person's lists, or shows it again. Hiding stops nothing.
   *  Mandate continues to check its rules for the other members. On failure, returns the sentence to print. */
  async hide(multisig: string, hidden = true): Promise<string> {
    const before = this.list;
    this.list = this.list.map((s) => (s.multisig === multisig ? { ...s, hidden } : s));
    try {
      await api(`/api/me/squads/${encodeURIComponent(multisig)}/hidden`, send('PUT', { hidden }));
      return '';
    } catch (e) {
      this.list = before;
      return e instanceof ApiError && e.sentence ? e.sentence : hidden ? 'The Squads was not hidden. Try again in a minute.' : 'The Squads was not shown again. Try again in a minute.';
    }
  }
  /** Adds a checked Squads to this person's list, if it is not there already. */
  keep(address: string) {
    if (!app.signedIn || this.of(address)) return;
    this.save(address, '').catch(() => {});
  }
  of(multisig: string): MySquad | undefined {
    return this.list.find((s) => s.multisig === multisig || (s.vault && s.vault === multisig));
  }
  /** Saves a Squads (its address or a vault address) with a name, or renames it. On failure, returns the sentence to print. */
  async save(address: string, name: string): Promise<string> {
    try {
      await api(`/api/me/squads/${encodeURIComponent(address)}`, send('PUT', { name: name.trim() }));
      this.load(true);
      return '';
    } catch (e) {
      return e instanceof ApiError && e.sentence ? e.sentence : 'The Squads was not saved. Try again in a minute.';
    }
  }
  /** Removes a saved Squads, never a member's Squads. On failure, returns the sentence to print. */
  async remove(multisig: string): Promise<string> {
    const before = this.list;
    this.list = this.list.filter((s) => s.multisig !== multisig);
    try {
      await api(`/api/me/squads/${encodeURIComponent(multisig)}`, send('DELETE'));
      return '';
    } catch (e) {
      this.list = before;
      return e instanceof ApiError && e.sentence ? e.sentence : 'The Squads was not removed. Try again in a minute.';
    }
  }
}

export const mine = new Mine();
