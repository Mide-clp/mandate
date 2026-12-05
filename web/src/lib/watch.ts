// S16 "Check this every hour" (/watch/{address}): the core's three routes. Mandate reads Solana and never changes
// anything on it; the team adds the agent's key in Squads themselves. No private key is asked for or handled here.
import { api, send, teamPath } from '$lib/api';

export type RuleState = 'holds' | 'out' | 'unknown' | 'not_checked';
export type WatchRule = {
  id: string;
  metric: string;
  op: string;
  unit: string;
  name: string;
  before: string;
  after: string;
  limit: number;
  input: { value: number; min: number; max: number; step: number; suffix: string; scale: number; editable: boolean };
  now: number | null;
  now_words: string;
  state: RuleState;
  why?: string;
  on: boolean;
};
export type WatchTeam = { id: number; name: string; demo: boolean; has_rules?: boolean; agent?: string | null };
export type Watch = {
  kind: 'squads' | 'wallet' | 'none' | 'unknown';
  short: string;
  address?: string;
  signed_in?: boolean;
  wallet_short?: string;
  member: boolean | null;
  members?: number;
  /** members who can approve (Voter); the agent's key is never counted */
  signers?: number;
  threshold?: number;
  team: WatchTeam | null;
  checkup: { as_of_words: string; sample: boolean } | null;
  rules: WatchRule[];
  monthly_spend?: string;
  fixed: string;
};
export type Watched = {
  team: { id: number; name: string };
  agent: { address: string | null };
  rules: number;
  outside: { name: string; now: string; limit: string }[];
  fixed: string;
};
export type AgentKey = {
  address: string | null;
  member?: boolean;
  perms: string[];
  can_also: string[];
  state: 'waiting' | 'added' | 'toomuch' | 'nokey';
  at?: string;
};

/** Where the check-up came from: the maker's own id, or a share token. */
export type From = { checkup?: string | null; share?: string | null };
const qs = (f: From) => {
  const p = new URLSearchParams();
  if (f.checkup) p.set('checkup', f.checkup);
  if (f.share) p.set('share', f.share);
  const s = p.toString();
  return s ? '?' + s : '';
};

export const getWatch = (address: string, f: From) => api<Watch>(`/api/watch/${encodeURIComponent(address)}${qs(f)}`);
export const saveWatch = (address: string, f: From, rules: { id: string; limit: number }[]) =>
  api<Watched>('/api/watch', send('POST', { address, checkup: f.checkup ?? '', share: f.share ?? '', rules }));
export const getAgentKey = (team: number | string) => api<AgentKey>(teamPath(team, 'agent-key'));

/** Whether a rule is inside its limit at the number given, in the core's unit. */
export function stateAt(r: WatchRule, limit: number): RuleState {
  if (r.now == null) return r.state;
  const n = r.now, e = 1e-9;
  const ok = r.op === 'lte' ? n <= limit + e : r.op === 'lt' ? n < limit : r.op === 'gte' ? n >= limit - e : r.op === 'gt' ? n > limit : Math.abs(n - limit) < e;
  return ok ? 'holds' : 'out';
}

/** The words and pill kind of each state (HANDOFF 5 Dec: Within limit, was Holds). */
export const STATE_WORDS: Record<RuleState, [string, '' | 'warn' | 'ok' | 'ink']> = {
  holds: ['Within limit', 'ok'],
  out: ['Outside its limit', ''],
  unknown: ['Could not check', 'warn'],
  not_checked: ['Not checked yet', 'ink']
};

/** The summary of step 4, kept for this tab only so a reload still shows it. */
export function keepWatched(w: Watched) {
  try {
    sessionStorage.setItem(`m-watched-${w.team.id}`, JSON.stringify(w));
  } catch {
    /* private mode */
  }
}
export function watched(team: number | string): Watched | null {
  try {
    const v = sessionStorage.getItem(`m-watched-${team}`);
    return v ? (JSON.parse(v) as Watched) : null;
  } catch {
    return null;
  }
}
