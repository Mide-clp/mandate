/**
 * In-page views: the named parts of a page that the command bar lists ("Money > Spend by day") and the On this page
 * map follows. Each row names a screen id from screens.ts and the DOM id of the heading that opens the part; the page
 * renders that id (a BlockHead id), so a jump always lands on the heading. tests/nav.spec.ts opens every row.
 */
export type View = { screen: string; anchor: string; label: string; keywords?: string[] };

export const views: View[] = [
  { screen: 'home', anchor: 'desk-h', label: 'The desk', keywords: ['cards', 'book', 'spend'] },

  { screen: 'live', anchor: 'adesk-h', label: 'The desk', keywords: ['services', 'today', 'failures'] },
  { screen: 'live', anchor: 'wire-h', label: 'The wire', keywords: ['events', 'latest'] },
  { screen: 'live', anchor: 'queue-h', label: 'Queue', keywords: ['jobs', 'waiting'] },
  { screen: 'ops', anchor: 'jobs-h', label: 'Jobs' },
  { screen: 'ops', anchor: 'pol-h', label: 'Which AI does each job', keywords: ['policy'] },
  { screen: 'ops', anchor: 'svc-h', label: 'AI services', keywords: ['providers', 'cooldown'] },
  { screen: 'ops', anchor: 'today-h', label: 'Now and today' },

  { screen: 'researched', anchor: 'rdesk-h', label: 'The desk', keywords: ['strongest case', 'ratings'] },
  { screen: 'researched', anchor: 'field-h', label: 'Evidence against chance', keywords: ['field', 'chart'] },
  { screen: 'researched', anchor: 'watch-h', label: 'Researched assets', keywords: ['researched', 'list'] },

  { screen: 'watchlist', anchor: 'wl-al-h', label: 'Price alerts', keywords: ['alerts'] },
  { screen: 'watchlist', anchor: 'wl-sp-h', label: 'Move since added', keywords: ['moves'] },

  { screen: 'portfolio', anchor: 'pf-value-h', label: 'Value', keywords: ['book', 'worth'] },
  { screen: 'portfolio', anchor: 'pf-gain-h', label: 'Where the gain came from', keywords: ['gain', 'on paper', 'banked'] },
  { screen: 'portfolio', anchor: 'pf-pos-h', label: 'Positions', keywords: ['holdings', 'exit plan', 'thesis'] },
  { screen: 'portfolio', anchor: 'pf-log-all-h', label: 'Every change', keywords: ['log', 'history'] },

  // The asset page, a research note in investor order; a stock has Fundamentals and News and filings
  // where a coin has On-chain, and only the parts on the page are listed.
  { screen: 'subject', anchor: 'overview-h', label: 'Overview', keywords: ['what it is', 'key stats', 'sourcing'] },
  { screen: 'subject', anchor: 'position-h', label: 'Holding and price', keywords: ['holding', 'p&l', 'value held', 'chart'] },
  { screen: 'subject', anchor: 'thesis-h', label: 'Thesis', keywords: ['conditions', 'intact', 'broken', 'locked'] },
  { screen: 'subject', anchor: 'research-h', label: 'Research', keywords: ['report', 'bull', 'bear', 'evidence', 'risks'] },
  { screen: 'subject', anchor: 'valuation-h', label: 'Valuation', keywords: ['fair value', 'value'] },
  { screen: 'subject', anchor: 'asks-h', label: 'Ask Mandate', keywords: ['question', 'upside', 'downside', 'compare', 'asked'] },
  { screen: 'subject', anchor: 'onchain-h', label: 'On-chain', keywords: ['pools', 'holders', 'liquidity', 'screening rules'] },
  { screen: 'subject', anchor: 'fund-h', label: 'Fundamentals', keywords: ['p/e', 'margin', 'consensus'] },
  { screen: 'subject', anchor: 'news-h', label: 'News and filings', keywords: ['sec', 'filings', '10-q', '8-k'] },
  { screen: 'subject', anchor: 'recent-h', label: 'Recent', keywords: ['timeline', 'changes', 'trades'] },
  { screen: 'subject', anchor: 'links-h', label: 'Address and links', keywords: ['mint', 'contract', 'explorer', 'website'] },
  { screen: 'subject', anchor: 'actions-h', label: 'Actions', keywords: ['research', 'pass', 'watchlist', 'identity', 'cost'] },

  { screen: 'money', anchor: 'desk-h', label: 'The money desk', keywords: ['today', 'bills', 'AI credit'] },
  { screen: 'money', anchor: 'day-h', label: 'Spend by day', keywords: ['chart', 'days'] },
  { screen: 'money', anchor: 'ses-h', label: 'Every AI session', keywords: ['sessions', 'cost'] },

  // Settings sections (the Settings page owns these ids; its On this page map adopts the same rows).
  { screen: 'tune', anchor: 'ai-services', label: 'AI services', keywords: ['providers', 'switch off'] },
  { screen: 'tune', anchor: 'models', label: 'Models', keywords: ['catalog', 'prices'] },
  { screen: 'tune', anchor: 'policy', label: 'Which AI does each job', keywords: ['policy', 'order', 'model'] },
  { screen: 'tune', anchor: 'daily-budget', label: 'Daily budget', keywords: ['budget', 'cap'] },
  { screen: 'tune', anchor: 'controls', label: 'Pause controls', keywords: ['pause', 'resume', 'sections'] },
  { screen: 'tune', anchor: 'safety', label: 'Kill switch', keywords: ['stop', 'pause'] },
  { screen: 'tune', anchor: 'display', label: 'Display', keywords: ['theme', 'night'] },
  { screen: 'tune', anchor: 'budgets', label: 'Budgets', keywords: ['monthly', 'per session'] },
  { screen: 'tune', anchor: 'research', label: 'Research behaviour', keywords: ['turns', 'time limit'] },
  { screen: 'tune', anchor: 'research-team', label: 'Research team', keywords: ['researchers'] },
  { screen: 'tune', anchor: 'feeds', label: 'Finding coins', keywords: ['feeds', 'chains'] },
  { screen: 'tune', anchor: 'gate', label: 'Safety screen', keywords: ['gate', 'thresholds'] },
  { screen: 'tune', anchor: 'waiting-on-you', label: 'Waiting on you', keywords: ['score floor', 'promote'] },
  { screen: 'tune', anchor: 'trading', label: 'Paper trading', keywords: ['trading rules', 'halt'] },
  { screen: 'tune', anchor: 'portfolio', label: 'Portfolio', keywords: ['prices', 'refresh'] },
  { screen: 'tune', anchor: 'asks', label: 'Asking about an asset', keywords: ['questions', 'ask', 'fresh web research'] },
  { screen: 'tune', anchor: 'schedules', label: 'Time and schedules', keywords: ['time zone', 'nightly'] },
  { screen: 'tune', anchor: 'alerts', label: 'Alerts', keywords: ['notifications', 'quiet hours'] },
  { screen: 'tune', anchor: 'money-checks', label: 'Money checks', keywords: ['bills', 'reconciliation'] },
  { screen: 'tune', anchor: 'connections', label: 'Connections', keywords: ['keys', 'status'] },
  { screen: 'tune', anchor: 'housekeeping', label: 'Housekeeping', keywords: ['retention', 'backups'] },
  { screen: 'tune', anchor: 'console', label: 'This console', keywords: ['first page', 'density'] },
  { screen: 'tune', anchor: 'history', label: 'History', keywords: ['revert', 'changes'] },
];

export const viewsFor = (screen: string) => views.filter((v) => v.screen === screen);
