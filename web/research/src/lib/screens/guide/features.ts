/**
 * The Guide's two newer parts, as content: 02 You stay in charge (sign-off, the controls, a budget per AI step,
 * restarts) and 03 Finding and following (the sources and what a find carries, your lists, the asset page, stocks,
 * the nightly thesis check, themes). Each feature is one illustrated section: a scene from scenes/ in the Guide's
 * workshop style, plain words, and where it applies, the mandate's own live figures (live.svelte.ts). Facts follow
 * the code: core/internal/signoff, core/internal/controls and api/controls.go, core/internal/feeds and labels,
 * worker/worker/shutdown.py, the watchlist screens, the asset page, docs/plan/stocks.md and themes.md (their Built
 * sections), core/internal/themes. Figures that Settings own are {tokens}, filled live, never typed here.
 */
export type SceneName = 'signoff' | 'controls' | 'budgets' | 'restart' | 'sources' | 'lists' | 'asset' | 'stocks' | 'nightly' | 'themes';
export type LiveBlock = 'signoff' | 'controls' | 'budgets' | 'feeds' | 'nightly' | 'themes';
export type Feature = {
  id: string; scene: SceneName; kicker: string; title: string; line: string; body: string[];
  points?: { label: string; text: string }[];
  live?: LiveBlock; where: { label: string; href: string }[]; words: { slug: string; label: string }[];
};
export type Part = { n: string; id: string; title: string; line: string; features: Feature[] };

export const inCharge: Part = {
  n: '02', id: 'in-charge', title: 'You stay in charge',
  line: 'We ask before spending on deep research, and every step has its own switch and its own budget.',
  features: [
    {
      id: 'signoff', scene: 'signoff', kicker: 'Research approvals', title: 'You say which ideas get deep research',
      line: 'An idea its initial screen rates high stops and waits for your approval before its deep dive, the part that costs.',
      body: [
        'Each waiting card shows the idea\'s labels, its one line screening note, its sourcing and what a deep dive would cost.',
        'Research this queues its deep dive first in line. Pass keeps it listed under Passed with the date and your name; nothing is spent, and Send back puts it back to wait. Tick several cards to decide them together.',
        'Research you start yourself, from a watchlist or an asset page, never waits here: asking for it was your yes. Approvals can be turned off on its page (Ask me before each deep dive); then the ideas the initial screen rates high go straight to deep research.',
      ],
      live: 'signoff',
      where: [{ label: 'Research approvals', href: '/research/signoff' }],
      words: [{ slug: 'research-approvals', label: 'Research approvals' }, { slug: 'research-this', label: 'Research this' }, { slug: 'pass', label: 'Pass' }, { slug: 'send-back', label: 'Send back' }],
    },
    {
      id: 'controls', scene: 'controls', kicker: 'Controls', title: 'A switch for every step',
      line: 'Each step has its own switch, so you can pause one part and let the rest keep going.',
      body: [
        'Pausing a step stops new work there; anything already running finishes. Pause everything does the same for the whole desk, and nothing is cancelled.',
        'Stop everything, the red button in the top bar, is the emergency stop: it cancels what is running. Use it when something is wrong, and pause when you only want quiet.',
        'The Controls page and the sliders button in the top bar hold the same switches. When something is paused, the button says how many.',
      ],
      live: 'controls',
      where: [{ label: 'Controls', href: '/research/admin/controls' }],
      words: [{ slug: 'controls', label: 'Controls' }, { slug: 'pause-everything', label: 'Pause everything' }, { slug: 'stop-everything', label: 'Stop everything' }],
    },
    {
      id: 'budgets', scene: 'budgets', kicker: 'Budgets', title: 'A daily budget for each AI step',
      line: 'Initial screen, Deep research and Portfolio jobs each spend from their own daily budget, inside the daily cap.',
      body: [
        'A step that spends its budget starts nothing more until the budget day resets, while the others keep going. Its switch still reads Running, and it says Waiting for budget. Steps that use no AI say No AI, no cost.',
        'Change, beside each budget on the Controls page, edits it in place; a job already running finishes. A new deep dive only starts when the Deep research budget still holds what one usually costs. The daily cap stays the ceiling over them all.',
      ],
      live: 'budgets',
      where: [{ label: 'Controls', href: '/research/admin/controls' }, { label: 'Money', href: '/research/admin/money' }],
      words: [{ slug: 'step-budget', label: 'step budget' }, { slug: 'waiting-for-budget', label: 'Waiting for budget' }, { slug: 'daily-budget', label: 'daily budget' }],
    },
    {
      id: 'restart', scene: 'restart', kicker: 'Restarts', title: 'A restart picks up where it stopped',
      line: 'When Mandate restarts, for an update say, the work in progress is not thrown away.',
      body: [
        'The worker stops taking new work and lets the call in progress finish. A session the restart stopped is marked Interrupted, not failed, and its job goes back to its old place in line.',
        'When the worker is back, it picks the job up again. A deep dive keeps the parts that already finished, and what was spent so far stays counted. Activity says so in plain words: interrupted by a restart, picked up again.',
      ],
      where: [{ label: 'Queue', href: '/research/admin/queue' }, { label: 'Activity', href: '/research/admin/live' }],
      words: [{ slug: 'interrupted', label: 'interrupted' }, { slug: 'queue', label: 'queue' }],
    },
  ],
};

