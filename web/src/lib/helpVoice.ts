// Changes to the designer's help copy (help.ts, ported from prototype/help.js) that PRODUCT-VOICE.md, product
// review 1 and the plain-words copy deck (4 Dec 2026) require. help.ts stays as ported; these apply on top when the help is set up, and this file is the list
// of designer-copy changes to send back to the designer.

/** Whole entries replaced, keyed as in help.ts ("label" or "page:label", * matching live figures). An empty text
 *  removes the mark. A key help.ts does not have adds a mark for a label the screens now show. */
export const HELP_REPLACED: Record<string, string> = {
  // plain words, everywhere: "posted" is "proposed"
  'Failed a check': '',
  'controls:* proposed today': 'How many fixes the agent has proposed since 00:00 UTC.',
  "controls:Agent's key": 'The key the agent uses to propose fixes in Squads.',
  // plain words 1, front door
  'index:Good': 'Nothing to change here.',
  'index:Needs work': 'This part is weaker than Mandate suggests. Open it to see why and what to do.',
  'index:Sample check-up: *': 'A finished check-up of the example team, so you can see the answer before pasting your own.',
  'index:After the check-up: have Mandate check every hour': 'Four steps to have Mandate check your treasury every hour. None of them moves money.',
  'index:What the agent can and cannot do': 'The agent can look at your treasury and suggest a fix. It can never sign, move money or change your rules.',
  'index:Can': '',
  'index:Never': 'Mandate is built so the agent cannot do this, whatever its AI writes.',
  // Home redrawn (HANDOFF 5 Dec, "Home (item 1, PLAN-v3.1)"; the prototype's help.js, index)
  "index:Mandate's notes so far": 'Every note Mandate has written since it started, with how each coin has done since.',
  'index:Since then, against SOL': 'How the coin has done against SOL since the note was written. It is not the result: that comes at 7 days.',
  'index:Conditions': "The warning signs in each note, and where they stand at today's check.",
  'index:First grades:': 'Whether the first calls came out right a week later. A rate only shows from 30 calls, because fewer tells you little.',
  'index:Squads address, wallet address or coin name': "The public address of your Squads, its treasury or any wallet, or a coin's short name. Mandate never needs a key.",
  'index:What Mandate can and cannot do': 'What Mandate does on its own, and what only you or your signers can do.',
  // the coin page (HANDOFF 5 Dec, S18): what each thing means for the reader
  'coin:The call': 'Where Mandate says this coin will end the week against SOL. If you hold it, this is the reason to keep it or not.',
  'coin:How sure it is': 'Above 50 means Mandate leans towards its call. Near 50 means it could easily go the other way.',
  'coin:The case': 'Why Mandate made this call, in plain words.',
  'coin:The case against': 'The best reason to think the call is wrong. Read it before you act on the call.',
  'coin:What would prove it wrong': 'Warning signs written down with the note. If one goes off, the reason for the call may no longer hold.',
  'coin:Last check': 'Where the number was at the last daily check. Select it to see its source.',
  'coin:State': 'Close means the number is within a tenth of its limit. Broken means it went past.',
  "coin:Mandate's notes on *": 'Every note Mandate has written on this coin, and whether each call came out right.',
  'coin:Right after 7 days?': 'Each call is checked 7 days after it was written. Until then it shows the day it will be checked.',
  'coin:Fingerprint': 'A short code made from the note and saved on Solana, so nobody can change the note later.',
  // a broken condition (HANDOFF 5 Dec, S20): help marks rewritten in plain words
  'broken:What broke': 'A warning sign written into the note. If it goes past its limit, the reason for the call may no longer hold.',
  'broken:It was at': 'The number at the last daily check. Select it to see where it came from.',
  'broken:The last 8 daily checks': 'The dashed line is the limit. A filled red dot is past it. Select a number to see where it came from.',
  'broken:The note': 'Why Mandate made the call, as it was written. Nobody can change it afterwards.',
  'broken:The doubter': 'The best case for doing nothing. Read it before you decide.',
  'broken:The number check': 'Each number in the note next to the CoinGecko number it came from. If one did not match, you would not see the note.',
  'coin:Where the note is up to': 'You can leave this page. The note will be here when you come back.',
  // Holdings (HANDOFF 5 Dec, S19 and "Holdings (item 2, in plain words)"), from the designer's help.js
  'holdings:Since your last visit': 'What changed on this wallet since you last opened it here. Mandate checks every condition once a day.',
  'holdings:Every holding': 'The holdings with a broken condition come first, so you see what needs you at the top.',
  'holdings:The call': 'Where Mandate says the coin will end the week against SOL, and how sure it is.',
  'holdings:Conditions': 'Each mark is one warning sign in the note. A tick is within its limit, ! is close, a cross is broken, a clock is not checked today.',
  'holdings:Listed, not judged': 'Mandate compares the other coins with SOL, and stablecoins stay at a dollar, so it makes no call on them.',
  'holdings:Where the notes are up to': 'You can leave this page. The notes will be here when you come back.',
  // the public Record (HANDOFF 5 Dec, S17 and "Record (item 5)"), from the designer's help.js; page key 'calls' so the
  // team's track record ('record') keeps its own
  'calls:Notes written': 'Every note Mandate has written since its first. None is left out, right or wrong.',
  'calls:Right after 7 days': 'How many calls came out the way the note said, a week later. A rate only shows from 30 calls, because fewer tells you little.',
  'calls:How a call is checked': 'Mandate compares each coin with SOL, so a market that lifts everything does not make a call right.',
  'calls:Since then, against SOL': 'How the coin has done against SOL since the note was written. It is not the result: that comes at 7 days.',
  'calls:Conditions': 'The warning signs written into the note, and where they stand at the last daily check.',
  'calls:After 7 days': 'Whether the call was right a week after it was written. Until then, the day it will be checked.',
  'calls:Fingerprint': 'A short code made from the note and saved on Solana, so nobody can change the note later.',
  'calls:Recording since *': 'The day Mandate wrote its first note. Nothing on the Record is older.',
  // Activity (HANDOFF S22 and 5 Dec "How it works and Activity (plain words)"), from the designer's help.js
  'activity:What Mandate did': 'Each step Mandate took, newest first, with a link to where it happened.',
  "activity:For a team's Squads": "A team's activity is its problems and the fixes the agent proposed in Squads.",
  // How it works (HANDOFF S14, 4 and 5 Dec), from the designer's help.js
  'guide:How a note is written and checked': "The five steps every note goes through, from CoinGecko's numbers to the daily check.",
  'guide:The watch set': 'The coins Mandate writes notes on, chosen by a rule on one date, not by hand.',
  'guide:The check-up: what it looks at': 'The four parts of a check-up and where each number comes from.',
  'guide:After Check this every hour: when a rule breaks': 'The five stages a problem goes through, from Found to Back within limit.',
  'guide:For your team: controls and costs': 'Where a team stops the agent, sees what it costs and manages its key and members.',
  'guide:Where the data comes from': 'Solana for your treasury and signers; CoinGecko for prices, pools and history.',
  'guide:All terms': 'Every word Mandate uses, in plain words.',
  // plain words 2, check-up
  'checkup:Good': 'Nothing to change here.',
  // review 2: the check-up has parts, not rules
  'checkup:Could not check': 'Mandate could not get everything this part needs. The reason is in the part.',
  'checkup:Needs work': 'This part is weaker than Mandate suggests. See why and what to do below.',
  'checkup:Your check-up in four parts': 'Each part gets its own result. Select one to see the reasons.',
  'checkup:Who must sign': 'Could one or two stolen keys empty this treasury? Mandate compares your setup with the Solana security standard.',
  'checkup:What to change in Squads': 'Changes your signers can make in Squads to be safer. Mandate never makes or proposes these.',
  'checkup:Not checked': 'A plain wallet has one key, so there is nothing to check here.',
  'checkup:Money': 'Is too much of the treasury in one token? And could you sell it without pushing the price down?',
  'checkup:Days to sell': "How long it would take to sell all of it without pushing the price down. Mandate assumes you sell at most a tenth of each day's trading.",
  'checkup:Share of the treasury': '',
  'checkup:Runway': 'How many months your stablecoins would last if you keep spending as you do now.',
  'checkup:Monthly spending': 'What your team spends in a month. Mandate adds up what left the treasury in the last 90 days, leaves out swaps, and divides by 3.',
  // bug 11: the help follows where the spending came from (runway.spend_from)
  'checkup:Monthly spending you gave': 'The monthly spending you gave with this check-up. Mandate did not work it out from Solana.',
  'checkup:Monthly spending the team set': 'The monthly spending the team set itself. Mandate did not work it out from Solana.',
  'checkup:On a bad market day': 'What these holdings would lose if either of two real bad days happened again today.',
  'checkup:Would have lost': "How much less these holdings would be worth at each token's worst price that day. Select it to see each price.",
  'checkup:Fell that day': 'How far each token fell that day, from 00:00 UTC to its lowest hourly price.',
  'checkup:Ready to propose': 'The fix is worked out. The agent can put it in your Squads once you add its key.',
  'The fix': 'The one sale that would bring this back within its limit. Nothing is sold until your signers approve it in Squads.',
  'checkup:To have it proposed': 'Three steps, and none of them moves money.',
  'checkup:What Mandate is checking': 'The five steps of a check-up. Each part of your result appears as its step finishes.',
  // plain words 3, Home
  'Within limit*': 'Nothing for you to do.',
  'Broken*': 'The rule was outside its limit on 3 checks in a row. The agent is looking into it.',
  'Could not check': 'Mandate could not get the numbers this rule needs. The reason is shown beside it.',
  Rule: 'Select a rule to see how it has done over time.',
  Now: 'The number at the last hourly check.',
  Limit: 'The number your team set. If the rule stays past it for 3 checks in a row, it is broken.',
  'Last 7 days': 'How this rule did each hour for the past week. The dashed line is your limit. A red dot is an hour outside it.',
  Status: '',
  Checked: 'The time of the last check, in UTC. The next one is within the hour.',
  'Can propose only': '',
  'Can only propose': '',
  'mandate:Limit (no more than)': 'The highest this number may go.',
  'mandate:Limit (at least)': 'The lowest this number may go.',
  'mandate:Counts as broken after': 'A rule must be outside its limit this many checks in a row before it counts as broken. One bad hour is not enough.',
  'mandate:Last checked': '',
  'mandate:Now, *': "This rule's number at the last check.",
  // plain words 4, fix to sign
  'proposal:Before you approve or reject': '',
  'proposal:You sell': 'This leaves your treasury if your signers approve the fix.',
  'proposal:You get at least': 'If the sale would bring in less than this, it does not happen and you keep your tokens.',
  'proposal:You get, at least': 'If the sale would bring in less than this, it does not happen and you keep your tokens.',
  Signatures: 'A fix cannot be carried out until this many signers approve it in Squads.',
  'Signatures *': 'A fix cannot be carried out until this many signers approve it in Squads.',
  'proposal:* share at *': 'What the share was just before the fix was proposed. Mandate only proposes if the rule is still broken.',
  'proposal:If nobody signs': '',
  'proposal:Expires': 'After this time nobody can sign this fix. If the rule is still broken, the agent may propose a new one.',
  'Safety checks': 'Mandate runs these four checks just before it proposes a fix. If one fails, nothing is proposed.',
  Passed: '',
  'proposal:* price, pools': "The token's price where it trades on Solana. It must be close to its price on big exchanges.",
  'proposal:* price, exchanges': "The token's price on big exchanges. It must be close to its price on Solana.",
  'proposal:Allowed *': 'If the two prices are further apart than this, the check fails and nothing is proposed.',
  'proposal:Cap *': 'One fix may never sell more than this. You set it in Controls.',
  'proposal:Largest sale *': 'One fix may never sell more than this. You set it in Controls.',
  'proposal:You get, in the test run': 'What the sale would have brought in when Mandate tried it out, without sending it, just before proposing.',
  'proposal:What moves if your signers approve*': 'Everything that would leave or arrive in your treasury. Mandate tried the sale out, without sending it, to be sure.',
  'Where this came from': 'The steps that led to this fix. Select one to open it.',
  // plain words 5, problem
  Why: 'Select a dotted number to see where it comes from.',
  Stands: 'The Doubter tried to knock this finding down and could not.',
  Doubted: 'The Doubter found a real weakness in this finding, so the agent relied on it less.',
  'Thrown out': 'The Doubter showed this finding was wrong or had no source. The agent did not use it.',
  "The agent's note": 'Why the agent suggests this, in its own words. Mandate checks every number in it against its source.',
  'Numbers checked': 'If one number had no source, the agent would have stopped and proposed nothing.',
  // bug 3: the core's sure.Score is how well the findings cover five kinds of evidence (price, how easily it sells,
  // trading, holders, the market), less what the Doubter knocked down; it does not decide whether a fix is proposed
  'case:How sure the agent is': 'How well the findings back the fix, out of 100. Price, how easily the token sells, trading, holders and the wider market each earn points when findings support the fix. Doubted findings take points off. A low score does not stop a fix.',
  // bug 14: labels on the screens that matched no help key
  'mandate:Why Mandate could not check': 'Why the last check found no number for this rule. Mandate tries again at the next hourly check.',
  'mandate:Checks in a row before it counts as broken': 'How many hourly checks in a row must find the rule outside its limit before it counts as broken. One check alone never does.',
  'mandate:Your rule will say': 'Your rule as it will read once you save it.',
  'case:Choice': 'Each sale Mandate worked out, and doing nothing. The agent picked one within the limits you set in Controls.',
  'controls:Rules are checked': 'How often Mandate checks every rule. It also checks early when a price moves fast.',
  'controls:A fix can be signed for': 'How long a fix stays open in Squads. If not enough signers approve by then, it expires and nothing is sold.',
  'controls:Can approve': 'Whether this person can approve or reject a fix in Squads.',
  'proposal:What moves if your signers approve': 'The exact transaction in Squads. If your signers approve and a member carries it out, this is all that moves.',
  // bug 6: the heading's help, whatever the count, and the ending column
  'cases:How the closed problems ended': 'Every closed problem, grouped by how it closed.',
  'cases:How it ended': 'Whether the problem closed with a fix your signers carried out, without a fix, or because the rule came back within its limit by itself.',
  'case:Not tested by the Doubter': 'The Doubter picks the findings it can argue with. It did not argue with this one.',
  'case:Market checker': 'The part of the agent that looks at prices and how much can be sold.',
  'case:Market checker *': 'The findings about prices and how much can be sold.',
  'case:Doubter': 'The part of the agent that tries to prove a sale is a bad idea.',
  'case:Note writer': 'The part of the agent that writes the note, using only findings that were not thrown out.',
  'case:* of the time': '',
  'case:Chosen': 'The agent proposed this one. It is the smallest sale that brings the rule back within its limit.',
  'case:Sale, next to how much can be sold': 'Each sale next to how much can be sold before the price drops 2%.',
  'Where this problem is': '',
  Next: '',
  // plain words 6, problems
  Problem: 'A rule that was outside its limit on 3 checks in a row. Each problem is named after what went wrong.',
  'Stage reached': 'Every problem goes through five stages: Found, Looked into, Fix waiting, Signed, Back within limit.',
  'cases:Status': '',
  'cases:What that means': '',
  'AI fees': 'What the agent paid in AI fees to look into this. It comes out of the daily limit you set in Controls.',
  'cases:In short': '',
  // plain words 7, treasury
  'vault:* tokens': '',
  'vault:Biggest token': 'Your rule "No token too big" limits how large this can get.',
  'vault:Stablecoins': 'Tokens meant to stay worth one dollar, such as USDC. Your runway is paid from these.',
  'vault:Above * minimum': '',
  'vault:What your treasury is made of': 'Red marks any part of a token that is over your limit.',
  'vault:Your treasury every few hours since yesterday': 'Select a time to see what your treasury held then.',
  'vault:One price only': 'Mandate usually compares two prices. Only one was available, so this value is less certain.',
  'vault:Within your limits': 'This token breaks none of your rules.',
  'vault:Price on Solana': "The token's price where it trades on Solana.",
  'vault:Price on exchanges': "The token's price across big exchanges, from CoinGecko.",
  'vault:Can sell before the price drops 2%': '',
  'vault:Can sell before price moves 2%': '',
  'vault:Who can make more': 'Who can make more of this token. If more is made, yours can be worth less.',
  'vault:Who can freeze it': 'Who can lock this token in your treasury so you cannot move or sell it.',
  'vault:Your rules that use it': 'Select a rule to see it on Home.',
  'vault:Your rules on this treasury': 'Your rules and where each one stands now.',
  'vault:Checked on Solana': 'When Mandate last looked up on Solana what this person may do.',
  'Where the numbers come from': 'Balances come from Solana and prices from CoinGecko. Select any dotted number to see its source.',
  // plain words 8, track record (the core grades a fix by whether the rule is within its limit at 7 and 30 days)
  'record:After 7 days': 'Was the rule within its limit a week after the fix?',
  'record:After 30 days': 'Was the rule within its limit a month after the fix?',
  'record:What was done': '',
  'record:In numbers': '',
  'record:How Mandate decides if a fix was good': 'A fix is good if the rule is within its limit 7 and 30 days later. Mandate also shows where the rule would be if nobody had acted.',
  'record:Had nobody acted': 'Where the rule would be with no fix, using the same prices.',
  'record:Reading at * days': 'Where the rule was this many days after the fix.',
  'record:Number at * days': 'Where the rule was this many days after the fix.',
  'record:Result at * days': 'Whether the rule was within its limit this many days after the fix.',
  'record:* of the treasury apart': 'How far apart the fix and doing nothing ended up, as a share of your treasury.',
  'record:due *': 'Mandate looks at this fix again on this date.',
  'record:Practice run: *': 'A real day from the past, played again to see what the agent would choose. No money is involved.',
  'record:What happened': 'Where the rule was afterwards.',
  'record:What happened, * days on': 'Where each choice would have left the rule a week later.',
  'record:with the fix': "The rule's number after the fix was carried out.",
  'record:doing nothing': 'Where the rule would be if nobody had acted.',
  'record:Reading': 'Where the rule would have been a week later with this sale.',
  // HANDOFF 5 Dec, Tools and checks (v3.1): no "reading" for a number
  'Your limit*': 'The number your team set. If the rule stays past it for 3 checks in a row, it is broken.',
  'Limit *': 'The number your team set. If the rule stays past it for 3 checks in a row, it is broken.',
  'mandate:Limit (no less than)': 'The lowest this number may go.',
  'record:How a result is judged': 'A week and a month after a fix, Mandate compares where the rule was with where it would be if nobody had acted. It uses the same prices.',
  // "today" is off the term list (and wrong on sample data): the spend and the timeline say since 00:00 UTC
  'mandate:What Mandate did': 'What Mandate and the agent have done since 00:00 UTC. The newest is first.',
  'controls:Spent since 00:00 UTC': 'The agent pays AI fees when it looks into a problem. This is not money from your treasury.',
  // operator rule (34dabb7): never claim the key is allowed to propose only; Mandate only ever proposes
  'Who can sign': 'These people can approve a fix in Squads. The agent is listed too. Mandate only ever proposes; a person approves in Squads.',
  'controls:May do': "What Squads lets the agent's key do. Mandate only uses the key to propose a fix, whatever Squads allows.",
  'controls:Allowed in Squads': "What Squads lets the agent's key do. Mandate only uses the key to propose a fix, whatever Squads allows.",
  // Plain words 9, controls
  'controls:Running': '',
  'controls:Slows down at *': 'From this amount the agent looks into things less often, so it does not run out before 00:00 UTC.',
  'controls:Stops': 'At your daily limit the agent turns off until 00:00 UTC. Mandate still checks your rules every hour.',
  'controls:Stops at *': 'At your daily limit the agent turns off until 00:00 UTC. Mandate still checks your rules every hour.',
  'controls:* used, resets *': 'How much price data Mandate has looked up for you since 00:00 UTC. Every team on Mandate shares one daily allowance.',
  // operator rule: not "may propose a fix and nothing else"
  'controls:Key address': "The public address of the agent's key. Mandate only ever proposes; a person approves in Squads.",
  "controls:The agent's key": "The public address of the agent's key. Mandate only ever proposes; a person approves in Squads.",
  'controls:Last read from Solana': 'When Mandate last looked up on Solana what the key may do.',
  'controls:Checked on Solana': 'When Mandate last looked up on Solana what the key may do.',
  'controls:Read': '',
  'controls:You': '',
  'controls:What the agent can do': '',
  'controls:What Stop everything does': '',
  // Plain words 10, closer looks
  'reviews:Why, as the agent wrote it': "The agent's reason in its own words. It may only talk about prices, how easily the token can be sold and who holds it.",
  'reviews:Next closer look': 'The agent also looks sooner if a price moves fast.',
  'reviews:Cost today': 'AI fees for the closer looks since 00:00 UTC. They come out of your daily limit in Controls.',
  'reviews:Cost of this closer look': 'AI fees for this closer look. They come out of your daily limit in Controls.',
  'reviews:Why it ran': 'Most closer looks run on a schedule. One can start early if a price moves fast, or when a member asks for it.',
  'reviews:Closer looks today': '',
  'reviews:Closer looks': '',
  'reviews:Later today': '',
  'reviews:early': '',
  'reviews:Started': '',
  // Plain words 11, account: the label "Sessions" became "Where you are signed in"
  'account:Where you are signed in': 'Browsers where this wallet is signed in now. Sign out any you do not know.',
  // Plain words, help marks to remove without a table row: each repeats its label or the text beside it (rule 6).
  // Problem statuses only on the problems list, where "What that means" sits beside them.
  Token: '', Account: '', Change: '', When: '', Who: '', Found: '', Stablecoin: '',
  'cases:Fix waiting': '', 'cases:Signed': '', 'cases:Back within limit': '', 'cases:Declined': '', 'cases:Fixed': '',
  'cases:Rejected': '', 'cases:Fixed itself': '', 'cases:Failed a check': '', 'cases:Held': '',
  'proposal:What': '', 'proposal:Read from': '', 'proposal:Your limit': '', 'proposal:Proposed *': '', 'proposal:Checked *': '',
  'proposal:The fix at *': '', 'proposal:Sale, in dollars': '',
  'record:7 days': '', 'record:30 days': '', 'record:No sale': '', 'record:Decisions': '',
  'vault:Share': '', 'vault:Held': '', 'vault:Value': '', 'vault:Address': '', 'vault:Change, 24 hours': '', 'vault:Pools': '',
  'vault:* · $*': '', 'vault:Now, *': '',
  'account:Wallet': '', 'account:Kept': '', 'account:Never held': '', 'account:Settings': '', 'account:This one': '',
  'account:All rules hold': ''
};

