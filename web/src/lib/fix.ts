// The fix, as every screen describes it: the approved design shows a swap ("Sell 3,790,000 ORBT for at least
// 153,960 USDC"); a transfer to the trading account is the fallback when no swap route fits. Built from the chosen
// plan and, once there is one, the proposal. Fields the API does not give yet are in docs/design/API-GAPS.md
// (the minimum received and the price check of a filed swap): until then the amount received reads "about".
import type { PlanFull, Proposal, ProposalDetail } from '$lib/types';
import { tokens } from '$lib/format';

export type Fix = {
  sentence: string | null; // the API's own sentence for the fix, when the proposal carries one
  kind: 'swap' | 'transfer';
  sell: string;
  sellAmount: number;
  sellUsd: number | null;
  buy: string;
  out: number | null;
  minOut: number | null;
  readingAfter: number | null;
  restores: boolean;
  step: number;
  steps: number;
  status: string | null; // the proposal's status, null when there is none yet
  approvals: number;
  threshold: number;
  expires: string | null;
  filedAt: string | null;
  notFiled: string | null;
};

export function fixOf(plan: PlanFull | null | undefined, prop: (Proposal | ProposalDetail) | null | undefined): Fix | null {
  const p = plan ?? (prop && 'plan' in prop ? prop.plan : null);
  if (!p) return null;
  // what was filed decides the kind: the filing station of cut 1 files a transfer
  const filedTransfer = !!prop && /^Move /.test(prop.title ?? '') && prop.status !== 'not_filed';
  const api = prop && 'fix' in prop ? prop.fix : null;
  const kind = api ? api.kind : filedTransfer || p.kind === 'transfer' ? 'transfer' : 'swap';
  return {
    sentence: api?.sentence ?? null,
    kind,
    sell: p.sell_symbol,
    sellAmount: p.sell_amount,
    sellUsd: p.sell_usd ?? null,
    buy: p.buy_symbol,
    out: api?.expected_out ?? p.expected_out ?? null,
    minOut: prop && 'fix' in prop && prop.fix ? prop.fix.min_received : null,
    readingAfter: p.reading_after ?? null,
    restores: !!p.restores_line,
    step: p.step ?? 1,
    steps: p.steps ?? 1,
    status: prop?.status ?? null,
    approvals: prop?.approvals ?? 0,
    threshold: prop?.threshold ?? 0,
    expires: prop?.expires_at ?? null,
    filedAt: prop && 'events' in prop ? (prop.events.find((e) => e.kind === 'filed')?.at ?? null) : null,
    notFiled: prop && 'not_filed_reason' in prop ? prop.not_filed_reason : prop?.status === 'not_filed' ? prop.sentence.replace(/^Not filed\.\s*/, '') : null
  };
}

/** "Sell 138,119 JUP" */
export const sends = (f: Fix) => (f.kind === 'swap' ? `Sell ${tokens(f.sellAmount)} ${f.sell}` : `Move ${tokens(f.sellAmount)} ${f.sell}`);
/** "for at least 30,752 USDC", or "for about" until the minimum is known; a transfer goes to the trading account. */
export const gets = (f: Fix) => (f.kind === 'swap' ? (f.minOut != null ? `for at least ${tokens(f.minOut)} ${f.buy}` : f.out != null ? `for about ${tokens(f.out)} ${f.buy}` : `for ${f.buy}`) : 'to the trading account, to be sold there');
export const isOpen = (f: Fix) => f.status === 'filed' || f.status === 'approved' || f.status === 'drafted';
