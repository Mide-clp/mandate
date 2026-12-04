# Mandate

A treasury guard for Squads teams. It checks your rules every hour and proposes fixes you sign. It can never move money itself.

![Mandate's front door: the example team's one problem, found and fixed. JUP was 47.1% of the treasury against a 40% limit; the agent proposed selling 19,315 JUP for at least 4,425 USDC; three signers signed in Squads; the check after read 40.0%.](assets/front-door.png)

## Run it

```sh
git clone <this repository> mandate && cd mandate
cp .env.example .env
docker compose up
```

Open http://localhost:8803 (`docker compose ps` shows `core` as healthy once it answers; to use another port, set `MANDATE_PORT` in `.env`, and wallet sign-in follows it). With no keys, Mandate shows sample data: a made-up team, Example Co-op, so you can try Mandate, with numbers dated 3 December 2026 and labelled as sample data on every page. Everything Mandate keeps lives in `./data`, so it survives `docker compose down` and rebuilds.

To watch your own treasury, put keys in `./data/keys`, one value per file, and sign in with a Solana wallet that can sign for your Squads. A key added while Mandate runs is used at once.

| File | What it is for |
| --- | --- |
| `coingecko_api_key` | CoinGecko Pro API key: live prices, pools and holders |
| `solana_rpc_url` | A Solana mainnet RPC address (without it, the public one) |
| `gemini_api_key` | Gemini API key: the agent looking into problems |

Keys kept in another folder can be named with `KEYS_DIR` in `.env`; that folder is mounted read-only, and the master key stays in `./data/keys`.

Mandate makes its own master key in the same folder on first start and notes it in the log. Keep that folder with your backups. Proposing fixes in Squads is off until you set `MANDATE_PROPOSE=on` in `.env`; until then the agent looks into problems and shows the fix it would propose.

The proposer's log starts with `bigint: Failed to load bindings, pure JS will be used`. That is expected: its packages are installed without running their install scripts, so a pure JavaScript fallback is used.

## What it does

1. **Your rules.** Your team writes its rules in plain sentences, each with a limit: "No single token is more than 40% of the treasury", "Stablecoins cover at least 9 months of spending". Mandate can suggest rules from what your treasury holds.
2. **Checked every hour.** Mandate reads your treasury from Solana, prices every token twice with CoinGecko (from its trading pools and from the wider market) and tests every rule. A rule outside its limit on 3 checks in a row is broken.
3. **Looked into.** For a broken rule, the agent checks prices, how easily the token can be sold and who holds it, and argues the case for doing nothing. Every number it writes opens where it came from. Mandate does not read news.
4. **A fix you sign.** Mandate works out how much to sell from what the market can take; the agent picks a size or proposes nothing. Four safety checks run again, then the agent proposes the fix in your Squads: "Sell 3,790,000 ORBT for at least 153,960 USDC". You approve or reject it in Squads. If nobody signs, nothing moves.
5. **You stay in charge.** Mandate only ever proposes; a person approves in Squads. The agent can never sign or move money. One switch, Stop everything, turns off checks, looking into problems and proposing at once. The agent's AI work has a daily spending limit.

Also: closer looks at the whole treasury a few times a day, a track record of how each fix turned out after 7 and 30 days, practice runs on past problems, and help on every column and heading.

## What is carried and what is new

Mandate is built on `crypto-research-harness`, a private research system by the same builder, through the shared `longtail-platform` tree. The lists below say which parts existed before 1 December 2026 and were moved and adapted, and which are new work for The Long Tail hackathon (AI Agents track).

### Carried from crypto-research-harness, adapted

| In Mandate | Came from the harness's |
| --- | --- |
| The agent looking into a problem: two checkers, a challenger, a written note | Deep dive: researchers, a contrarian, a synthesis |
| Every number opens where it came from | Evidence |
| Watching the agent work, step by step | AI session |
| Rules checked in code | Theses with conditions checked in code |
| Fixes wait for people | The lead agent's record of decisions |
| Stop everything and the controls | Controls and the kill switch |
| The agent's daily spending limit | Money and spending steps |
| Track record after 7 and 30 days | Retro |
| How sure the agent is | Scoring |
| Messages to members | Alerts |
| Surviving a restart mid-problem | The workflow engine's table shapes |
| Closer looks at the whole treasury | Meme Desk's head trader |
| Practice runs on past problems | Meme Desk's eval sets |
| Token safety (who can mint or freeze) | Token safety |
| How it works, with its drawing | The Guide (its opening drawing is new) |
| The app frame, sign-in and help marks | The platform shell, in Mandate's own design |

Also carried as plumbing: the Solana transaction codec and inspector, the HTTP client that keeps every answer, the agent loop, supervised loops and the design token build.

### New for the hackathon

| What | |
| --- | --- |
| Every CoinGecko answer kept | Each figure points at the answer it came from |
| Reading a Squads treasury | Balances, members and what the agent's key may do, from Solana |
| Two prices per token | From CoinGecko's pools and its market price, with disagreement shown |
| Treasury measures | Runway, the biggest token's share, days to sell |
| The hourly check | Every rule tested against the treasury, broken after 3 checks in a row |
| Sizing in code | How much to sell, worked out from pool depth, never by the AI |
| Number check | Every number in the agent's note matched to a kept figure |
| Safety checks | Four checks on a fix before the agent proposes it |
| Proposing in Squads | A swap through Jupiter inside a Squads proposal, or a transfer when no route fits |
| Suggested rules | Rules drafted from what the treasury holds |
| Sample data | The whole app runs with no keys, on an example team |
| Checks on sharp moves | A token moving 8% or more triggers a check straight away |
| Runs from a clean clone | `docker compose up` and nothing else |

Data by [CoinGecko API](https://www.coingecko.com/en/api). Balances, members and signatures from Solana.
