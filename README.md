# Mandate

Mandate checks a Squads multisig's holdings against the team's written treasury policy on a schedule, using CoinGecko data for every price, pool and holder figure. When a clause of the policy breaks, a small AI team investigates, code sizes a response and checks it, and the agent files a proposal in Squads for the human signers to approve or reject.

**Status:** planning, 2 Dec 2026. No code yet. The plan says plainly that the Must-have set (21.75 days) does not fit 3 to 15 Dec; see [Plan](docs/PLAN.md) section 1.

**Track:** AI Agents (The Long Tail hackathon, CoinGecko and Superteam).

## Who it serves

- **The operations lead at a Solana startup**, who signs for the team's vault and answers "how long is our runway?"
- **The treasury committee member at a DAO**, who has to approve or reject proposals and wants to check the numbers first.
- **The developer who runs the agent**, who needs to know what its key can do and how to stop it.

The agent's key can create proposals. It cannot approve or execute them. Funds move only when the multisig's own threshold is met.

## What is carried and what is new

Mandate is built on `crypto-research-harness`, a private research system by the same builder. The two lists below say which parts existed before 1 Dec and were moved and adapted, and which are new work for the hackathon. Files copied from the harness will be listed one by one in `COPIED.md`.

### Carried from crypto-research-harness

| Feature | Comes from the harness's |
| --- | --- |
| F19 Investigation team | Deep dive: researchers, a contrarian, a synthesis |
| F20 Every number opens its source | Evidence |
| F21 Watch the agent work | AI session |
| F22 Policy lines | Theses with conditions checked in code |
| F23 Proposals wait for people | Lead agent (the record's shape only) |
| F24 Ask about a holding | Ask Harness |
| F25 Approve before it spends | Sign-off before deep research |
| F26 You stay in charge | Controls and the kill switch |
| F27 What the agent costs | Money |
| F28 Which AI does what | Settings (the model policy only) |
| F29 Did the advice hold up | Retro |
| F30 How sure the memo is | Scoring |
| F31 Messages | Alerts |
| F32 Survives a restart | Workflow engine (the table shapes only) |
| F33 Decisions | Meme Desk's head trader (the journal) |
| F34 Calibration | Meme Desk's eval sets |
| F35 Token safety lines | Token safety |
| F36 Activity and Ops | Activity and System status |
| F37 Guide | The Guide; its opening drawing is new |
| F38 Words and sources | Meme Desk's About page |
| F39 App frame | Platform shell, in Mandate's own design language |

Also carried as plumbing: the Solana transaction codec and inspector, the HTTP client that stores every answer, the Agent SDK loop, sign-in, supervised loops and the design token build. All of it arrives through the shared `longtail-platform` tree.

### Built from 1 Dec

| Feature | What it is |
| --- | --- |
| F1 Stored CoinGecko answers | Every CoinGecko answer kept; every number points at one |
| F2 Vault reader | Reads a Squads vault, its members and the agent's permissions from Solana |
| F3 Two-price valuation | Values each holding from two CoinGecko endpoints and flags disagreement |
| F4 Treasury measures | Runway, largest position, days to exit |
| F5 Hourly check | Compares every clause with the vault on a schedule |
| F6 Treasury tools and memo | The ten tools the AI may use, and the memo it writes |
| F7 Sizing in code | Trade sizes worked out from pool depth, not by the AI |
| F8 Memo number check | Code matches every number in a memo to a stored fact |
| F9 Checks before filing | Four checks on a transaction before the agent signs |
| F10 Squads filing | The agent files a Squads v4 proposal with a key that can only propose |
| F11 Treasury screens | Policy, Vault, Proposals and Proposal |
| F12 Replay mode | Runs with no keys, on recorded data labelled as recorded |
| F13 Daily limits | An AI budget and a cap on proposals a day |
| F15 More measures | More kinds of clause |
| F16 Measured burn | Monthly spend measured from the vault instead of declared |
| F17 Wallet sign-in | Sign in with a signer's wallet |
| F18 Live triggers | Check at once on a sharp price move |

F14 was merged into F31 Messages. Priorities and estimates are in [Features](docs/FEATURES.md).

## Documents

- [Use cases](docs/USE-CASES.md): the people, ten use cases in their own words, and what Mandate is not.
- [Features](docs/FEATURES.md): F1 to F39, each starting with what you can do, with checks, endpoints, priority and estimate.
- [Guide](docs/GUIDE.md): every word and drawing of the in-app Guide, including the glossary.
- [Frames](docs/FRAMES.md): 59 drawn sheets (46 of screens, 13 plates) and the flow map. The drawings are in `docs/frames/`.
- [Design language](docs/DESIGN-LANGUAGE.md): Mandate's own type, colour, measures, marks and layout.
- [Harness picks](docs/HARNESS-PICKS.md): what is taken from the harness, file by file, and what is not.
- [Architecture](docs/ARCHITECTURE.md): services, repo layout, data model, routes, 16 pages, loops, secrets.
- [Plan](docs/PLAN.md): whether it fits, what to cut first, the thin path for 3 to 15 Dec, spikes, checklist, demo script, risks.

Data by [CoinGecko API](https://www.coingecko.com/en/api).
