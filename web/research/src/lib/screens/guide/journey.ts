/**
 * The journey of one coin, for the Guide's "How it works" story (Journey.svelte). The order and the facts are the
 * mandate's own: the core's feeds and safety checks (core/internal/feeds, core/internal/gate), the Scout and
 * the deep dive in the worker (worker/worker/scout.py, pipeline.py), sign-off (core/internal/signoff), scoring in code (core/internal/scoring), the
 * Waiting on you queue, and the paper portfolio. `at` places the step in the Guide's workshop (kit/world.ts): the camera
 * that frames it, where the coin stands, the station it belongs to, and the stretch of the film's timeline its station
 * plays once when you read the step (`act`, seconds), so the story and the film show the same machine doing the same
 * thing. Figures that Settings own (schedules, the deep dive cap, what a deep dive usually costs) are {tokens}
 * filled from the live mandate (live.svelte.ts), never typed here. `kill` marks the steps that Stop everything pauses
 * (core/internal/api/kill.go, scheduler/discovery.go, worker/worker/main.py); the data sources keep listing coins.
 */
import type { CamId, Stop, StationId } from './kit/world';

export type Stage = {
  id: string; short: string; kicker: string; name: string; line: string; detail: string;
  at: { cam: CamId; stop: Stop; station: StationId; act: [number, number] };
  cost: { tone: 'free' | 'paid'; label: string; short: string };
  kill: boolean; you: boolean; where?: { label: string; href: string }; words: { slug: string; label: string }[];
};

