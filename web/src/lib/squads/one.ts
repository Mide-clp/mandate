// One Squads as anyone reads it from Solana: its members and settings, its vaults, a vault's transactions, and the
// proposals in it. GET /api/squads/{address}/members, /vaults, /activity and /proposals/solana (public, read-only; a
// vault's address answers for its Squads). The members read is kept for a short while, so the bar and the page that
// both need it ask once.
import { api } from '$lib/api';

export type Member = {
  address: string;
  permissions: ('initiate' | 'vote' | 'execute')[];
  permission_words: string;
  agent: boolean;
  agent_words: string;
  agent_extra: boolean;
  last_signed_at: string | null;
  last_signed_words: string;
  you: boolean;
};
export type Members = {
  multisig: string;
  vault: string;
  name: string;
  kept: boolean;
  team_id: number | null;
  threshold: number;
  voters: number;
  members_count: number;
  time_lock_seconds: number;
  time_lock_words: string;
  settings_words: string;
  sentence: string;
  members: Member[];
  agent: string | null;
  you_member: boolean;
  signed_in: boolean;
  read_at: string;
  read_words: string;
  history_words: string;
};
export type VaultCoin = { mint: string; symbol: string; name: string; amount: number | null; value_usd: number | null };
export type Vault = {
  index: number;
  name: string;
  address: string;
  total_usd: number | null;
  share: number | null;
  coins: VaultCoin[];
  more: number;
  state: 'ok' | 'unavailable' | 'limit' | 'failed';
  sentence: string;
  read_at: string | null;
};
export type Vaults = { multisig: string; total_usd: number | null; sentence: string; read_at: string | null; vaults: Vault[] };
export type ActKind = 'in' | 'out' | 'swap' | 'other';
export type ActItem = {
  signature: string;
  at: string;
  kind: ActKind;
  words: string;
  moves: { mint: string; symbol: string; amount: number }[];
  proposal: { index: number; proposed_by: string | null; proposed_by_mandate: boolean; signed_by: string[]; carried_out_by: string; words: string } | null;
  failed: boolean;
  explorer: string;
};
export type ActPage = {
  multisig: string;
  vault: string;
  vault_index: number;
  vaults: { index: number; name: string; address: string }[];
  since: string;
  items: ActItem[];
  counts: Record<ActKind, number>;
  sentence: string;
  next: string | null;
  read_back_to: string | null;
  complete: boolean;
  read_at: string;
  missed_words?: string;
};
export type ChainStatus = 'draft' | 'waiting' | 'approved' | 'executed' | 'rejected' | 'cancelled' | 'stale';
export type ChainProposal = {
  index: number;
  kind: 'vault' | 'config' | 'batch' | 'other';
  status: ChainStatus;
  status_words: string;
  status_at: string | null;
  creator: string | null;
  by_mandate: boolean;
  approved: string[];
  rejected: string[];
  cancelled: string[];
  have: number;
  needed: number;
  signatures_words: string;
  vault_index: number | null;
  squads_url: string;
  number: number | null;
  what: string;
};
export type ChainProposals = {
  multisig: string;
  threshold: number;
  agent: string | null;
  read_at: string;
  sentence: string;
  note: string;
  closed_note: string;
  mandate: number;
  all: number;
  counts: Record<'waiting' | 'approved' | 'executed' | 'rejected' | 'cancelled', number>;
  squads_url: string;
  proposals: ChainProposal[];
};

const enc = encodeURIComponent;
const kept = new Map<string, { at: number; p: Promise<Members> }>();
/** The members of a Squads, asked again after 30 seconds or when the signed-in wallet changes (`who`). */
export function getMembers(address: string, who = ''): Promise<Members> {
  const k = `${address}:${who}`;
  const x = kept.get(k);
  if (x && Date.now() - x.at < 30_000) return x.p;
  const p = api<Members>(`/api/squads/${enc(address)}/members`);
  kept.set(k, { at: Date.now(), p });
  p.catch(() => kept.delete(k));
  return p;
}
export const getVaults = (address: string) => api<Vaults>(`/api/squads/${enc(address)}/vaults`);
export const getActivity = (address: string, vault = 0, before = '') =>
  api<ActPage>(`/api/squads/${enc(address)}/activity?vault=${vault}${before ? `&before=${enc(before)}` : ''}`);
export const getChainProposals = (address: string) => api<ChainProposals>(`/api/squads/${enc(address)}/proposals/solana`);

export const MEMBER_ONLY = 'Sign in with a member wallet to keep rules';
