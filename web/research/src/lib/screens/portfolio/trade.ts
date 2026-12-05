/**
 * One locked thesis per trade, broken means exit (core/internal/portfolio/locks.go, migration 0043; operator, 15 Oct
 * 2026: "prompt me to close, don't close yourself"). A paper position locks the asset's thesis when it opens; the
 * nightly check reads the locked conditions; a fatal one failing on two checks in a row breaks the trade and the
 * console prompts the close, which the operator chooses and confirms in the book's own close flow. Every sentence
 * comes from the core; the console formats dates only. Kept beside the screen so parallel branches never edit #lib/api.
 */
import { api } from '#lib/api';

export type LockState = 'broken' | 'failing' | 'tripping' | 'holding' | 'unchecked';
/**
 * What a condition compared (core/internal/figures; operator, 18 Oct 2026: "for when thesis breaks, we don't see the
 * data compared"): the numbers, and the same as words the screen shows as they come. A soft condition carries the
 * judge's verdict and reason instead of figures.
 */
export type ReadingWords = {
  /** "Measures: total value locked" */
  measures: string;
  /** "breaks below $400.0M" */
  rule: string;
  /** "$347.5M on 16 Oct 22:11"; "" before the first reading */
  latest: string;
  /** "$349.7M at lock" ("when written" on a thesis version) */
  at_lock: string;
  /** "13.1% below the floor" */
  gap: string;
  /** "2 of 2 checks below" */
  streak: string;
  /** The whole of it in one sentence. */
  line: string;
};
export type Reading = {
  kind: 'hard' | 'soft'; metric_label: string; op_words: string; threshold: number | null; unit: string; last_value: number | null;
  last_checked_at: string | null; value_at_lock: number | null; gap_pct: number | null; streak: number; needed: number; baseline?: number | null;
  verdict?: string; reason?: string; words: ReadingWords;
};
export type LockPredicate = {
  predicate_id: string; kind: 'hard' | 'soft'; severity: 'fatal' | 'structural' | 'watch'; claim: string; breach_means: string;
  state: 'holding' | 'tripping' | 'broken' | 'unevaluable' | 'faulty'; trip_count: number; required: number; first_trip_at: string | null;
  last_checked_at: string | null; last_value: string | null; last_reason?: string; broken_at: string | null; metric: string; op: string;
  threshold: number | null; unit: string; state_line: string; source_thesis_id: string | null;
  /** "Revenue floor" */
  name?: string;
  reading?: Reading;
  /** Why a faulty condition (state faulty, migration 0046) could never have been a fair test; it is never counted. */
  faulty_reason?: string; faulty_at?: string | null;
};
export type TradeLock = {
  id: string; portfolio_id: string; subject_id: string; thesis_id: string; thesis_version: number; thesis_scope: 'book' | 'research';
  stance: string; headline: string; locked_at: string;
  lock_reason: 'opened' | 'backfill' | 'tightened' | 'relocked' | 'by_you'; relock_reason: string | null;
  released_at: string | null; release_reason: string | null; exit_dismissed_at: string | null; exit_dismiss_reason: string | null;
  state: LockState; word: string;
  /** "Trade thesis, locked 14 Oct" */
  label: string;
  conditions: LockPredicate[]; broken: LockPredicate[];
  /** The exit prompt is open: broken, and not dismissed since it broke. */
  exit_prompt: boolean;
  /** The faulty conditions: shown with their reason and figures, never counted; each may be dropped from the lock. */
  faulty?: LockPredicate[];
};
export type Comparison = { verdict: 'stricter' | 'looser' | 'same'; added: string[]; tightened: string[]; dropped: string[]; loosened: string[] };
export type LockProposal = {
  thesis_id: string; version: number; status: string; scope: 'book' | 'research'; stance: string; headline: string; created_at: string;
  compare: Comparison; label: string; can_accept: boolean;
};
export type ThesisRef = { thesis_id: string; version: number; scope: 'book' | 'research'; stance: string; headline: string; created_at: string; status: string };
export type TradeThesisView = {
  subject_id: string; ticker: string; open: boolean; lock: TradeLock | null; none?: string; can_lock: ThesisRef | null;
  proposal: LockProposal | null; research: ThesisRef | null; history: TradeLock[]; close: { qty: number; price: number | null } | null;
};
/** The add confirm's warning: the thesis the trade would lock says avoid, or there is none to lock. Never a block. */
export type EntryWarning = { kind: 'avoid' | 'no_thesis'; text: string; thesis_id?: string; version?: number; stance?: string; headline?: string; scope?: string };

