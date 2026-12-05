/** Shared component contracts (platform/ui, decision D23): plain data at the boundary, no console API types. */

/** A cost as a ledger reports it: an exact decimal string, or an aggregate with its basis for the audit tip. */
export type CostAggregate = { cost_usd: string | null; calls?: number; unpriced_calls?: number; price_table_versions?: string[]; scope?: string; provider?: string };
export type CostValue = string | CostAggregate;

/** One ranked sentence of a narration block, with its cost when the sentence names one. */
export type NoteRow = { seq?: number; sentence: string; cost?: CostValue | null; unread?: boolean };
/** A narration block (DeskNote): label, headline, ranked sentences, footer links, one mark and one link by line. */
export type Note = {
  label: string; headline: string; quiet: boolean; sentences: (NoteRow | string)[]; footer?: { text: string; href: string }[];
  mark?: { line: number; text: string } | null; link?: { line: number; text: string; href: string } | null;
};
