/**
 * Job words: the one map from a job kind or an AI role (the core's jobs.kind and the ledger's kinds) to the
 * user's words (component-plain-language). Money's ledger, Activity's queue and lines, and the detail pages all
 * read it, so a quick screen is a quick screen everywhere. [singular, plural], lower case; jobWord capitalises.
 * The core keeps a copy (core/internal/queue/words.go) for the sentences it composes; a test keeps the two equal.
 */
export const JOBS: Record<string, [string, string]> = {
  scout: ['quick screen', 'quick screens'],
  gate: ['safety check', 'safety checks'],
  research: ['deep dive', 'deep dives'], bundle: ['deep dive', 'deep dives'], agent: ['deep dive', 'deep dives'],
  project: ['project researcher', 'project researchers'], social: ['social media researcher', 'social media researchers'],
  narrative: ['market story researcher', 'market story researchers'], onchain: ['wallet data researcher', 'wallet data researchers'],
  contrarian: ["devil's advocate", "devil's advocates"], synthesis: ['final review', 'final reviews'],
  business: ['business researcher', 'business researchers'], fundamentals: ['fundamentals analyst', 'fundamentals analysts'],
  ownership: ['ownership researcher', 'ownership researchers'], news: ['news researcher', 'news researchers'],
  technicals: ['technicals step', 'technicals steps'], contrarian_equity: ["devil's advocate", "devil's advocates"],
  fact_pack: ['fact refresh', 'fact refreshes'],
  predicate_check: ['thesis rule check', 'thesis rule checks'], predicate: ['thesis rule check', 'thesis rule checks'],
  thesis: ['thesis check', 'thesis checks'], monitor: ['thesis check', 'thesis checks'], thesis_build: ['thesis draft', 'thesis drafts'],
  book_review: ['portfolio review', 'portfolio reviews'], improve: ['self-improvement', 'self-improvements'], other: ['other', 'other'],
  research_single: ['research session', 'research sessions'], stage: ['workflow step', 'workflow steps'],
  retro: ['closed position review', 'closed position reviews'], eval_replay: ['quality replay', 'quality replays'],
  theme_draft: ['theme draft', 'theme drafts'], theme: ['theme draft', 'theme drafts'], theme_note: ['theme note', 'theme notes'], theme_upside: ['theme upside pick', 'theme upside picks'], lead_plan: ['lead reading', 'lead readings'], asset_ask: ['asset question', 'asset questions'],
  position_note: ['position note', 'position notes'], idea_lines: ['idea line', 'idea lines'],
};
const norm = (k: string) => k.trim().toLowerCase().replace(/[\s-]+/g, '_');
/** A job kind in words, lower case: kindWord('gate', 3) is "safety checks". */
export const kindWord = (kind: string, n = 1) => {
  const k = norm(kind);
  const w = JOBS[k] ?? [k.replace(/_/g, ' '), `${k.replace(/_/g, ' ')}s`];
  return w[n === 1 ? 0 : 1];
};
/** A job kind as a label, capitalised: jobWord('scout') is "Quick screen". */
export const jobWord = (k: string | null | undefined) => {
  if (!k) return 'not known';
  const w = kindWord(k);
  return w.charAt(0).toUpperCase() + w.slice(1);
};
