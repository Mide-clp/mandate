// Squads in the new look: which team a Squads address is (for a signed-in member), what a team's pages read, and how
// a rule's state and a check-up's grade print. Team data is read through /api/t/{team}/..., which the core gives to
// members only; an address with no team the visitor may read shows its check-up.
import { api, send, teamPath } from '$lib/api';
import { app } from '$lib/state/app.svelte';
import { firstCheck, hhmm, short } from '$lib/format';
import { ddt } from '$lib/desk';
import { plain } from '$lib/words';
import { bad, fmtv } from '$lib/rules/rule';
import type { St } from '$lib/kit/icons';
import type { Activity, Line, Me, Policy, Treasury } from '$lib/types';

export const FIXED = 'Mandate suggests the change; a member proposes and approves it in Squads.';

/** A change Mandate suggests when a rule of a kept team breaks: what to change, why, the exact values to enter and the
 *  steps in the Squads app. Mandate builds no transaction and signs nothing; a member proposes it in Squads. Done when
 *  Solana shows the change; dismissed by a member. GET /api/suggestions, /api/suggestions/{id}, POST …/{id}/dismiss. */
export type Suggestion = {
  id: number;
  kind: 'sell' | 'threshold';
  state: 'open' | 'done' | 'dismissed';
  state_words: string;
  title: string;
  why: { rule: string | null; rule_number: number | null; reading: string; after?: string; now?: string | null; target?: string | null; sentence: string; fact_ids?: number[] };
  values: { label: string; value: string; copy: string }[];
  steps: string[];
  squads_url: string;
  line: string;
  created_at: string;
  ended_at: string | null;
  ended_by: string | null;
};

/** name is the name a team was given; empty when it has none (the core then calls it "Squads" and its short address). */
export type TeamAt = { id: number; name: string; treasury: Treasury };
const given = (name: string | null | undefined) => (!name || /^Squads \S+(…|\.\.\.)\S+$/.test(name.trim()) ? '' : name.trim());
/** A team in a title or a link: its name, or its address once, in the one short form. */
export const teamTitle = (t: TeamAt) => t.name || short(t.treasury.multisig);
/** A sentence of the core's as the pages say it. */
export const say = (s: string | null | undefined, lines: Pick<Line, 'number' | 'metric'>[] = []) => plain(s, lines);

let key = '';
let mine: Promise<TeamAt[]> = Promise.resolve([]);
/** The teams of the signed-in wallet, each with its Squads as Mandate last read it. */
export function myTeams(): Promise<TeamAt[]> {
  const teams = app.signedIn ? (app.me?.teams ?? []) : [];
  const k = `${app.wallet ?? ''}:${teams.map((t) => t.id).join(',')}`;
  if (k !== key) {
    key = k;
    mine = Promise.all(teams.map((t) => api<Treasury>(teamPath(t.id, 'treasury')).then((tr) => ({ id: t.id, name: given(t.name), treasury: tr }), () => null))).then((xs) => xs.filter((x): x is TeamAt => !!x));
  }
  return mine;
}
/** The team behind a Squads address (or its treasury's address), when the signed-in wallet is a member of it. */
export async function teamAt(address: string): Promise<TeamAt | null> {
  return (await myTeams()).find((t) => t.treasury.multisig === address || t.treasury.vault === address) ?? null;
}
export const forgetTeams = () => (key = '\u0000');

export type Part = { part: string; label: string; help: string; paused: boolean; by: string | null; at: string | null; by_service: boolean };
export type Controls = {
  killed: boolean;
  killed_at: string | null;
  killed_by: string | null;
  killed_by_service: boolean;
  parts: Part[];
  limits: { max_proposal_usd: number; max_proposals_per_day: number; expiry_hours: number };
};
export type Metric = { metric: string; label: string; unit: string; default_op: Line['op']; default_threshold: number; help: string };

export const getPolicy = (team: number, range = '') => api<Policy>(teamPath(team, range ? `policy?range=${range}` : 'policy'));
export const getSuggestions = (team: number) => api<Suggestion[]>(teamPath(team, 'suggestions')).then((x) => x ?? []);
export const getSuggestion = (team: number, id: number | string) => api<Suggestion>(teamPath(team, `suggestions/${id}`));
export const dismissSuggestion = (team: number, id: number) => api<Suggestion>(teamPath(team, `suggestions/${id}/dismiss`), send('POST', {}));
export const getTeamActivity = (team: number) => api<Activity[]>(teamPath(team, 'activity?limit=60')).then((x) => x ?? []);
export const getControls = (team: number) => api<Controls>(teamPath(team, 'controls'));
export const getTeamMe = (team: number) => api<Me>(teamPath(team, 'me'));
export const canWrite = (me: Me | null) => !!me?.access && me.access !== 'viewer';

/** A rule as PUT /api/policy takes it. */
export const lineBody = (l: Line, threshold = l.threshold) => ({
  line_id: l.line_id, metric: l.metric, op: l.op, threshold, unit: l.unit, severity: l.severity, consecutive_checks: l.consecutive_checks, min_hours: l.min_hours ?? 0, params: l.params ?? {}
});
export type LineBody = ReturnType<typeof lineBody>;
export const savePolicy = (team: number, p: Policy, lines: LineBody[]) =>
  api(teamPath(team, 'policy'), send('PUT', { monthly_burn_usd: p.monthly_burn_usd ?? null, stable_mints: p.stable_mints ?? [], lines }));
