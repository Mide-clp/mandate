/**
 * Home's fixed phrase tables (empty states skill): the next-expected phrase from the closed enum, the running clause
 * and the last-decision clause. The console renders these from fields; it never composes a verb.
 */
import type { NeedsYou, NextExpected, DigestNote, MoneyHome } from '#lib/api';
import { formatUsd } from '#lib/money';
import { ageText } from '#lib/shell/freshness.svelte';

const pad = (n: number) => String(n).padStart(2, '0');
const hhmm = (iso: string) => { const d = new Date(iso); return Number.isNaN(d.getTime()) ? 'n/a' : `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`; };

export function nextPhrase(n: NextExpected | null, now: number, stoppedAt: string | null): string {
  if (!n) return stoppedAt ? `Mandate is stopped. You stopped it at ${hhmm(stoppedAt)}. Nothing is running or queued.` : 'Nothing is scheduled. Discovery runs when a feed produces an idea.';
  switch (n.kind) {
    case 'feed_check': return `Next: feed check at ${hhmm(n.at)} UTC.`;
    case 'scout_sweep': return `Next: initial screens at ${hhmm(n.at)} UTC.`;
    case 'bundle_finish': return `Next: the deep dive on ${n.subject ?? 'n/a'} finishes in about ${Math.max(1, Math.ceil((Date.parse(n.at) - now) / 60_000))} min.`;
    case 'cooldown_end': return `Next: ${n.provider ?? 'n/a'} cooldown ends at ${hhmm(n.at)} UTC.`;
    case 'budget_reset': return 'Next: daily budget resets at 00:00 UTC.';
    case 'daily_summary': return `Next: daily summary at ${hhmm(n.at)} UTC.`;
  }
}

/** The empty queue's heading and line: first use, or cleared for one load. */
export function queueEmpty(q: NeedsYou, cleared: boolean, now: number, stoppedAt: string | null): { type: 'first-use' | 'cleared'; heading: string; line: string } {
  const next = nextPhrase(q.next_expected, now, stoppedAt);
  if (cleared && q.last_decision) {
    return { type: 'cleared', heading: 'Inbox clear.', line: `${q.last_decision.sentence}, ${ageText(Math.max(0, now - Date.parse(q.last_decision.at)))}. ${next}` };
  }
  if (q.next_expected === null && stoppedAt) return { type: 'first-use', heading: 'No action items.', line: next };
  const running = q.running_bundles === 0 ? 'Nothing is running.' : `${q.running_bundles} deep dive${q.running_bundles === 1 ? '' : 's'} running.`;
  return { type: 'first-use', heading: 'No action items.', line: `${running} ${next}` };
}

/** The digest footer is fixed text (narration skill); the console keeps it when the API leaves it out. */
export const FOOTER = [{ text: 'Money', href: '/research/admin/money' }, { text: 'Research', href: '/research/admin/flow' }];
export const withFooter = (n: DigestNote): DigestNote => (n.quiet || n.footer?.length ? n : { ...n, footer: FOOTER });

/** The Spent today tile sub line (cost ledger skill states table). */
export const spentSub = (m: MoneyHome | undefined): string => {
  if (!m) return '';
  if (/^0*(\.0*)?$/.test(m.spent_today) && m.unpriced_calls_today === 0) return 'no calls yet today';
  const base = `of ${formatUsd(m.budget_today)} budget`;
  return m.unpriced_calls_today > 0 ? `${base}, + ${m.unpriced_calls_today} unpriced` : base;
};
