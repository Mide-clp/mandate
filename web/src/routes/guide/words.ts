// S14 How it works: the parts, the build's steps and the one Squads' stops, in the prototype's words (guide.js)
// worded true for this build. A watched Squads' rules are checked every hour (S16 Check this every hour); a note's
// conditions are checked once a day from the daily check's hour, and only a broken rule leads to a fix (HANDOFF 5 Dec
// "S14 How it works (settles the S14 flag)"): the checking part is "Mandate checks", its dial the hourly cadence, and
// a condition breaking (stop 5) is apart from a rule breaking (stop 6). Cadences and counts come from GET /api/guide, the sample team's
// signers from GET /api/mode, the Record's sentence from GET /api/record; none is typed here.
import type { GuideFacts } from '$lib/activity';
import { every, hourUTC } from '$lib/activity';
import type { Part, Step, Stop, Words } from './drawing';

export type Live = {
  g: GuideFacts | null;
  /** the sample Squads' address, when this copy has one */
  squads: string | null;
  /** the team "Open the team" goes to, and whether it is the visitor's own */
  teamId: number | null;
  own: boolean;
  teamName: string | null;
  /** the sample team's signers ("3 of 5 sign"), from /api/mode */
  sample: { chip: string | null; need: number | null; members: number | null };
  record: string | null;
};

const cap = (t: string) => t.charAt(0).toUpperCase() + t.slice(1);

const initials = (name: string) => name.split(/\s+/).filter(Boolean).map((w) => w[0].toUpperCase()).join('').replace(/[^A-Z0-9]/g, '').slice(0, 3) || 'M';