export const following: Part = {
  n: '03', id: 'following', title: 'Finding and following',
  line: 'Where ideas come from and what they carry, the lists you keep, one page per asset, stocks, the nightly checks and themes.',
  features: [
    {
      id: 'sources', scene: 'sources', kicker: 'Sources', title: 'Where ideas come from',
      line: 'Each data source reads one kind of signal, and every idea says why it was found.',
      body: [
        'Trending pools on GeckoTerminal, protocols whose fees are rising on DefiLlama, coins newly listed on large exchanges and CoinGecko\'s sectors joined the older sources. Paid DexScreener listings are mostly memecoins, so they are kept only above floors for money and trading, and {dexcap} new ones a day.',
        'Every idea carries labels (Meme, Protocol, DeFi, AI, Stock and others), set by rules with no AI and corrected by the initial screen, and a Found line: the source\'s own reason, such as trending on GeckoTerminal with its volume. The initial screen adds a screening note, one sentence on why it could matter.',
        'Find new, Safety check, Initial screen and Research approvals each have a label filter: pick a label to see only those ideas, pick it again to see them all.',
      ],
      live: 'feeds',
      where: [{ label: 'Find new', href: '/research/admin/stages/find' }],
      words: [{ slug: 'data-source', label: 'data source' }, { slug: 'labels', label: 'labels' }, { slug: 'sourcing', label: 'sourcing' }, { slug: 'screening-note', label: 'screening note' }],
    },
    {
      id: 'lists', scene: 'lists', kicker: 'Watchlists', title: 'Research anything on your lists',
      line: 'Any coin, token, protocol or stock on a list can be researched, one at a time or several together.',
      body: [
        'Research this sits in each card\'s menu and in its panel. Select to research lets you tick several cards and research them together; the dialog shows the cost first. Research you start this way needs no approval.',
        'Group by sorts a list into piles: Kind, Sector, Label, Stage, Chain, Source or Theme. Each list remembers its own choice.',
        'Each card\'s panel has an Identity block, so you can find and check the asset yourself: the full address to copy, its pools, direct links to find it, the project\'s own links and its sourcing.',
      ],
      where: [{ label: 'Watchlists', href: '/research/admin/watchlist' }],
      words: [{ slug: 'watchlists', label: 'watchlists' }, { slug: 'group-by', label: 'Group by' }, { slug: 'identity', label: 'Identity' }],
    },
    {
      id: 'asset', scene: 'asset', kicker: 'The asset page', title: 'One page per asset, read like a research note',
      line: 'An asset\'s page reads like a research note: what it is, your position, the thesis, then the research.',
      body: [
        'At the top: its name, the price, and a summary that stays in view as you scroll, with your P&L and the thesis state. The parts follow the questions an investor asks: what it is, how your position is doing, whether the thesis holds, what the research says and what it is worth.',
        'Then on-chain figures for a coin or token, or fundamentals, news and filings for a stock; what changed recently; and the actions, each with its state and its cost. An outline beside the page jumps to any part.',
      ],
      points: [
        { label: 'Position and price', text: 'what you hold, the chart' }, { label: 'Thesis', text: 'each condition with its figures' },
        { label: 'Research', text: 'rating, bull and bear case, evidence' }, { label: 'Valuation', text: 'fair value against the price' },
        { label: 'Actions', text: 'each verb, its state and its cost' },
      ],
      where: [{ label: 'All assets', href: '/research/admin/assets' }],
      words: [{ slug: 'asset', label: 'asset' }, { slug: 'filings', label: 'filings' }],
    },
    {
      id: 'stocks', scene: 'stocks', kicker: 'Stocks', title: 'Stocks are researched too',
      line: 'A stock gets four researchers of its own, reading the company\'s SEC filings, then the same devil\'s advocate and final review.',
      body: [
        'The four cover the business and its filings, the fundamentals and valuation, the news and the story around it, and ownership: insider buys and sales, large holders and dilution.',
        'Their data comes from SEC EDGAR (filings, fundamentals, insider trades), FMP (sector and industry) and Yahoo (prices only, marked unofficial wherever a figure uses it).',
        'The report is a research note: undervalued, overvalued, fairly valued or no edge, measured against the market. It never says buy or sell, and never gives a price to act at. A stock deep dive costs about the same as a coin\'s: {typical} lately.',
      ],
      where: [{ label: 'Watchlists', href: '/research/admin/watchlist' }],
      words: [{ slug: 'research-note', label: 'research note' }, { slug: 'filings', label: 'filings' }, { slug: 'analysts', label: 'analysts' }],
    },
    {
      id: 'nightly', scene: 'nightly', kicker: 'Theses', title: 'A thesis, checked every night',
      line: 'After a report on anything you watch or hold, we write a thesis: the case, and its invalidation.',
      body: [
        'Each thesis carries conditions, plain facts that can be checked against a filing or a number. Every night we gather fresh facts {facts}, and checks every condition {monitor}.',
        'A condition only counts as broken after failing on several separate days, and each one states how many; one good day resets the count, and missing data never breaks it. Hard conditions are checked in code; only the softer ones need a little AI.',
      ],
      live: 'nightly',
      where: [{ label: 'Portfolio jobs', href: '/research/admin/stages/portfolio' }, { label: 'Watchlists', href: '/research/admin/watchlist' }],
      words: [{ slug: 'thesis', label: 'thesis' }, { slug: 'data-snapshot', label: 'data snapshot' }, { slug: 'thesis-check', label: 'thesis check' }],
    },
    {
      id: 'themes', scene: 'themes', kicker: 'Themes', title: 'When several coins move for one reason',
      line: 'Themes notices a story the market moves on, writes the case and its invalidation, and sends its coins to Research approvals.',
      body: [
        'A detector scans the market once a day, {themes}, with no AI: a large coin breaking out against Bitcoin, most of a group rising together, a sector taking a bigger share, coins moving together, money flowing into one kind of protocol, news picking up. A cheap AI drafts what it saw into a proposal, {drafts} a day.',
        'You Adopt a proposal, or Dismiss it. An adopted theme is checked every day against its invalidation, and reads Active, Weakening, Invalidated or Expired. You can also name your own theme and the coins that start it.',
        'Its leading coins and the ones catching up go through the safety check and the initial screen to Research approvals, like any idea. Themes starts off: switch it on in Controls.',
      ],
      live: 'themes',
      where: [{ label: 'Themes', href: '/research/themes' }, { label: 'Controls', href: '/research/admin/controls' }],
      words: [{ slug: 'market-theme', label: 'theme' }, { slug: 'adopt', label: 'Adopt' }, { slug: 'invalidation', label: 'invalidation' }],
    },
  ],
};

export const featureParts: Part[] = [inCharge, following];
