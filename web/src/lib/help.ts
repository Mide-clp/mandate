/* The copy file for help marks, ported as data from the designer's docs/design/prototype/help.js (keep the same keys so
   the designer's checks map). One plain sentence per label, what it means for you, and the glossary word where one
   exists. Keys are the label exactly as shown; a key with * matches live figures ("Now *" matches "Now 52.0%").
   A label with no key gets no mark. Page keys override common keys. Do not edit by hand: re-port from help.js.
   316 sentences, 22 glossary words. */
export type HelpItem = { say: string; term?: string };
export const helpUi = {"about":"What this means:","glossary":"In the glossary:"} as const;
export const glossary: { term: string; def: string }[] = [
 {
  "term": "Check-up",
  "def": "A one-off report on any Squads or wallet: signing setup, money, runway and two market days. Public, no sign-in."
 },
 {
  "term": "Signing setup",
  "def": "How your Squads is set to approve: signatures needed, spare signers, time lock and who can change the signers."
 },
 {
  "term": "Time lock",
  "def": "A wait between the last signature and the money moving, so a bad approval can be cancelled in time."
 },
 {
  "term": "Solana security standard",
  "def": "The Solana Operational Security Standard: published guidance on how many signatures a Squads of each size needs."
 },
 {
  "term": "Rule",
  "def": "One sentence your team agreed, with a limit, such as \"No single token is more than 40% of the treasury.\""
 },
 {
  "term": "Limit",
  "def": "The number in a rule that the reading must stay on the right side of: at most 40%, or at least 25%."
 },
 {
  "term": "Holds, Broken, Could not check",
  "def": "What the last hourly check found for a rule. Broken means outside its limit on 3 checks in a row; Could not check always says why."
 },
 {
  "term": "Problem",
  "def": "A broken rule Mandate is dealing with. It goes Found, Looked into, Fix waiting, Signed, Back within limit."
 },
 {
  "term": "Fix to sign",
  "def": "A fix the agent proposed in your Squads. Your signers approve or reject it in Squads, not in Mandate."
 },
 {
  "term": "Signature",
  "def": "A signer approving a fix in Squads with their own wallet. Mandate and the agent can never sign."
 },
 {
  "term": "2 of 3",
  "def": "2 of your 3 signers must sign before money moves."
 },
 {
  "term": "Squads",
  "def": "The shared account your team already uses. Your treasury lives there, and signing happens there."
 },
 {
  "term": "Treasury",
  "def": "Everything your team's Squads holds, valued at market prices."
 },
 {
  "term": "Stablecoin",
  "def": "A token meant to stay worth one dollar, such as USDC."
 },
 {
  "term": "Market depth",
  "def": "How much of a token can be sold before its price moves 2%. Mandate reads it from CoinGecko's pool data."
 },
 {
  "term": "The agent",
  "def": "The part of Mandate that looks into a problem and proposes a fix. It can never sign or move money."
 },
 {
  "term": "Closer look",
  "def": "The agent reviewing your whole treasury a few times a day, beyond the hourly checks. The page \"The agent's rounds\" lists them."
 },
 {
  "term": "Safety checks",
  "def": "Four checks Mandate runs just before proposing a fix. The problem is still there, prices agree, it is within your limits, and it does exactly what it says."
 },
 {
  "term": "Track record",
  "def": "How each past fix turned out after 7 and 30 days, against doing nothing."
 },
 {
  "term": "Doing nothing",
  "def": "What the rule would have read had nobody acted, from the same prices. Every fix is compared with it."
 },
 {
  "term": "Practice run",
  "def": "A past market, put through the agent again on CoinGecko prices, to see what it would have chosen. Not your money."
 },
 {
  "term": "Stop everything",
  "def": "Turns off checks, the agent and new fixes at once. A fix already in Squads stays, and your signers can still act on it."
 }
];
export const help: Record<string, HelpItem> = {
 "Rule": {
  "say": "The rule your team agreed. Select it to see its history.",
  "term": "Rule"
 },
 "Now": {
  "say": "Where this stood at the last hourly check.",
  "term": "Rule"
 },
 "Limit": {
  "say": "The line your team set. Past it, the rule is broken.",
  "term": "Limit"
 },
 "Last 7 days": {
  "say": "The rule's hourly readings for a week. The dashed line is your limit; red dots are readings outside it.",
  "term": "Limit"
 },
 "Status": {
  "say": "Whether the rule holds right now, in a word.",
  "term": "Holds, Broken, Could not check"
 },
 "Checked": {
  "say": "When Mandate last checked this rule. Checks run every hour."
 },
 "Holds*": {
  "say": "The rule is inside its limit. Nothing needs you.",
  "term": "Holds, Broken, Could not check"
 },
 "Broken*": {
  "say": "The rule is outside its limit. After 3 checks in a row it becomes a problem the agent looks into.",
  "term": "Holds, Broken, Could not check"
 },
 "Could not check": {
  "say": "Mandate could not read the numbers this rule needs, so it neither holds nor breaks. The reason is shown beside it.",
  "term": "Holds, Broken, Could not check"
 },
 "* is broken": {
  "say": "This rule has been outside its limit for 3 hourly checks in a row, so Mandate treats it as a problem.",
  "term": "Problem"
 },
 "Now *": {
  "say": "Where the rule or share stands at the last check."
 },
 "After *": {
  "say": "Where it would stand once the fix is carried out."
 },
 "Your limit*": {
  "say": "The limit in your rule. Readings past this line break it.",
  "term": "Limit"
 },
 "Limit *": {
  "say": "The limit in your rule. Readings past this line break it.",
  "term": "Limit"
 },
 "The fix": {
  "say": "What the agent proposes to bring the rule back within its limit. Nothing happens until your signers sign it in Squads.",
  "term": "Fix to sign"
 },
 "Fix to sign": {
  "say": "A fix the agent proposed in your Squads. It moves no money until enough of your signers approve it.",
  "term": "Fix to sign"
 },
 "Who can sign": {
  "say": "The people who can approve fixes in your Squads treasury, and the agent, which can only propose.",
  "term": "2 of 3"
 },
 "Signatures": {
  "say": "How many of your signers have signed this fix, out of how many it needs.",
  "term": "Signature"
 },
 "Signatures *": {
  "say": "How many of your signers have signed this fix, out of how many it needs.",
  "term": "Signature"
 },
 "Signatures in Squads": {
  "say": "Signing happens in Squads with your own wallet, never in Mandate.",
  "term": "Signature"
 },
 "Waiting for a signature": {
  "say": "The fix is in Squads and needs one or more of your signers before it can be carried out.",
  "term": "Fix to sign"
 },
 "Waiting for * more signature": {
  "say": "The fix is in Squads and needs this many more of your signers.",
  "term": "Signature"
 },
 "Waiting * of *": {
  "say": "Signatures so far, out of how many the fix needs.",
  "term": "Signature"
 },
 "Can propose only": {
  "say": "The agent can put a fix in Squads but can never approve or carry one out.",
  "term": "The agent"
 },
 "Can only propose": {
  "say": "The agent can put a fix in Squads but can never approve or carry one out.",
  "term": "The agent"
 },
 "Safety checks": {
  "say": "Four checks Mandate ran just before posting the fix. A fix is only posted if all four pass.",
  "term": "Safety checks"
 },
 "Passed": {
  "say": "This safety check found nothing wrong just before the fix was posted.",
  "term": "Safety checks"
 },
 "Problem": {
  "say": "A rule that read outside its limit on 3 checks in a row, named by that rule.",
  "term": "Problem"
 },
 "Stage reached": {
  "say": "How far the problem got: Found, Looked into, Fix waiting, Signed, Back within limit.",
  "term": "Problem"
 },
 "Where this problem is": {
  "say": "The five stages every problem goes through, and where this one stands.",
  "term": "Problem"
 },
 "Found": {
  "say": "Mandate saw the rule outside its limit on 3 checks in a row.",
  "term": "Problem"
 },
 "Looked into": {
  "say": "The agent checked prices, how easily the token can be sold and who holds it, and worked out a fix.",
  "term": "Problem"
 },
 "Fix waiting": {
  "say": "A fix is in Squads, waiting for your signers. The agent stops here.",
  "term": "Fix to sign"
 },
 "Signed": {
  "say": "Your signers signed the fix and carried it out in Squads.",
  "term": "Signature"
 },
 "Back within limit": {
  "say": "The next check found the rule inside its limit again.",
  "term": "Problem"
 },
 "Declined": {
  "say": "The agent chose not to propose a fix, usually because the data was too old or a sale would break another rule.",
  "term": "Problem"
 },
 "Fixed": {
  "say": "Your signers carried out the fix and the rule came back within its limit.",
  "term": "Problem"
 },
 "Fixed itself": {
  "say": "The rule came back within its limit before the agent looked into it. Nothing was spent.",
  "term": "Problem"
 },
 "Rejected": {
  "say": "Your signers turned the fix down in Squads. Nothing moved.",
  "term": "Fix to sign"
 },
 "Failed a check": {
  "say": "A safety check failed just before posting, so no fix was posted.",
  "term": "Safety checks"
 },
 "Held": {
  "say": "The agent stopped before proposing because numbers in its note had no source.",
  "term": "Problem"
 },
 "AI cost": {
  "say": "What the agent's AI work on this cost. It counts against the daily spending limit in Controls."
 },
 "The agent's note": {
  "say": "The agent's written reasoning. Every number in it is checked against a stored source.",
  "term": "The agent"
 },
 "Numbers checked": {
  "say": "Every number in the note matched a stored source, so the note could be used.",
  "term": "The agent"
 },
 "Stands": {
  "say": "The doubter argued against this claim and it held up.",
  "term": "The agent"
 },
 "Weakened": {
  "say": "The doubter found a real doubt in this claim, so it counts for less.",
  "term": "The agent"
 },
 "Thrown out": {
  "say": "The doubter showed this claim was wrong or had no source, so it was not used.",
  "term": "The agent"
 },
 "Running": {
  "say": "This part is on and working."
 },
 "Where the numbers come from": {
  "say": "Balances are read from Solana and prices from CoinGecko. Select any dotted number to see what its source said."
 },
 "Where this came from": {
  "say": "The sources behind this fix. Select any dotted number to see what its source said."
 },
 "Stablecoin": {
  "say": "A token meant to stay worth one dollar.",
  "term": "Stablecoin"
 },
 "Who changed what": {
  "say": "Every change to the agent's switches and limits, with who made it and when."
 },
 "What the agent can do": {
  "say": "What the agent is allowed to do for your team. It can never sign or move money.",
  "term": "The agent"
 },
 "What Stop everything does": {
  "say": "What happens when anyone presses Stop: everything Mandate runs is turned off at once.",
  "term": "Stop everything"
 },
 "Next": {
  "say": "The one thing that moves this forward, and who does it."
 },
 "Why": {
  "say": "The reasons for the fix, each with the number behind it."
 },
 "Token": {
  "say": "Which token the transaction moves."
 },
 "Account": {
  "say": "The account in your treasury that the transaction changes."
 },
 "Change": {
  "say": "How much the transaction adds to or takes from that account."
 },
 "When": {
  "say": "When it happened. Times are UTC."
 },
 "Who": {
  "say": "Who did it: a person on your team, the agent, or Mandate itself."
 }
};
export const helpPages: Record<string, Record<string, HelpItem>> = {
 "index": {
  "Squads or wallet address": {
   "say": "The public address of your Squads, its treasury, or any wallet. Mandate reads it; it never needs a key.",
   "term": "Squads"
  },
  "A sample check-up: *": {
   "say": "A finished check-up of the example team, so you can see the answer before pasting your own.",
   "term": "Check-up"
  },
  "Needs work": {
   "say": "This part falls short of the standard or of what Mandate suggests. Open it to see why.",
   "term": "Check-up"
  },
  "Good": {
   "say": "This part meets the standard or what Mandate suggests.",
   "term": "Check-up"
  },
  "2 market days": {
   "say": "Two named bad days in the market, put through the holdings at the check-up.",
   "term": "Check-up"
  },
  "After the check-up: Watch this for us": {
   "say": "What happens if you ask Mandate to keep checking: sign in, choose rules, add the agent's key.",
   "term": "Rule"
  },
  "What the agent can and cannot do": {
   "say": "The agent can read and propose. It can never sign, move money or change your rules.",
   "term": "The agent"
  },
  "Can": {
   "say": "The agent is allowed to do this.",
   "term": "The agent"
  },
  "Never": {
   "say": "The agent can never do this, whatever it writes.",
   "term": "The agent"
  }
 },
 "checkup": {
  "The check-up in four lines": {
   "say": "Each part graded on its own. Select a line to jump to why.",
   "term": "Check-up"
  },
  "Needs work": {
   "say": "This part falls short of the standard or of what Mandate suggests.",
   "term": "Check-up"
  },
  "Good": {
   "say": "This part meets the standard or what Mandate suggests.",
   "term": "Check-up"
  },
  "Not graded": {
   "say": "A plain wallet has one key, so there is no signing setup to grade.",
   "term": "Signing setup"
  },
  "Not shown": {
   "say": "Solana does not show this, so Mandate cannot grade it. Ask your signers.",
   "term": "Signing setup"
  },
  "2 market days": {
   "say": "Two named bad days in the market, put through the holdings at the check-up."
  },
  "Ready to propose": {
   "say": "Sized and ready. The agent proposes it in your Squads once you add its key.",
   "term": "Fix to sign"
  },
  "You make it yourself": {
   "say": "Mandate proposes fixes only into a Squads. In a plain wallet you make the sale.",
   "term": "Squads"
  },
  "Signing setup": {
   "say": "Whether one or two stolen keys could empty this treasury, against the Solana security standard.",
   "term": "Signing setup"
  },
  "What to change in Squads": {
   "say": "Steps your signers take in Squads to meet the standard. Mandate never proposes them.",
   "term": "Signing setup"
  },
  "Money": {
   "say": "How much rests on one token, and how hard it would be to sell.",
   "term": "Market depth"
  },
  "Share of the treasury": {
   "say": "Each token's value as a part of the whole treasury.",
   "term": "Treasury"
  },
  "Share of the wallet": {
   "say": "Each token's value as a part of the whole wallet."
  },
  "Days to sell": {
   "say": "How long selling all of it would take without being more than a tenth of a day's trading.",
   "term": "Market depth"
  },
  "Runway": {
   "say": "How many months the stablecoins would pay for spending at the recent rate.",
   "term": "Stablecoin"
  },
  "Monthly spending": {
   "say": "What left over the last 90 days, apart from swaps, divided by 3."
  },
  "If this day happened again": {
   "say": "What these holdings would have lost on two of the worst days the market has had."
  },
  "Would have lost, with these holdings": {
   "say": "The loss from 00:00 UTC to each token's lowest hourly price that day."
  },
  "That day": {
   "say": "How far each token fell that day, from 00:00 UTC to its lowest hourly price."
  },
  "What it fixes": {
   "say": "The part of the check-up this sale brings back inside the suggested limit.",
   "term": "Limit"
  },
  "To have it proposed": {
   "say": "What has to happen before the agent can put this fix in your Squads.",
   "term": "Fix to sign"
  },
  "What Mandate is doing": {
   "say": "The reads behind the check-up, in order. Each part appears when its reads are done."
  }
 },
 "watch": {
  "Outside its limit": {
   "say": "This rule would already be outside its limit. If it stays there for 3 checks in a row, it is broken.",
   "term": "Limit"
  },
  "Within limit": {
   "say": "Nothing needs you. The rule is inside its limit today.",
   "term": "Within limit, Broken, Could not check"
  },
  "Could not check": {
   "say": "Mandate cannot get the numbers for this rule yet, and says so on every check.",
   "term": "Within limit, Broken, Could not check"
  },
  "Rules": {
   "say": "The rules Mandate now checks every hour.",
   "term": "Rule"
  },
  "Outside its limit now": {
   "say": "These rules are already outside their limits. If they stay there for 3 checks in a row, they are broken.",
   "term": "Limit"
  },
  "Fixes": {
   "say": "Where the agent's fixes go: into your Squads, for your signers to approve or reject.",
   "term": "Fix to sign"
  }
 },
 "mandate": {
  "What the agent did today": {
   "say": "Everything the agent checked, wrote or proposed today, newest first.",
   "term": "The agent"
  },
  "Limit (no more than)": {
   "say": "The highest the reading may go before the rule breaks.",
   "term": "Limit"
  },
  "Limit (no less than)": {
   "say": "The lowest the reading may go before the rule breaks.",
   "term": "Limit"
  },
  "Counts as broken after": {
   "say": "How many checks in a row outside the limit make a problem. One odd reading is not enough.",
   "term": "Problem"
  },
  "Last checked": {
   "say": "When Mandate last read this rule. Checks run every hour."
  },
  "Rules are what the agent checks every hour.": {
   "say": "A rule is a sentence with a limit. You choose them; Mandate checks them hourly.",
   "term": "Rule"
  },
  "Getting started": {
   "say": "What is done and what is left before Mandate starts checking."
  },
  "Now, *": {
   "say": "This rule's reading at the last check."
  },
  "18 months": {
   "say": "The end of the bar's scale, in months of spending."
  },
  "14 days": {
   "say": "The end of the bar's scale, in days to sell."
  }
 },
 "vault": {
  "Share": {
   "say": "This token's part of the whole treasury. Your rules limit it.",
   "term": "Limit"
  },
  "The same bar, every few hours since yesterday": {
   "say": "How the treasury's make-up changed since yesterday. Select a time to see it then.",
   "term": "Treasury"
  },
  "Signed in to Mandate": {
   "say": "When this person last signed in to Mandate. Signing in is not signing a fix."
  },
  "In your treasury": {
   "say": "The value of everything your Squads holds, at CoinGecko prices.",
   "term": "Treasury"
  },
  "Biggest token": {
   "say": "The token that makes up the largest share of your treasury.",
   "term": "Treasury"
  },
  "Stablecoins": {
   "say": "How much of the treasury is in tokens meant to stay at one dollar.",
   "term": "Stablecoin"
  },
  "What the treasury is made of": {
   "say": "Each token's share of the treasury as one bar. Red marks the part over your limit.",
   "term": "Limit"
  },
  "Your rules on this treasury": {
   "say": "Your rules and what each reads on the treasury now.",
   "term": "Rule"
  },
  "* tokens": {
   "say": "How many different tokens your Squads holds.",
   "term": "Treasury"
  },
  "Over your * limit": {
   "say": "This token is a bigger share of the treasury than your rule allows.",
   "term": "Limit"
  },
  "Above * minimum": {
   "say": "Stablecoins are above the least your rule asks for.",
   "term": "Limit"
  },
  "Inside your limits": {
   "say": "This token breaks none of your rules.",
   "term": "Rule"
  },
  "One price only": {
   "say": "Only one price source answered for this token, so its value is less certain."
  },
  "* · $*": {
   "say": "This token's share of the treasury and its value.",
   "term": "Treasury"
  },
  "*, limit *": {
   "say": "This token's share now, against the limit in your rule.",
   "term": "Limit"
  },
  "Your limit, *": {
   "say": "The limit in your rule, drawn across the bar.",
   "term": "Limit"
  },
  "Now, *": {
   "say": "The bar as it is at the last check."
  },
  "Trading pools": {
   "say": "The markets where this token trades, and how much each could absorb.",
   "term": "Market depth"
  },
  "Market price": {
   "say": "The token's price from CoinGecko. Mandate compares two prices and flags them if they disagree."
  },
  "Held": {
   "say": "How many of this token your treasury holds."
  },
  "Value": {
   "say": "What that holding is worth at the market price."
  },
  "Share of the treasury": {
   "say": "This token's value as a part of the whole treasury. Your rules limit it.",
   "term": "Limit"
  },
  "Change, 24 hours": {
   "say": "How much the price moved in the last day."
  },
  "Pools": {
   "say": "How many trading pools Mandate found for this token.",
   "term": "Market depth"
  },
  "Can sell before price moves 2%": {
   "say": "How much of this token could be sold before its price moves 2%.",
   "term": "Market depth"
  },
  "Traded, 24 hours": {
   "say": "How much of this token changed hands in the last day."
  },
  "Can be minted by": {
   "say": "Who can create more of this token. More supply can lower its price."
  },
  "Can be frozen by": {
   "say": "Who can freeze this token in your treasury so it cannot be moved."
  },
  "Your rules that use it": {
   "say": "The rules that read this token. Select one to open it on Home.",
   "term": "Rule"
  },
  "Address": {
   "say": "This signer's wallet address on Solana."
  },
  "Can propose": {
   "say": "Whether this person can put a fix in Squads for the signers to decide.",
   "term": "Squads"
  },
  "Can approve": {
   "say": "Whether this person can approve or reject a fix in Squads.",
   "term": "Signature"
  },
  "Can carry out": {
   "say": "Whether this person can carry out a fully signed fix, so the money moves.",
   "term": "Squads"
  },
  "Last signed in to Mandate": {
   "say": "When this person last opened Mandate."
  },
  "Checked on Solana": {
   "say": "When Mandate last read these permissions from Solana."
  }
 },
 "cases": {
  "How it closed": {
   "say": "How the problem finished: fixed, held, rejected or no fix proposed.",
   "term": "Problem"
  },
  "Status": {
   "say": "Where this problem stands now.",
   "term": "Problem"
  },
  "What that means": {
   "say": "The ending in plain words.",
   "term": "Problem"
  },
  "Found on": {
   "say": "The day each problem was found. Select one to open it.",
   "term": "Problem"
  },
  "How the * closed problems closed": {
   "say": "Every closed problem, grouped by how it closed.",
   "term": "Problem"
  },
  "In short": {
   "say": "The whole history of your problems in two sentences."
  },
  "Got to": {
   "say": "The furthest stage this problem reached.",
   "term": "Problem"
  },
  "Who acted": {
   "say": "The person who last signed, rejected or otherwise moved this problem on."
  }
 },
 "case": {
  "Sale": {
   "say": "A sale the agent weighed, from none to the largest your limits allow."
  },
  "* share after*": {
   "say": "Where the token's share would stand after each sale. The dashed line is your limit.",
   "term": "Limit"
  },
  "Sale, against what the market can absorb": {
   "say": "Each sale against how much the market can take before the price moves 2%.",
   "term": "Market depth"
  },
  "How sure the agent is": {
   "say": "The agent's confidence out of 100, after the doubter took points off for doubts.",
   "term": "The agent"
  },
  "Market checker *": {
   "say": "The claims about prices and how much the market can absorb.",
   "term": "The agent"
  },
  "Token checker *": {
   "say": "The claims about the token itself: its supply and its holders.",
   "term": "The agent"
  },
  "Market checker": {
   "say": "The part of the agent that reads prices and market depth.",
   "term": "The agent"
  },
  "Token checker": {
   "say": "The part of the agent that reads the token's supply and holders.",
   "term": "The agent"
  },
  "Doubter": {
   "say": "The part of the agent that argues against acting.",
   "term": "The agent"
  },
  "Note writer": {
   "say": "The part of the agent that writes the note from the claims that survived.",
   "term": "The agent"
  },
  "* of the time": {
   "say": "This part's share of the time the agent spent on the problem."
  },
  "Chosen": {
   "say": "The sale the agent proposed: the smallest that brings the rule back within its limit.",
   "term": "Fix to sign"
  },
  "Not chosen": {
   "say": "A sale the agent weighed and did not propose. Why is shown with it."
  }
 },
 "proposal": {
  "You sell": {
   "say": "What leaves your treasury if the fix is carried out.",
   "term": "Fix to sign"
  },
  "You get at least": {
   "say": "The least the sale must return, or nothing moves.",
   "term": "Fix to sign"
  },
  "If nobody signs": {
   "say": "What happens if your signers do nothing: no money moves and the rule stays broken.",
   "term": "Fix to sign"
  },
  "Expires": {
   "say": "After this time the fix can no longer be signed. The agent may propose again.",
   "term": "Fix to sign"
  },
  "What happened so far": {
   "say": "Every step of this fix, from the check that found the problem to the latest signature."
  },
  "What moves if this is signed, tested at *": {
   "say": "Exactly what would leave and reach your treasury, from a test run just before proposing.",
   "term": "Safety checks"
  },
  "Before you approve or reject": {
   "say": "What to know before you open Squads to approve or reject this fix.",
   "term": "Signature"
  },
  "Sale, in dollars": {
   "say": "The sale's value at current prices."
  },
  "Agent's cost to work it out": {
   "say": "What the agent's AI work on this fix cost."
  },
  "Proposed in Squads": {
   "say": "When the agent put the fix in Squads for your signers.",
   "term": "Squads"
  },
  "* share at *": {
   "say": "The share this check read just before posting. The problem had to still be there.",
   "term": "Safety checks"
  },
  "Your limit": {
   "say": "The limit in your rule.",
   "term": "Limit"
  },
  "* price, pools": {
   "say": "The token's price from trading pools. It must agree with the exchange price.",
   "term": "Safety checks"
  },
  "* price, exchanges": {
   "say": "The token's price from exchanges. It must agree with the pool price.",
   "term": "Safety checks"
  },
  "Sale, share of the treasury": {
   "say": "How much of the treasury this sale is. It must be under the largest sale you allow.",
   "term": "Safety checks"
  },
  "Largest sale you allow": {
   "say": "The most one fix may sell, set in Controls.",
   "term": "Safety checks"
  },
  "You get, in the test run": {
   "say": "What the sale returned when Mandate tested it just before posting.",
   "term": "Safety checks"
  },
  "You get, at least": {
   "say": "The least the sale must return, or nothing moves.",
   "term": "Fix to sign"
  },
  "Allowed *": {
   "say": "How far the two prices may differ before the check fails.",
   "term": "Safety checks"
  },
  "Cap *": {
   "say": "The largest sale one fix may make.",
   "term": "Safety checks"
  },
  "At least *": {
   "say": "The least the sale must return.",
   "term": "Fix to sign"
  },
  "Checked *": {
   "say": "When Mandate checked the problem was still there.",
   "term": "Safety checks"
  },
  "Proposed *": {
   "say": "When the agent put the fix in Squads for your signers.",
   "term": "Squads"
  },
  "Next: *": {
   "say": "What has to happen next for the fix to be carried out.",
   "term": "Signature"
  },
  "The fix at *": {
   "say": "The fix as it stood at this time."
  },
  "What": {
   "say": "What happened."
  },
  "Read from": {
   "say": "Where Mandate read this from: Solana or Squads."
  }
 },
 "record": {
  "Date": {
   "say": "When the fix was proposed."
  },
  "What was done": {
   "say": "What your signers did with the fix.",
   "term": "Fix to sign"
  },
  "After 7 days": {
   "say": "How the fix did a week later against doing nothing.",
   "term": "Doing nothing"
  },
  "After 30 days": {
   "say": "How the fix did a month later against doing nothing.",
   "term": "Doing nothing"
  },
  "In numbers": {
   "say": "How many fixes held up, in a few numbers.",
   "term": "Track record"
  },
  "How a result is judged": {
   "say": "A week and a month after a fix, Mandate compares the rule's reading with doing nothing, from the same prices.",
   "term": "Doing nothing"
  },
  "What was known then": {
   "say": "What the agent could see when it proposed, and nothing from later."
  },
  "What the agent proposed": {
   "say": "The fix the agent put in Squads, as your signers saw it.",
   "term": "Fix to sign"
  },
  "What happened": {
   "say": "What the rule read afterwards."
  },
  "What happened, * days on": {
   "say": "What each choice would have read a week later.",
   "term": "Practice run"
  },
  "Reading at * days": {
   "say": "What the rule read this many days after the fix."
  },
  "Had nobody acted": {
   "say": "What the rule would have read with no fix, from the same prices.",
   "term": "Doing nothing"
  },
  "Result at * days": {
   "say": "Good if the fix kept the rule closer to its limit than doing nothing.",
   "term": "Track record"
  },
  "with the fix": {
   "say": "The rule's reading after the fix was carried out.",
   "term": "Track record"
  },
  "doing nothing": {
   "say": "What the rule would have read had nobody acted.",
   "term": "Doing nothing"
  },
  "* of the treasury apart": {
   "say": "The gap between the fix and doing nothing, as a share of the treasury.",
   "term": "Doing nothing"
  },
  "7 days": {
   "say": "A week after the fix."
  },
  "30 days": {
   "say": "A month after the fix."
  },
  "due *": {
   "say": "This result is not in yet; it comes on this date."
  },
  "Practice run: *": {
   "say": "A past market, run again to test the agent. Not your money.",
   "term": "Practice run"
  },
  "Sale": {
   "say": "One of the sales the agent weighed, or no sale.",
   "term": "Practice run"
  },
  "Reading": {
   "say": "What the rule would have read a week later with this sale.",
   "term": "Practice run"
  },
  "Larger sale": {
   "say": "A sale bigger than needed, leaving room under the limit.",
   "term": "Practice run"
  },
  "Sale to the limit": {
   "say": "The smallest sale that brings the rule back inside its limit.",
   "term": "Practice run"
  },
  "No sale": {
   "say": "Doing nothing: no sale.",
   "term": "Doing nothing"
  },
  "What the agent chose": {
   "say": "Which of the three sales the agent picked, or none.",
   "term": "Practice run"
  },
  "Decisions": {
   "say": "Every decision on a fix: who made it and when."
  },
  "What was decided": {
   "say": "Signed, rejected, or left to expire.",
   "term": "Fix to sign"
  }
 },
 "controls": {
  "of * spent today": {
   "say": "What the agent's AI work has cost today, against your daily limit. It resets at 00:00 UTC."
  },
  "Slows down at *": {
   "say": "From here the agent checks less often, to stay inside your daily limit."
  },
  "Stops": {
   "say": "At your daily limit the agent turns off until 00:00 UTC. Hourly checks go on."
  },
  "Stops at *": {
   "say": "At your daily limit the agent turns off until 00:00 UTC. Hourly checks go on."
  },
  "* spent today": {
   "say": "What the agent has spent today."
  },
  "last problem cost *": {
   "say": "What looking into the last problem cost, for comparison."
  },
  "* proposed today": {
   "say": "How many fixes the agent has posted today."
  },
  "the fix waiting: *": {
   "say": "The size of the fix now in Squads, for comparison."
  },
  "* used, resets *": {
   "say": "Market data calls used today. The allowance is shared by every team on this service."
  },
  "Key address": {
   "say": "The agent's own key on Solana. It is a proposer in your Squads, nothing more.",
   "term": "The agent"
  },
  "Made by": {
   "say": "Who created the agent's key."
  },
  "Added in Squads": {
   "say": "When your team added the agent's key to Squads as a proposer.",
   "term": "Squads"
  },
  "Last read from Solana": {
   "say": "When Mandate last read on Solana what the key may do."
  },
  "Agent's key": {
   "say": "The key the agent uses to post fixes in Squads.",
   "term": "The agent"
  },
  "May do": {
   "say": "What Squads lets the agent's key do: propose only.",
   "term": "The agent"
  },
  "Read": {
   "say": "When this was last read from Solana."
  },
  "Allowed": {
   "say": "Squads lets the agent's key do this.",
   "term": "The agent"
  },
  "Not allowed": {
   "say": "Squads does not let the agent's key do this.",
   "term": "The agent"
  },
  "Can sign in Squads": {
   "say": "Whether this person can sign fixes in your Squads.",
   "term": "Signature"
  },
  "Gets messages": {
   "say": "Whether this person is told when a rule breaks or a fix is waiting."
  },
  "Last here": {
   "say": "When this person last opened Mandate."
  },
  "You": {
   "say": "This is you."
  }
 },
 "reviews": {
  "Decided": {
   "say": "What the closer look decided for this token.",
   "term": "Closer look"
  },
  "Why, as the agent wrote it": {
   "say": "The agent's own reason, with its numbers. It claims only what it checked: prices, how easily the token can be sold, and who holds it.",
   "term": "The agent"
  },
  "Now *": {
   "say": "The time now, on today's line of closer looks."
  },
  "Today's closer looks": {
   "say": "Each time today the agent looked over your whole treasury.",
   "term": "Closer look"
  },
  "Closer looks today": {
   "say": "How many closer looks the agent has run today.",
   "term": "Closer look"
  },
  "Found something": {
   "say": "How many closer looks today found something new.",
   "term": "Closer look"
  },
  "Cost today": {
   "say": "What today's closer looks cost in AI time."
  },
  "Next closer look": {
   "say": "When the agent looks again. It also looks sooner when something moves fast.",
   "term": "Closer look"
  },
  "What the agent can decide, for each token": {
   "say": "The five things a closer look can decide about a token, from nothing to do to proposing a fix.",
   "term": "The agent"
  },
  "* in the * closer look": {
   "say": "What this closer look found for this token.",
   "term": "Closer look"
  },
  "Numbers in the note": {
   "say": "The numbers behind the note, each with its source."
  },
  "Why this closer look started early": {
   "say": "What moved enough to start a closer look before its time.",
   "term": "Closer look"
  },
  "Started": {
   "say": "When this closer look began."
  },
  "Cost of this closer look": {
   "say": "What this closer look cost in AI time."
  },
  "Ran early": {
   "say": "Something moved fast, so this closer look started before its time.",
   "term": "Closer look"
  },
  "Ran early*": {
   "say": "Closer looks that started early because something moved fast.",
   "term": "Closer look"
  },
  "* fix proposed": {
   "say": "This closer look led to a fix in Squads.",
   "term": "Fix to sign"
  },
  "Later today": {
   "say": "Closer looks still to come today.",
   "term": "Closer look"
  },
  "Next *": {
   "say": "When the next closer look is due.",
   "term": "Closer look"
  },
  "early": {
   "say": "This closer look started early.",
   "term": "Closer look"
  },
  "* closer look": {
   "say": "One of today's closer looks. Select it to read what it found.",
   "term": "Closer look"
  },
  "Closer looks": {
   "say": "All the closer looks in this range.",
   "term": "Closer look"
  },
  "Found something new": {
   "say": "Closer looks that changed what the agent thinks about a token.",
   "term": "Closer look"
  },
  "Regular": {
   "say": "Closer looks that ran on time.",
   "term": "Closer look"
  },
  "* closer looks, * new": {
   "say": "That day's closer looks, and how many found something new.",
   "term": "Closer look"
  },
  "* early": {
   "say": "Closer looks that day that started early.",
   "term": "Closer look"
  }
 },
 "account": {
  "Sessions": {
   "say": "Browsers where this wallet is signed in now. Sign out any you do not know."
  },
  "Wallet": {
   "say": "The wallet you signed in with. Mandate never holds your keys."
  },
  "Your teams *": {
   "say": "The treasuries this wallet is a member of.",
   "term": "Treasury"
  },
  "What Mandate keeps about you": {
   "say": "The little Mandate stores about you, and what it never holds."
  },
  "Kept": {
   "say": "What Mandate stores about you."
  },
  "Never held": {
   "say": "What Mandate never has: your keys or your money."
  },
  "Settings": {
   "say": "Your own settings: messages and theme."
  },
  "1 problem": {
   "say": "This team has a rule outside its limit.",
   "term": "Problem"
  },
  "All rules hold": {
   "say": "Every rule in this team is inside its limit.",
   "term": "Holds, Broken, Could not check"
  },
  "This one": {
   "say": "The team you are looking at now."
  }
 },
 "admin": {
  "What this page never shows": {
   "say": "Team names, members and treasuries. Operators see only usage."
  },
  "What you can do here": {
   "say": "Pause checks for everyone, or suspend one team."
  },
  "Market data calls (CoinGecko API)": {
   "say": "Calls to CoinGecko by hour, shared by every team."
  },
  "Most calls waiting": {
   "say": "The team with the most calls queued this hour."
  },
  "Last error": {
   "say": "The last thing that failed, and when."
  },
  "Over the share": {
   "say": "This team used more than its share of the hour."
  },
  "Hourly share of today's limit*": {
   "say": "Each hour may use this many market data calls before calls wait."
  },
  "Hours to come": {
   "say": "Hours not yet used today."
  },
  "Loop": {
   "say": "One of the tasks Mandate runs on a schedule."
  },
  "Runs": {
   "say": "How often it ran in this range."
  },
  "Last run": {
   "say": "When it last ran."
  },
  "State": {
   "say": "Whether it is on time, idle, late or paused."
  },
  "Hourly checks": {
   "say": "The task that checks every team's rules each hour."
  },
  "Next run": {
   "say": "When it runs next."
  },
  "Took": {
   "say": "How long the last run took."
  },
  "Last runs": {
   "say": "The most recent runs and how long each took."
  },
  "On time": {
   "say": "It ran when it should."
  },
  "Idle": {
   "say": "It has nothing to do until it is next due."
  },
  "Team": {
   "say": "A team, shown only by number."
  },
  "Market data": {
   "say": "Market data calls this team used today."
  },
  "Chain reads": {
   "say": "Reads from Solana this team used today."
  },
  "AI": {
   "say": "What the agent cost this team today."
  },
  "Extra reads a day": {
   "say": "Calls this team may make beyond its hourly checks."
  },
  "Share of today's market data calls": {
   "say": "Each team's part of today's CoinGecko calls."
  },
  "Team T-*": {
   "say": "One team, shown only by number."
  },
  "Market data calls today": {
   "say": "CoinGecko calls this team used today."
  },
  "Chain reads today": {
   "say": "Solana reads this team used today."
  },
  "AI spend today": {
   "say": "What the agent cost this team today."
  },
  "Reporting only": {
   "say": "This team's agent has reached its spending limit and only reports."
  },
  "T-0* *%": {
   "say": "This team's share of today's market data calls."
  }
 },
 "guide": {
  "The check-up: what it reads": {
   "say": "The four parts of a check-up and where each number comes from.",
   "term": "Check-up"
  },
  "What it reads": {
   "say": "The numbers behind this part."
  },
  "From": {
   "say": "Solana for anything on your account; CoinGecko for prices and pools."
  },
  "After Watch this for us: when a rule breaks": {
   "say": "The five stages a problem goes through, from Found to Back within limit.",
   "term": "Problem"
  },
  "Act": {
   "say": "Something that can happen to your treasury."
  },
  "Mandate": {
   "say": "Whether Mandate or its agent can do it.",
   "term": "The agent"
  },
  "Your team": {
   "say": "Whether your team can do it.",
   "term": "Signature"
  },
  "What Mandate never does without you": {
   "say": "The acts only your team can do.",
   "term": "Signature"
  },
  "Where the data comes from": {
   "say": "Solana for your treasury and signers; CoinGecko for prices, pools and history."
  }
 }
};