export function words(d: Live): Words {
  const g = d.g;
  const daily = g ? `Each day from ${hourUTC(g.daily_check_hour)} UTC` : 'Once a day';
  const hourly = g ? every(g.check_minutes) : 'every hour';
  const inRow = g ? `${g.broken_after} checks in a row` : 'several checks in a row';
  const days = g ? `${g.horizon_days} days` : 'a week';
  const enc = encodeURIComponent;
  const checkup = d.squads ? `/checkup?a=${enc(d.squads)}` : '/#addr';
  const watch = d.squads ? `/watch/${enc(d.squads)}` : '/holdings';
  const team = d.teamId ? `/t/${d.teamId}` : '/activity';
  const signers = !d.own && d.sample.need && d.sample.members ? `In the sample team, ${d.sample.need} of ${d.sample.members} must sign.` : '';

  const P: Omit<Part, 'no'>[] = [
    { id: 'solana', name: 'Solana', kind: 'source', layer: 'out',
      means: 'The public blockchain where your Squads lives and every move is recorded. Mandate reads it; anyone can check it.',
      place: 'Check-up', act: 'See what was read', href: checkup, live: '' },
    { id: 'squads', name: 'Your Squads', kind: 'bring', layer: 'out',
      means: "What you paste: your team's Squads address. Mandate only reads it. Money moves only when enough of your signers sign.",
      place: 'Home', act: 'Paste your Squads', href: '/#addr', live: '' },
    { id: 'signers', name: 'Your signers', kind: 'approve', layer: 'out',
      means: 'The people on your team who sign in Squads. A fix needs enough of them before anything moves.',
      place: d.own ? 'Your team' : 'The sample team', act: d.own ? 'Open your team' : 'Open the sample team', href: team, live: signers },
    { id: 'cg', name: 'CoinGecko', kind: 'source', layer: 'out',
      means: 'Market prices, pools and holders for every token. Each number on a check-up opens where it came from.',
      place: 'Check-up', act: 'See where a number came from', href: checkup, live: '' },
    { id: 'read', name: 'Mandate reads it', kind: 'work', layer: 'job',
      means: 'Mandate reads who must sign, what you hold, your runway and two bad market days. That is the check-up.',
      place: 'Check-up', act: 'Read the check-up', href: checkup, live: g ? `Anyone can run ${g.checkups_per_day} check-ups a day, with no sign-in.` : '' },
    { id: 'note', name: 'The note', kind: 'get', layer: 'own',
      means: `For each coin it watches, Mandate writes what it expects over the next ${days}, and 3 to 5 conditions that would prove it wrong. Code checks every number in it.`,
      place: 'Record', act: 'Read a note', href: '/record', live: '' },
    { id: 'record', name: 'The Record', kind: 'store', layer: 'sto',
      means: 'Every note is kept, right or wrong. Its fingerprint goes to Solana, so nobody can change it later.',
      place: 'Record', act: 'See every note', href: '/record', live: d.record ?? '' },
    { id: 'check', name: 'Mandate checks', kind: 'work', layer: 'job',
      means: `${cap(hourly)}, your Squads against its rules: ${inRow} past a limit and the rule breaks. ${daily}, each note's conditions; one past its limit is broken, and the coin's page shows what changed.`,
      place: 'Activity', act: 'See the daily checks', href: '/activity?f=checks', live: g ? `Conditions: every day from ${hourUTC(g.daily_check_hour)} UTC. A watched Squads' rules: ${hourly}.` : '' },
    { id: 'fix', name: 'Fix to sign', kind: 'get', layer: 'own',
      means: `When a rule on your Squads is outside its limit on ${inRow}, Mandate proposes a fix in your Squads. It waits there for your signers. Mandate cannot approve it.`,
      place: 'Check this every hour', act: 'Start checking every hour', href: watch, live: g ? `A watched Squads' rules are checked ${hourly}.` : '' }
  ];
  const parts: Part[] = P.map((p, i) => ({ ...p, no: i + 1 }));

  const build: Step[] = [
    { name: 'An empty sheet', parts: [], line: 'Step on to build Mandate up, one part at a time.' },
    { name: 'Solana', parts: ['solana'], line: 'The public blockchain where your money lives.' },
    { name: 'Your Squads', parts: ['squads'], line: 'What you paste. Mandate only reads it.' },
    { name: 'Your signers', parts: ['signers'], line: 'They must sign before money moves.' },
    { name: 'CoinGecko', parts: ['cg'], line: 'Prices, pools and holders for every token.' },
    { name: 'Mandate', parts: ['plate'], line: 'Inside its own line. Outside it is yours, or public.' },
    { name: 'Mandate reads it', parts: ['read'], line: 'Your Squads and its prices: the check-up.' },
    { name: 'The note', parts: ['note'], line: 'What would prove it wrong, as conditions.' },
    { name: 'The Record', parts: ['record'], line: 'Every note is kept, right or wrong.' },
    { name: 'Mandate checks', parts: ['check'], line: `Your rules ${hourly}, each condition every day.` },
    { name: 'Fix to sign', parts: ['fix'], line: 'Proposed in your Squads, for your signers.' }
  ];

  const stops: Stop[] = [
    { name: 'You paste your Squads', p: 'squads', pipes: ['sq-read'], cap: ['your address', 'p'], line: 'Paste its address on Home. No sign-in, no key.' },
    { name: 'Mandate reads it', p: 'read', pipes: ['sq-read', 'cg-read'], route: 'cg-read', cap: ['prices', 'n'], line: 'Balances and signers from Solana, prices from CoinGecko.' },
    { name: 'The note', p: 'note', pipes: ['read-note', 'note-rec'], route: 'read-note', cap: ['note', 'g'], line: 'For each coin it watches: 3 to 5 conditions that would prove it wrong. This one has 4.' },
    { name: 'Mandate checks', p: 'check', pipes: ['read-check', 'note-check'], route: 'read-check', cap: ['new prices', 'n'], line: `Your rules ${hourly}, each condition every day${g ? ` from ${hourUTC(g.daily_check_hour)} UTC` : ''}.` },
    { name: 'A condition breaks', p: 'note', pipes: [], broke: true, cap: ['broken condition', 'r'], line: "One condition is past its limit. The coin's page shows what changed." },
    { name: 'A rule breaks', p: 'check', pipes: ['check-fix'], broke: true, cap: ['broken rule', 'r'], line: `"No token too big": one token is over its limit on ${inRow}.` },
    { name: 'A fix in your Squads', p: 'fix', pipes: ['fix-sq'], broke: true, cap: ['fix to sign', 'g'], line: 'When a rule on your Squads breaks, Mandate proposes a fix there. Mandate cannot approve it.' },
    { name: 'Your signers decide', p: 'signers', pipes: ['sig-sq'], broke: true, cap: ['signature', 'p'], line: 'They approve or reject it in Squads. If nobody signs, nothing moves.' }
  ];

  return {
    parts, build, stops,
    faces: { sign: d.own ? null : d.sample.chip, mark: initials(d.teamName ?? 'Squads'), dial: g ? (g.check_minutes % 60 === 0 ? `${g.check_minutes / 60}h` : `${g.check_minutes}m`) : '1h' },
    pipeCaps: { 'sq-read': 'your address', 'cg-read': 'prices', 'read-note': 'note', 'note-rec': 'note', 'note-check': 'conditions', 'read-check': 'new prices', 'check-fix': 'broken rule', 'fix-sq': 'fix to sign', 'sig-sq': 'signature' }
  };
}