export const stages: Stage[] = [
  {
    id: 'found', short: 'Found', kicker: 'A coin is listed', name: 'Found', at: { cam: 'dock', stop: 'landed', station: 'dock', act: [2.0, 4.8] },
    line: 'We read sites that list new coins, {feeds}.',
    detail: 'Its data sources include DexScreener, CoinGecko, GeckoTerminal, DefiLlama and new listings on large exchanges. Each new coin they list becomes an idea with its labels, such as Meme, DeFi or AI, and a Found line that says why it was listed. Nothing has been judged yet.',
    cost: { tone: 'free', label: 'Free: public data', short: 'free' }, kill: false, you: false,
    where: { label: 'Find new', href: '/research/admin/stages/find' },
    words: [{ slug: 'idea', label: 'idea' }, { slug: 'data-source', label: 'data source' }, { slug: 'labels', label: 'labels' }, { slug: 'sourcing', label: 'sourcing' }],
  },
  {
    id: 'safety', short: 'Safety check', kicker: 'Automatic tests', name: 'Safety check', at: { cam: 'arch', stop: 'arch', station: 'check', act: [11.2, 13.4] },
    line: 'Sixteen automatic tests weed out coins that are too new, too thin or too easy to rig.',
    detail: 'Some must pass, such as enough liquidity and a pool that is old enough; of the advisory ones, most must pass. The thresholds live in Settings. A coin that fails is screened out before any AI sees it.',
    cost: { tone: 'free', label: 'Free: run in code', short: 'free' }, kill: true, you: false,
    where: { label: 'Safety check', href: '/research/admin/stages/screen' },
    words: [{ slug: 'safety-checks', label: 'safety checks' }, { slug: 'liquidity', label: 'liquidity' }, { slug: 'lp-locked', label: 'LP locked' }],
  },
  {
    id: 'scout', short: 'Initial screen', kicker: 'A cheap first look', name: 'Initial screen', at: { cam: 'lens', stop: 'lens', station: 'check', act: [17.6, 20.8] },
    line: 'One low cost AI takes a quick look, rates the idea and writes a one line screening note on why it could matter.',
    detail: 'It rates from 0 to 3. An idea rated high (2 or 3) goes on to Research approvals, 1 is kept for later and 0 is screened out. The initial screen may also correct the idea\'s labels.',
    cost: { tone: 'paid', label: 'Costs a little AI credit', short: 'a few cents' }, kill: true, you: false,
    where: { label: 'Initial screen', href: '/research/admin/stages/scout' },
    words: [{ slug: 'initial-screen', label: 'initial screen' }, { slug: 'screening-note', label: 'screening note' }],
  },
  {
    id: 'signoff', short: 'Approvals', kicker: 'Your yes or no', name: 'Research approvals', at: { cam: 'signoff', stop: 'signoff', station: 'hub', act: [22.3, 23.0] },
    line: 'An idea its initial screen rates high waits for your approval before its deep dive, the part that costs.',
    detail: 'Research this queues it first in line. Pass keeps it listed with the date and your name, and Send back undoes that. Research you start yourself, from a list or an asset page, never waits here. A deep dive has usually cost {typical} lately.',
    cost: { tone: 'free', label: 'Free: nothing is spent until you say yes', short: 'free' }, kill: false, you: true,
    where: { label: 'Research approvals', href: '/research/signoff' },
    words: [{ slug: 'research-approvals', label: 'Research approvals' }, { slug: 'research-this', label: 'Research this' }, { slug: 'pass', label: 'Pass' }, { slug: 'send-back', label: 'Send back' }],
  },
  {
    id: 'deep', short: 'Deep research', kicker: 'Several AI analysts', name: 'Deep research', at: { cam: 'hub', stop: 'table', station: 'hub', act: [25.0, 29.2] },
    line: 'Four AI analysts dig in at once, a devil\'s advocate attacks their claims, and a final review weighs it all.',
    detail: 'For a coin the analysts cover the project, the wallet data on the blockchain, social media and the market story; a stock gets four of its own, reading its SEC filings. Every claim needs a source. A deep dive usually costs {typical} and may spend at most {cap}, the cap you set in Settings.',
    cost: { tone: 'paid', label: 'The main cost: usually {typical}, at most {cap} each', short: 'cents' }, kill: true, you: false,
    where: { label: 'Deep research', href: '/research/admin/stages/research' },
    words: [{ slug: 'deep-dive', label: 'deep dive' }, { slug: 'analysts', label: 'analysts' }, { slug: 'devils-advocate', label: 'devil\'s advocate' }, { slug: 'final-review', label: 'final review' }],
  },
  {
    id: 'rating', short: 'Verdict', kicker: 'The report', name: 'Report and score', at: { cam: 'rating', stop: 'lectern', station: 'rating', act: [37.9, 43.4] },
    line: 'The final review writes a report: what it found, the bear case, a rating and a relative rating against a benchmark.',
    detail: 'We then score the evidence in code, out of 100. Evidence strength says how much solid evidence there is, not whether to buy. The report also gives its confidence that the call comes true.',
    cost: { tone: 'free', label: 'Free: scored in code', short: 'free' }, kill: false, you: false,
    where: { label: 'Verdict', href: '/research/admin/stages/verdict' },
    words: [{ slug: 'evidence-strength', label: 'evidence strength' }, { slug: 'confidence', label: 'confidence' }, { slug: 'relative-rating', label: 'relative rating' }],
  },
  {
    id: 'you', short: 'Action items', kicker: 'Your turn', name: 'Action items', at: { cam: 'office', stop: 'desk', station: 'office', act: [47.8, 48.9] },
    line: 'Every finished report waits for you to decide: add it to the watchlist or reject it, on Home or on the Verdict page.',
    detail: 'The desk never decides this for you. Home also offers Not now, each row prints what its buttons do, and Undo takes a choice back for a few seconds.',
    cost: { tone: 'free', label: 'Free', short: 'free' }, kill: false, you: true,
    where: { label: 'Home', href: '/research' },
    words: [{ slug: 'action-items', label: 'action items' }, { slug: 'add-to-watchlist', label: 'Add to watchlist' }, { slug: 'reject', label: 'Reject' }, { slug: 'not-now', label: 'Not now' }],
  },
  {
    id: 'watch', short: 'Watchlist', kicker: 'Kept in view', name: 'Watchlist', at: { cam: 'watch', stop: 'pinned', station: 'watch', act: [58.4, 60.4] },
    line: 'A coin on the watchlist keeps its report, and gets a thesis: the case, and its invalidation.',
    detail: 'The thesis is written after a report on anything you watch or hold. Each night we gather fresh facts {facts} and checks every condition {monitor}. A condition only counts as broken after failing on several separate days; each one states its own number.',
    cost: { tone: 'paid', label: 'Small nightly AI checks', short: 'cents a night' }, kill: true, you: false,
    where: { label: 'Portfolio jobs', href: '/research/admin/stages/portfolio' },
    words: [{ slug: 'on-the-watchlist', label: 'on the watchlist' }, { slug: 'data-snapshot', label: 'data snapshot' }, { slug: 'thesis-check', label: 'thesis check' }],
  },
  {
    id: 'book', short: 'Portfolio', kicker: 'Practice money', name: 'Paper portfolio', at: { cam: 'book', stop: 'pinned', station: 'watch', act: [62.0, 64.3] },
    line: 'Coins you mark ready to buy can be held on paper: practice trades where no real money moves.',
    detail: 'Each position keeps a log of buys and sells, your reasons for holding it, its invalidation, and a plan for selling in steps. Prices refresh {price}.',
    cost: { tone: 'free', label: 'Free: no AI, no real money', short: 'free' }, kill: false, you: true,
    where: { label: 'Portfolio', href: '/research/admin/portfolio' },
    words: [{ slug: 'paper-trading', label: 'paper trading' }, { slug: 'on-paper', label: 'on paper' }, { slug: 'banked', label: 'banked' }, { slug: 'exit-plan', label: 'exit plan' }],
  },
];
