/* The copy file for help marks, ported as data from the designer's docs/design/prototype/help.js (keep the same keys so
   the designer's checks map). One plain sentence per label, what it means for you, and the glossary word where one
   exists. Keys are the label exactly as shown; a key with * matches live figures ("Now *" matches "Now 52.0%").
   A label with no key gets no mark. Page keys override common keys. Do not edit by hand: re-port from help.js.
   292 sentences, 18 glossary words. */
export type HelpItem = { say: string; term?: string };
export const helpUi = {"about":"What this means:","glossary":"In the glossary:"} as const;
export const glossary: { term: string; def: string }[] = [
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
  "def": "What the last hourly check found for a rule. Broken means outside its limit; Could not check always says why."
 },
 {
  "term": "Problem",
  "def": "A rule outside its limit on 3 checks in a row. It goes Found, Looked into, Fix waiting, Signed, Back within limit."
 },
 {
  "term": "Fix to sign",
  "def": "A proposal the agent posted in your Squads treasury. Your signers sign it in Squads, not in Mandate."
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
  "def": "The shared wallet your team already uses. Your treasury lives there, and signing happens there."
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
  "def": "The AI that looks into a problem and writes a fix. It can propose; it can never sign or move money."
 },
 {
  "term": "The agent's rounds",
  "def": "A closer look over your whole treasury, a few times a day, on top of the hourly checks."
 },
 {
  "term": "Safety checks",
  "def": "Four checks Mandate runs just before posting a fix: the problem is still there, prices agree, it is within your limits, and it does exactly what it says."
 },
 {
  "term": "Track record",
  "def": "How past fixes did against doing nothing, graded a week and a month later."
 },
 {
  "term": "Doing nothing",
  "def": "What the rule would have read had nobody acted, from the same prices. Every fix is graded against it."
 },
 {
  "term": "Practice run",
  "def": "A past market replayed from CoinGecko prices to see what the agent would have chosen. Not your money."
 },
 {
  "term": "Stop everything",
  "def": "Turns off checks, the agent and new fixes at once. A fix already in Squads stays, and your signers can still act on it."
 }
];
export const help: Record<string, HelpItem> = {
 "Rule": {
  "say": "The sentence your team agreed. Select a row to see its history and change it.",
  "term": "Rule"
 },
 "Now": {
  "say": "What the rule read at the last hourly check.",
  "term": "Rule"
 },
 "Limit": {
  "say": "Where the rule breaks: the reading must stay at or under (or at or over) this.",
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
  "say": "Mandate could not read the figures this rule needs, so it neither holds nor breaks. The reason is shown beside it.",
  "term": "Holds, Broken, Could not check"
 },
 "* is broken": {
  "say": "This rule is outside its limit and has been for 3 checks in a row, so it is a problem.",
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
 "The fix waiting for a signature": {
  "say": "A fix the agent posted in your Squads treasury. It moves no money until enough of your signers sign.",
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
 "Propose only": {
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
  "say": "The agent checked prices, liquidity and holders and worked out a fix.",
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
  "say": "The challenger argued against this claim and it held up.",
  "term": "The agent"
 },
 "Weakened": {
  "say": "The challenger found a real doubt in this claim, so it counts for less.",
  "term": "The agent"
 },
 "Thrown out": {
  "say": "The challenger showed this claim was wrong or had no source, so it was not used.",
  "term": "The agent"
 },
 "Running": {
  "say": "This part is on and working."
 },
 "Where the numbers come from": {
  "say": "Balances are read from Solana and prices from CoinGecko. Select any dotted figure to see the stored answer."
 },
 "Where this came from": {
  "say": "The sources behind this fix. Select any dotted figure to see the stored answer."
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
  "say": "The reasons for the fix, each with the figure behind it."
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
  "What the agent can and cannot do": {
   "say": "The agent can read and propose. It can never sign, move money or change your rules.",
   "term": "The agent"
  },
  "Connect your Squads in 4 steps": {
   "say": "What setting up takes: sign in, pick your Squads, choose rules, add the agent as a proposer.",
   "term": "Squads"
  },
  "Step * of *": {
   "say": "Where this example problem is in its story, from the rule breaking to the check after the fix.",
   "term": "Problem"
  },
  "The agent could": {
   "say": "What the agent did in this example.",
   "term": "The agent"
  },
  "It could not": {
   "say": "What the agent is never able to do, in this example or ever.",
   "term": "The agent"
  },
  "Prices and pools": {
   "say": "Read from CoinGecko: prices, and how much can be sold before the price moves.",
   "term": "Market depth"
  },
  "Treasury and signatures": {
   "say": "Read from Solana: what your Squads holds and who has signed.",
   "term": "Treasury"
  },
  "Fixes to sign": {
   "say": "The agent may post a fix in Squads. Only your signers can sign it.",
   "term": "Fix to sign"
  },
  "Done *": {
   "say": "The fix was carried out in Squads at this time.",
   "term": "Fix to sign"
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
  "0.0 mo": {
   "say": "The scale of the bar, in months of spending."
  },
  "9.0 mo": {
   "say": "Your limit on the scale, in months of spending.",
   "term": "Limit"
  },
  "18.0 mo": {
   "say": "The scale of the bar, in months of spending."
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
  "Signature": {
   "say": "Each signer's mark when they last signed in to Mandate.",
   "term": "Signature"
  },
  "Person": {
   "say": "A signer on your Squads treasury.",
   "term": "2 of 3"
  },
  "Last here": {
   "say": "When this person last opened Mandate."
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
  "Propose": {
   "say": "Whether this wallet can put a proposal in Squads.",
   "term": "Squads"
  },
  "Approve": {
   "say": "Whether this wallet can sign proposals in Squads.",
   "term": "Signature"
  },
  "Execute": {
   "say": "Whether this wallet can carry out a fully signed proposal.",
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
  "Ended": {
   "say": "How the problem finished.",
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
  "How the * ended problems ended": {
   "say": "Every finished problem, grouped by how it ended.",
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
  "Option": {
   "say": "A sale the agent weighed, from none to the largest your limits allow."
  },
  "* share after*": {
   "say": "Where the token's share would stand after each option. The dashed line is your limit.",
   "term": "Limit"
  },
  "Sale, against what the market can absorb": {
   "say": "Each option's sale against how much the market can take before the price moves 2%.",
   "term": "Market depth"
  },
  "How sure the agent is": {
   "say": "The agent's confidence out of 100, after the challenger took points off for doubts.",
   "term": "The agent"
  },
  "Market analyst *": {
   "say": "The claims about prices and how much the market can absorb.",
   "term": "The agent"
  },
  "Token analyst *": {
   "say": "The claims about the token itself: its supply and its holders.",
   "term": "The agent"
  },
  "Market analyst": {
   "say": "The part of the agent that reads prices and market depth.",
   "term": "The agent"
  },
  "Token analyst": {
   "say": "The part of the agent that reads the token's supply and holders.",
   "term": "The agent"
  },
  "Challenger": {
   "say": "The part of the agent whose job is to argue against acting.",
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
   "say": "An option the agent weighed and did not propose. Why is shown with it."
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
  "The transaction, as tested at *": {
   "say": "Exactly what the transaction would change, from a test run just before posting.",
   "term": "Safety checks"
  },
  "Before you sign": {
   "say": "What to know before you open Squads and sign.",
   "term": "Signature"
  },
  "Sale, in dollars": {
   "say": "The sale's value at current prices."
  },
  "Agent's cost to work it out": {
   "say": "What the agent's AI work on this fix cost."
  },
  "Sent to Squads": {
   "say": "When the fix was posted in Squads.",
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
  "Sent *": {
   "say": "When the fix was posted in Squads.",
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
   "say": "How many fixes held up, in a few figures.",
   "term": "Track record"
  },
  "How a grade is made": {
   "say": "A week and a month after a fix, Mandate compares the rule's reading with doing nothing, from the same prices.",
   "term": "Doing nothing"
  },
  "What was known then": {
   "say": "What the agent could see when it proposed, and nothing from later."
  },
  "What was advised": {
   "say": "What the agent proposed.",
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
  "Grade at * days": {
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
   "say": "This grade is not in yet; it comes on this date."
  },
  "Practice run: *": {
   "say": "A past market replayed to test the agent. Not your money.",
   "term": "Practice run"
  },
  "Plan": {
   "say": "One of the sales the agent weighed, or doing nothing.",
   "term": "Practice run"
  },
  "Reading": {
   "say": "What the rule would have read a week later with this plan.",
   "term": "Practice run"
  },
  "Nothing": {
   "say": "Doing nothing: no sale.",
   "term": "Doing nothing"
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
   "say": "Past this point the agent only checks and reports; it starts nothing new."
  },
  "Stops": {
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
  "Last read from the chain": {
   "say": "When Mandate last confirmed on Solana what the key may do."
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
  "Member": {
   "say": "A person on your team."
  },
  "Wallet": {
   "say": "Their wallet address on Solana."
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
   "say": "What the round decided for this token.",
   "term": "The agent's rounds"
  },
  "Why, as the agent wrote it": {
   "say": "The agent's own reason, with its figures. It claims only what it checked: prices, liquidity and holders.",
   "term": "The agent"
  },
  "Now *": {
   "say": "The time now, on today's line of rounds."
  },
  "Today's rounds": {
   "say": "Each time today the agent looked over your whole treasury.",
   "term": "The agent's rounds"
  },
  "Rounds today": {
   "say": "How many rounds the agent has run today.",
   "term": "The agent's rounds"
  },
  "Found something": {
   "say": "How many rounds today found something new.",
   "term": "The agent's rounds"
  },
  "Cost today": {
   "say": "What today's rounds cost in AI time."
  },
  "Next round": {
   "say": "When the agent looks again. It also looks sooner when something moves fast.",
   "term": "The agent's rounds"
  },
  "What the agent can decide, for each token": {
   "say": "The five things a round can decide about a token, from nothing to do to proposing a fix.",
   "term": "The agent"
  },
  "* in the * round": {
   "say": "What this round found for this token.",
   "term": "The agent's rounds"
  },
  "Numbers in the note": {
   "say": "The figures behind the note, each with its source."
  },
  "Why this round started early": {
   "say": "What moved enough to start a round before its time.",
   "term": "The agent's rounds"
  },
  "Started": {
   "say": "When this round began."
  },
  "Cost of this round": {
   "say": "What this round cost in AI time."
  },
  "Ran early": {
   "say": "Something moved fast, so this round started before its time.",
   "term": "The agent's rounds"
  },
  "Ran early*": {
   "say": "Rounds that started early because something moved fast.",
   "term": "The agent's rounds"
  },
  "* fix proposed": {
   "say": "This round led to a fix in Squads.",
   "term": "Fix to sign"
  },
  "Later today": {
   "say": "Rounds still to come today.",
   "term": "The agent's rounds"
  },
  "Next *": {
   "say": "When the next round is due.",
   "term": "The agent's rounds"
  },
  "early": {
   "say": "This round started early.",
   "term": "The agent's rounds"
  },
  "* round": {
   "say": "One of today's rounds. Select it to read what it found.",
   "term": "The agent's rounds"
  },
  "Rounds": {
   "say": "All the rounds in this range.",
   "term": "The agent's rounds"
  },
  "Found something new": {
   "say": "Rounds that changed what the agent thinks about a token.",
   "term": "The agent's rounds"
  },
  "Regular": {
   "say": "Rounds that ran on time.",
   "term": "The agent's rounds"
  },
  "* rounds, * new": {
   "say": "That day's rounds, and how many found something new.",
   "term": "The agent's rounds"
  },
  "* early": {
   "say": "Rounds that day that started early.",
   "term": "The agent's rounds"
  }
 },
 "account": {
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
   "say": "One of the jobs that runs on a schedule."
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
   "say": "The job that checks every team's rules each hour."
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
  "Part": {
   "say": "One of the nine parts of Mandate as you meet it."
  },
  "Kind": {
   "say": "What sort of part it is; each kind has one shape in the drawing."
  },
  "What it does for you": {
   "say": "The part in one sentence, from your side."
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
  "Every part": {
   "say": "All nine parts of the drawing, in one list."
  },
  "What Mandate never does without you": {
   "say": "The acts only your team can do.",
   "term": "Signature"
  },
  "Where the data comes from": {
   "say": "Solana for your treasury and signers; CoinGecko for prices, liquidity and holders."
  },
  "Words you will see": {
   "say": "The few words the app uses, in plain terms."
  },
  "Where to start": {
   "say": "The first screen to open."
  },
  "Parts list": {
   "say": "The parts of the drawing and their kinds."
  }
 }
};
