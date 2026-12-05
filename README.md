# Mandate

An analyst that writes down what would prove it wrong, then keeps checking. For your wallet or your team's Squads.

## Run it

```sh
git clone <this repository> mandate && cd mandate
cp .env.example .env
docker compose up
```

Open http://localhost:8803 (`docker compose ps` shows `core` as healthy once it answers; to use another port, set `MANDATE_PORT` in `.env`, and wallet sign-in follows it). Until its keys are in place, every page shows one setup screen: it names the key files Mandate needs and where they go, and Mandate reads nothing from Solana or CoinGecko. Everything Mandate keeps lives in `./data`, so it survives `docker compose down` and rebuilds.

Put the keys in `./data/keys`, one value per file. The first three are needed; once they are all there Mandate starts within a few seconds, with no restart. Sign in with a Solana wallet to get daily checks on your own holdings, or to watch a Squads you can sign for.

| File | What it is for |
| --- | --- |
| `coingecko_api_key` | CoinGecko Pro API key: live prices, pools and holders |
| `solana_rpc_url` | A Solana mainnet RPC address: wallets, Squads and fingerprints |
| `gemini_api_key` | Gemini API key: writing notes and looking into problems |
| `mandate_agent.json` | A Solana keypair with a little SOL, used only to put each note's fingerprint on Solana (with `MANDATE_FINGERPRINT=on`) |

Keys kept in another folder can be named with `KEYS_DIR` in `.env`; that folder is mounted read-only, and the master key stays in `./data/keys`.

Mandate makes its own master key in the same folder on first start and notes it in the log. Keep that folder with your backups. Proposing fixes in Squads is off until you set `MANDATE_PROPOSE=on` in `.env`; until then the agent looks into problems and shows the fix it would propose. Fingerprints stay off until you set `MANDATE_FINGERPRINT=on`; until then each note keeps its fingerprint and the time it was written, and sends it later.

The proposer's log starts with `bigint: Failed to load bindings, pure JS will be used`. That is expected: its packages are installed without running their install scripts, so a pure JavaScript fallback is used.

## What it does

1. **Paste a wallet, a coin or a Squads.** One box on Home takes all three. Mandate only looks at what is public on Solana and CoinGecko.
2. **A note for each coin.** For each coin it watches, Mandate writes a call (where the coin ends the next 7 days against SOL) and 3 to 5 conditions that would prove it wrong, each one something CoinGecko can measure: holders, pool money, who holds the most, volume. A doubter argues the other side, and code checks every number in the note against the answer it came from.
3. **A fingerprint on Solana.** Each note's SHA-256 goes to Solana as a memo when it is written, so nobody can change the note later. The Record links every note to its transaction.
4. **Checked every day.** From 11:00 UTC Mandate checks each note's conditions again. A condition past its limit is broken, and the coin's page shows what changed.
5. **A sale you sign.** When a condition breaks on a coin you hold, Mandate sizes a sale in code from the pool's depth, builds the swap through Jupiter and inspects it, then hands it to your wallet to sign. Mandate never sends it.
6. **The Record.** Every note is kept, right or wrong, with its call graded against SOL after 7 days. It shows counts first, and a rate only from 30 graded calls.
7. **For a team's Squads.** The check-up grades who must sign against the Solana security standard, the money, the runway and two bad market days. Check this every hour turns it into rules; when one breaks on 3 checks in a row, the agent looks into it and proposes a fix in your Squads. Mandate only ever proposes; a person approves in Squads. One switch, Stop everything, turns it all off.

The coins Mandate writes notes on are picked by a fixed rule, frozen on 5 December 2026 and printed on the Record: the 60 largest coins that started on Solana, leaving out stablecoins, wrapped, bridged and staked coins, and tokenized stocks and metals.

## How CoinGecko API is used

Mandate reads CoinGecko's Pro API through one client (`core/internal/cg`). Every answer is kept with its hash, and each number on a page opens the answer and the field it came from.