/** Words in the designer's copy that the screens now say differently, applied to every help sentence in order:
 *  the screens call the agent's claims "findings" (review 1, row 53: "What it found"), and "where it comes from"
 *  replaces "stored answer" (term list). */
export const HELP_WORDS: [RegExp, string][] = [
  [/\bstored answers?\b/g, 'what the source said'],
  [/\ba stored source\b/g, 'a source Mandate kept'],
  [/\bclaims\b/g, 'findings'],
  [/\bclaim\b/g, 'finding'],
  // bug 7: one phrase for a reading on the right side of its limit, "within"
  [/\binside (its|the|your)\b/g, 'within $1'],
  // PRODUCT-VOICE 1: "number", never "figure", to the reader
  [/\bfigures\b/g, 'numbers'],
  [/\bfigure\b/g, 'number']
];

/** The help bubble's own words (HANDOFF 5 Dec, item 8): its link to the term list reads "In All terms:". */
export const HELP_UI = { about: 'What this means:', glossary: 'In All terms:' } as const;

/** Glossary entries replaced, keyed by the term in help.ts. null removes the entry. */
export const GLOSSARY_REPLACED: Record<string, { term: string; def: string } | null> = {
  'Check-up': { term: 'Check-up', def: 'A free, one-time look at any Squads or wallet. It covers who must sign, where the money is, how long it lasts and two bad market days. You do not sign in.' },
  'Signing setup': { term: 'Who must sign', def: 'How many of your signers must approve before money moves, and how long the wait is after they do.' },
  'Time lock': { term: 'Waiting time', def: 'A set wait between the last signature and the money moving. It gives you time to cancel a mistake.' },
  Limit: { term: 'Limit', def: 'The number in a rule. For example "at most 40%" or "at least 9 months".' },
  'Holds, Broken, Could not check': { term: 'Within limit, Broken, Could not check', def: 'What the last hourly check found. "Broken" means outside its limit on 3 checks in a row. "Could not check" always comes with the reason.' },
  // "today" is off the term list
  Treasury: { term: 'Treasury', def: "Everything your team's Squads holds, at the latest prices." },
  'Market depth': { term: 'How much can be sold', def: 'The amount of a token you can sell before its price drops 2%. Mandate works it out from CoinGecko data.' },
  'Closer look': { term: 'Closer look', def: 'A few times a day the agent goes over your whole treasury, token by token. This is on top of the hourly checks.' },
  // the four checks the core runs (guard: inner_inspection, simulation, price_check, outer_inspection), named as on the fix page
  'Safety checks': { term: 'Safety checks', def: 'Four checks Mandate runs just before it proposes a fix. The sale does only what it says. It was tried out first. The two prices agree. Nothing extra was added.' },
  'Doing nothing': { term: 'Doing nothing', def: 'Where the rule would be if nobody had acted, using the same prices. Mandate compares every fix with this.' },
  // "replayed" is off the term list
  'Practice run': { term: 'Practice run', def: 'A real day from the past, played again with CoinGecko prices to see what the agent would have chosen. No money is involved.' },
  'Stop everything': { term: 'Stop everything', def: 'One button that turns off checks, the agent and new fixes at once. A fix already in Squads stays there, and your signers can still approve or reject it.' }
};

