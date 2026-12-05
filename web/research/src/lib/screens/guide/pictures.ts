/**
 * Which picture the glossary shows (kit/pics.ts): one small icon per topic, and a picture beside the key terms (the
 * words a newcomer meets first, and the ones the film and the story draw), so a word reads the same as the thing or
 * the person it names everywhere in the Guide. Keys are glossary slugs (slugOf in lib/copy/glossary.ts).
 */
import type { PicName } from './kit/pics';

export const groupPic: Record<string, PicName> = {
  journey: 'coin-new', research: 'magnifier', safety: 'arch', decisions: 'answers',
  market: 'easel', money: 'jar', portfolio: 'certificate', console: 'monitor',
};

export const termPic: Record<string, PicName> = {
  'data-source': 'mast', idea: 'coin-new', asset: 'coin', 'screened-out': 'coin-bad',
  'initial-screen': 'kiosk', 'deep-dive': 'bundle', analysts: 'researchers',
  'project-analyst': 'p-project', 'wallet-data-analyst': 'p-wallet',
  'social-media-analyst': 'p-social', 'market-story-analyst': 'p-market',
  'devils-advocate': 'p-devil', objection: 'claim-struck', 'final-review': 'p-reviewer', report: 'report',
  'evidence-strength': 'dial', confidence: 'chance', claim: 'claim',
  'safety-checks': 'arch', 'must-pass': 'clipboard', 'advisory-checks': 'clipboard',
  'action-items': 'desk', 'add-to-watchlist': 'a-watch', reject: 'a-reject', 'not-now': 'a-later',
  'on-the-watchlist': 'binoculars', watchlists: 'board', 'paper-trading': 'print', position: 'certificate',
  'ai-service': 'ai-on', paused: 'ai-off', 'daily-budget': 'jar', 'our-count': 'clipboard',
  'stop-everything': 'stop', 'activity-log': 'receipt',
  'research-approvals': 'signoff', controls: 'controls', 'pause-everything': 'controls', 'market-theme': 'themes',
  'step-budget': 'jar', 'waiting-for-budget': 'jar', labels: 'coin-new', 'research-note': 'report',
};
