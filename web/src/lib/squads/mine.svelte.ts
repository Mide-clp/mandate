// Your Squads, for the signed-in wallet (GET /api/me/squads): the Squads it saved with a name and the ones Solana lists it
// as a member of, each with its newest check-up. Saving takes the Squads' own address or a vault's; a member's Squads
// is never removed. Signed out the list is empty.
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
  /** Hidden from this person's lists (a member's Squads is hidden, never removed); the team is unchanged. */
  hidden?: boolean;
};

const noYear = (iso: string) => day(iso).replace(/ \d{4}$/, '');

/** The newest check-up in a few words: how many parts need work, and when. */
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
  /** True once the list was read (or could not be) for the wallet signed in. */
  read = $state(false);
  private wallet = '';

  /** Reads the list once per signed-in wallet; again with force. */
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
  /** The Squads shown in this person's lists, and the ones they hid. */
  get shown(): MySquad[] {
    return this.list.filter((s) => !s.hidden);
  }
  get hiddenOnes(): MySquad[] {
    return this.list.filter((s) => s.hidden);
  }
  /** True when a Squads (or its vault) is one this person hid. */
  isHidden(multisig: string): boolean {
    return !!this.of(multisig)?.hidden;
  }
  /** Hides a Squads from this person's lists, or shows it again. Hiding stops nothing: its rules keep being checked for
   *  the other members. Answers the sentence to print when it fails. */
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
  /** Adds a Squads to this person's list when they check it, unless it is there already. */
  keep(address: string) {
    if (!app.signedIn || this.of(address)) return;
    this.save(address, '').catch(() => {});
  }
  of(multisig: string): MySquad | undefined {
    return this.list.find((s) => s.multisig === multisig || (s.vault && s.vault === multisig));
  }
  /** Saves a Squads (its address or a vault's) with a name, or renames it. Answers the sentence to print when it fails. */
  async save(address: string, name: string): Promise<string> {
    try {
      await api(`/api/me/squads/${encodeURIComponent(address)}`, send('PUT', { name: name.trim() }));
      this.load(true);
      return '';
    } catch (e) {
      return e instanceof ApiError && e.sentence ? e.sentence : 'The Squads was not saved. Try again in a minute.';
    }
  }
  /** Removes a saved Squads (never a member's). Answers the sentence to print when it fails. */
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