/** The close flow's prefill for the book's change form (ChangeForm.prefill): it fills the form and opens the confirm. */
export type ChangePreset = { act: 'buy' | 'sell' | 'total'; amount: string; at: string };

const seg = (s: string) => encodeURIComponent(s);

export const getTradeThesis = (pid: string, subject: string) =>
  api.get<TradeThesisView>(`/api/portfolio/positions/${seg(subject)}/trade-thesis?portfolioId=${seg(pid)}`);
export const postLockNow = (pid: string, subject: string, thesisId: string) =>
  api.post<{ lock_id: string }>(`/api/portfolio/positions/${seg(subject)}/lock`, { portfolio_id: pid, thesis_id: thesisId });
export const postTighten = (lockId: string, thesisId: string) =>
  api.post<{ lock_id: string }>(`/api/portfolio/trade-theses/${seg(lockId)}/tighten`, { thesis_id: thesisId });
export const postRelock = (lockId: string, thesisId: string, reason: string) =>
  api.post<{ lock_id: string }>(`/api/portfolio/trade-theses/${seg(lockId)}/relock`, { thesis_id: thesisId, reason });
export const postDismissExit = (lockId: string, reason: string) =>
  api.post<{ lock_id: string; dismissed: boolean }>(`/api/portfolio/trade-theses/${seg(lockId)}/dismiss-exit`, { reason });
/** Drop a faulty condition: the trade re-locks on the same thesis without it, the fault (and the note) kept as the reason. */
export const postDropCondition = (lockId: string, predicateId: string, note = '') =>
  api.post<{ lock_id: string; dropped: string }>(`/api/portfolio/trade-theses/${seg(lockId)}/drop-condition`, note ? { predicate_id: predicateId, note } : { predicate_id: predicateId });
/** subject: an id or a ticker; assetType for a ticker the mandate has never seen. */
export const getEntryCheck = (pid: string, subject: string, assetType?: string) =>
  api.get<{ warning: EntryWarning | null }>(`/api/portfolio/entry-check?portfolioId=${seg(pid)}&subject=${seg(subject)}${assetType ? `&asset_type=${seg(assetType)}` : ''}`);

/** "14 Oct" */
export const lockDay = (iso: string | null | undefined) => {
  if (!iso) return '';
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' });
};

/** A stored reading as people say it: "1.75", "536.7M", "4.2%". */
export function valueWord(v: string | null | undefined, unit = ''): string {
  if (v === null || v === undefined || v === '') return '';
  const f = Number(v);
  let out = v;
  if (Number.isFinite(f)) {
    const a = Math.abs(f);
    out = a >= 1e9 ? `${(f / 1e9).toFixed(2)}B` : a >= 1e6 ? `${(f / 1e6).toFixed(1)}M` : a >= 1000 ? f.toFixed(0) : a >= 1 ? String(Number(f.toFixed(2))) : String(Number(f.toPrecision(3)));
  }
  if (unit === 'usd') return `$${out}`;
  if (unit === 'percent' || unit === 'pct') return `${out}%`;
  return out;
}

/** The lock in one line under its label: version, scope, rating and how its conditions stand. */
export function lockSummary(l: TradeLock): string {
  const n = l.conditions.length;
  const scope = l.thesis_scope === 'book' ? "the book's" : 'the research';
  const counts = { holding: 0, tripping: 0, broken: 0, unevaluable: 0, faulty: 0 };
  for (const c of l.conditions) counts[c.state]++;
  let how: string;
  if (l.state === 'broken') how = `broken by ${l.broken.length === 1 ? 'a fatal condition' : `${l.broken.length} fatal conditions`}`;
  else if (l.state === 'unchecked') how = 'not checked yet';
  else if (counts.broken || counts.tripping) how = [counts.broken ? `${counts.broken} broken` : '', counts.tripping ? `${counts.tripping} at risk` : ''].filter(Boolean).join(', ');
  else if (counts.holding === 0 && counts.unevaluable === 0 && counts.faulty) how = 'none counted';
  else how = counts.unevaluable ? `${counts.holding} intact, ${counts.unevaluable} cannot be checked` : 'all intact';
  if (counts.faulty) how += `, ${counts.faulty} faulty, not counted`;
  return `v${l.thesis_version}, ${scope} ${l.stance || 'thesis'} · ${n} condition${n === 1 ? '' : 's'}, ${how}`;
}

/** The chip tone for a lock state. */
export const LOCK_TONE: Record<LockState, 'ok' | 'warn' | 'danger' | 'neutral'> = { broken: 'danger', failing: 'warn', tripping: 'warn', holding: 'ok', unchecked: 'neutral' };