/** Glossary entries the copy file does not have yet (HANDOFF 5 Dec: the personal analyst's words). */
export const GLOSSARY_ADDED: { term: string; def: string }[] = [
  { term: 'Note', def: 'What Mandate writes about one coin: its call, the case for and against, and the conditions that would prove it wrong.' },
  { term: 'Call', def: 'Where Mandate says a coin will end the next 7 days against SOL. It is more than 5 points ahead, more than 5 points behind, or within 5 points.' },
  { term: 'Condition', def: 'A warning sign written into a note, with a limit. Mandate checks it once a day. If it goes past its limit, it is broken.' },
  { term: 'Fingerprint', def: 'A short code made from a note and saved on Solana. If one letter of the note changed, the code would not match, so nobody can change it later.' },
  { term: 'Record', def: 'Every note Mandate has written since 5 December 2026, and whether each call was right 7 days later. Nothing on it is older than that.' },
  { term: 'Watch set', def: 'The 60 largest coins that started on Solana, on CoinGecko on 5 December 2026. Stablecoins, wrapped, bridged and staked coins, and tokenized stocks and metals are left out. Each coin kept has at least $50,000 in Solana pools. Mandate writes a note on each, so its record does not depend on coins it picked. The rule is on the Record.' },
  { term: 'Prepared sale', def: 'A sale Mandate works out for you when a condition breaks. Mandate only ever prepares; you sign in your own wallet.' }
];

export function voiced(key: string, text: string): string {
  if (key in HELP_REPLACED) return HELP_REPLACED[key];
  return HELP_WORDS.reduce((t, [re, to]) => t.replace(re, to), text);
}