| Endpoints | Why |
| --- | --- |
| `/onchain/networks/solana/tokens/{address}`, `/tokens/{address}/info`, `/tokens/multi/{addresses}` | A token's name, price, money in its pools (which also sizes a sale), holders, the share the 10 largest hold, and whether new tokens can be made or holdings frozen |
| `/onchain/networks/solana/tokens/{address}/holders_chart`, `/tokens/{address}/top_holders` | How holders changed over 7 and 30 days, and who holds the most |
| `/onchain/networks/solana/tokens/{address}/pools`, `/pools/{address}/trades`, `/tokens/{address}/ohlcv/{timeframe}` | A token's pools and how deep they are, recent trades (for the check-up and the agent looking into a problem), and trading against its 30-day average |
| `/simple/price`, `/simple/token_price/solana`, `/onchain/simple/networks/solana/token_price/{addresses}` | Prices now: a note's starting prices, the value of a wallet or a treasury, "since then, against SOL" |
| `/coins/{id}/market_chart`, `/coins/{id}/market_chart/range`, `/coins/{id}/contract/{address}/market_chart/range` | Price history: a coin's price against SOL, the check-up's two bad market days, and each call's grade after 7 days |
| `/coins/markets` (Solana Ecosystem category), `/coins/list?include_platform=true`, `/coins/categories` | Choosing and freezing the watch set: the 60 largest coins that started on Solana |

Each part of Mandate has its own ceiling of CoinGecko calls a day, set in `.env`: notes 278 (with their daily check and grades), check-ups 190, the daily collection 120, the Record 72, coin pages 50, wallets 50 and pasted-text lookups 40.

## How Solana is used

- **Reading a Squads.** Mandate reads the multisig account (its members and their permissions, how many must sign, the time lock) and the vault's balances from a Solana RPC.
- **Reading wallets.** A pasted or signed-in wallet's token balances, read from the RPC; CoinGecko prices them.
- **Each note's fingerprint.** When a note is written, its SHA-256 goes to Solana as an SPL Memo, sent from Mandate's own key (`mandate_agent.json`), with `MANDATE_FINGERPRINT=on`. The Record links each note to its transaction.
- **Wallet sign-in.** You sign in by signing a Sign In With Solana message in your wallet. Mandate never holds your key.
- **The sale.** Mandate prepares the swap through Jupiter and checks it; your wallet signs it and sends it. Mandate never sends it.
- **Proposals in Squads.** With `MANDATE_PROPOSE=on`, the team's agent key proposes a fix in your Squads. Add that key as a member with Propose only: it can never approve or carry out a transaction. Your signers decide.

## What is carried and what is new

Mandate is built on `crypto-research-harness`, a private research system by the same builder, through the shared `longtail-platform` tree. The hackathon allows an existing project to enter with a new, clearly separate feature built from 1 December 2026.

**No data from the harness is in this repository or in the running app.** Every note, condition, grade and fingerprint you see was produced by Mandate itself from 5 December 2026, from CoinGecko and Solana data. The Record page states its start date and its counts. It holds 7-day grades only; no call is 30 days old yet.

The tables below say which parts existed before 1 December 2026 and were moved and adapted, and which are new work for The Long Tail hackathon (AI Agents track).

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

The thesis engine is being carried file by file (code only; no stored rows, caches or articles). Each file names its source in its first line. Carried so far:

| Mandate file | Harness file | What changed |
| --- | --- | --- |
| `worker/mandate_worker/facts/pack.py` | `worker/worker/facts/pack.py` | Crypto path only; CoinGecko profile, watchlist and vote counts, developer and onchain pool and holder facts replace CoinMarketCap; social facts read Mandate's stored Telegram and Discord readings from the core; past theses read from the core |
| `worker/mandate_worker/facts/registry.py` | `worker/worker/facts/registry.py` | Crypto metrics only (33 usable); CoinGecko replaces CoinMarketCap; new holder and pool metrics; social metrics from Mandate's own daily readings, usable after 5 days |
| `worker/mandate_worker/facts/sources.py` | `worker/worker/facts/sources.py` | CoinGecko read through the core, on the notes' daily CoinGecko ceiling, every answer stored; DefiLlama, fear and greed, GitHub kept |
| `worker/mandate_worker/facts/corpus.py`, `rss.py` | same names | Google News and crypto RSS feeds only, fetched live |
| `worker/mandate_worker/facts/hash.py`, `identity.py`, `labels.py`, `series.py`, `cache.py`, `resolver_known.py`, `llm.py` | same names | Crypto fields only; cache under Mandate's work folder |
| `worker/mandate_worker/facts/book.py` | `worker/worker/facts/book.py` | No portfolio: the coins being researched, by mint |
| `worker/mandate_worker/thesis/__init__.py` | `worker/worker/thesis/__init__.py` | Jobs claimed from the core and closed over its internal routes |
| `worker/mandate_worker/thesis/llm.py` | `worker/worker/thesis/llm.py` | Mandate's model list and caller (the analyst's models, the doubter's for the condition judge); a cost row per call on the notes' daily AI limit |
| `worker/mandate_worker/thesis/figures.py` | `worker/worker/thesis/figures.py` | Theme bounds replaced by the coin figures that live between 0 and 100 |
| `worker/mandate_worker/thesis/engine.py` | `worker/worker/thesis/engine.py` | Research, compile, the freeze and the cooldown for coins only; no position, stance, conviction or price target: the compile returns Mandate's 7-day call and the case for and against, every figure a fact token the freeze checks; stored through the core, which writes the coin's note; the 30-day cooldown shortens to 24 hours once the coin's facts move; themes, the history card and the deep dive not carried |
| `worker/mandate_worker/thesis/monitor.py` | `worker/worker/thesis/monitor.py` | One pass a coin a day over the core's active theses, results posted to the core in one call; the trip streak kept on the condition's row (migration 0033); locked trade conditions not carried |
| `worker/mandate_worker/thesis/grounding.py` | `worker/worker/thesis/grounding.py` | Behind MANDATE_THESIS_GROUNDING, off; the grounded call itself not carried yet, so evidence comes from the fetched news |
| `core/internal/thesis/`, `core/migrations/0031_thesis.sql`, `0033_thesis_trips.sql` | `worker/worker/thesis/store.py` | Storage moved to the core: the job queue, packs, theses, conditions, checks and reviews |
| `core/internal/social/`, `core/migrations/0032_social.sql` | `worker/worker/data/social.py` (Telegram and Discord) | In Go, in the core: one reading a day of every watch-set coin's public Telegram channel and Discord server, stored so the counts have a trend; channels found from CoinGecko's coin links, kept a week; Reddit, X and YouTube not carried (no access) |

Also carried as plumbing: the Solana transaction codec and inspector, the HTTP client that keeps every answer, the agent loop, supervised loops and the design token build.

### New for the hackathon

| What | |
| --- | --- |
| Notes with conditions | A call against SOL and 3 to 5 conditions per coin, drawn only from what CoinGecko can measure |
| Fingerprints on Solana | Each note's SHA-256 as a memo, linked from the Record |
| The daily check | Each note's conditions checked again every day |
| The Record and its grades | Every note, graded against SOL after 7 days from CoinGecko's hourly prices |
| Paste a wallet or a coin | Holdings with each coin's note, or one coin's page, with no sign-in |
| The prepared sale | Sized in code from the pool, built through Jupiter, inspected, signed in your wallet |
| The check-up | Who must sign, money, runway and two bad market days, for any Squads |
| Every CoinGecko answer kept | Each number points at the answer it came from |
| A Squads treasury on Solana | Balances, members and what the agent's key may do, from Solana |
| Two prices per token | From CoinGecko's pools and its market price, with disagreement shown |
| Treasury measures | Runway, the biggest token's share, days to sell |
| The hourly check | Every rule tested against the treasury, broken after 3 checks in a row |
| Sizing in code | How much to sell, worked out from pool depth, never by the AI |
| Number check | Every number in a note matched to a kept answer |
| Safety checks | Four checks on a fix before the agent proposes it |
| Proposing in Squads | A swap through Jupiter inside a Squads proposal, or a transfer when Jupiter finds no pools that fit |
| Suggested rules | Rules drafted from what the treasury holds |
| Setup screen | With a key missing, every page names the keys Mandate needs and where they go |
| Checks on sharp moves | A token moving 8% or more triggers a check straight away |
| Runs from a clean clone | `docker compose up` and nothing else |

Data by [CoinGecko API](https://www.coingecko.com/en/api). Balances, members and signatures from Solana.