export const previewLine = (team: number, body: LineBody) =>
  api<{ ok: boolean; reading?: { display: string | null; would_breach: boolean } }>(teamPath(team, 'policy/preview'), send('POST', body)).then((r) => r.reading ?? null);

/** The suggestions still open, newest first. */
export const openSuggestions = (ss: Suggestion[]) => ss.filter((s) => s.state === 'open');

// ---- how a rule prints ----
export const lineSt = (l: Line): St => (l.state === 'breached' ? 'broken' : l.state === 'tripping' ? 'out' : l.state === 'holding' ? 'holds' : 'unknown');
export const LINE_WORD: Record<string, string> = { broken: 'Broken', out: 'Outside its limit', holds: 'Within limit', unknown: 'Could not check' };
export const lineNow = (l: Line) => l.reading?.display || fmtv(l, l.reading?.value) || '';
export function lineSub(l: Line): string {
  const s = lineSt(l), n = l.trip_count;
  if (s === 'broken') return `${n} ${n === 1 ? 'check' : 'checks'} in a row${l.since ? `, since ${hhmm(l.since)} UTC` : ''}`;
  if (s === 'out') return `${n} of ${l.consecutive_checks} checks in a row`;
  if (s === 'unknown') return plain(l.reading?.reason) || firstCheck(app.mode?.check_minutes);
  return '';
}
export const lineText = (l: Line, lines: Line[]) => plain(l.sentence, lines).replace(/\.$/, '');
/** One box of the 24-hour strip: within, outside, the breaking run, or not read. */
export function hours(l: Line): ('' | 'o' | 'b' | 'u')[] {
  const s = (l.series ?? []).slice(-24);
  const out = s.map((v) => (v == null ? 'u' : bad(l, v) ? 'o' : '')) as ('' | 'o' | 'b' | 'u')[];
  if (l.state === 'breached') {
    let i = out.length;
    while (i > 0 && out[i - 1] === 'o') i--;
    for (let j = i + l.consecutive_checks - 1; j < out.length; j++) out[j] = 'b';
  }
  return out;
}

/** A rule Mandate can check, as a sentence with its limit, like the kept rules. */
export function metricSentence(m: Metric): string {
  const l = { unit: m.unit }, v = m.default_threshold, lim = fmtv(l, Math.abs(v), false, 'limit');
  switch (m.metric) {
    case 'top10_holder_share': return `The ten largest holders own at most ${lim} of any token`;
    case 'stable_peg_gap': return `Every stablecoin is within ${lim} of $1`;
    case 'price_change_30d': return `No token has fallen more than ${lim} in 30 days`;
    case 'largest_position_share': return `No single token is more than ${lim} of the treasury`;
    case 'stable_share': return `At least ${lim} of the treasury is in stablecoins`;
    case 'runway_months': return `Stablecoins cover at least ${lim} of spending`;
    case 'days_to_exit': return `Every token can be sold within ${lim} without pushing its price down`;
    case 'authority_live': return 'No token you hold can be created or frozen by someone else';
  }
  const how = m.default_op === 'eq' ? 'exactly' : m.default_op === 'lte' || m.default_op === 'lt' ? 'at most' : 'at least';
  return `${m.label} is ${how} ${fmtv(l, v, false, 'limit')}`;
}

// ---- how a check-up's grade prints ----
export const gradeSt = (g: string): St => (g === 'good' ? 'holds' : g === 'work' ? 'broken' : 'unknown');

/** What happened in a team: the word and the mark of each kind of line. */
export function actMark(a: Activity): [St, string] {
  const s = a.sentence;
  if (a.kind === 'line_breached') return ['broken', 'A rule broke'];
  if (a.kind === 'line_tripped') return ['out', 'Outside its limit'];
  if (a.kind === 'line_recovered') return ['holds', 'Within limit again'];
  if (a.kind === 'check_done') return ['holds', 'Checked'];
  if (a.kind === 'proposal') return /not filed|not proposed|expired|rejected|cancelled/i.test(s) ? ['unknown', 'Fix'] : /approved|signed|executed|carried out/i.test(s) ? ['holds', /signed|approved/i.test(s) && !/carried out|executed/i.test(s) ? 'Signed' : 'Fix carried out'] : ['unknown', 'Fix proposed'];
  if (a.kind === 'policy_saved') return ['holds', 'Rules changed'];
  if (a.kind === 'switch_set') return ['unknown', 'Switch changed'];
  if (a.kind === 'team_registered') return ['holds', 'Started'];
  if (a.kind === 'live_move') return ['out', 'Price moved'];
  return ['unknown', 'Mandate'];
}
export const when = (iso: string | null | undefined) => ddt(iso).replace(/ UTC$/, '');

// ---- the check-up of an address, kept for this tab so a reload follows the same one ----
const ck = (a: string) => `m-checkup-at:${a}`;
export function keptCheckup(address: string): string | null {
  try {
    return sessionStorage.getItem(ck(address));
  } catch {
    return null;
  }
}
export function keepCheckup(address: string, id: string | null) {
  try {
    if (id) sessionStorage.setItem(ck(address), id);
    else sessionStorage.removeItem(ck(address));
  } catch {
    /* private mode */
  }
}
