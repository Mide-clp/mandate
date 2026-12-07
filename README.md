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
| `solana_rpc_url` | A Solana mainnet RPC address: wallets and Squads |
| `gemini_api_key` | Gemini API key: writing notes and looking into problems |

Keys kept in another folder can be named with `KEYS_DIR` in `.env`; that folder is mounted read-only, and the master key stays in `./data/keys`.

Mandate makes its own master key in the same folder on first start and notes it in the log; it only hashes visitors' addresses for the daily limits and is not a Solana key. Keep that folder with your backups. Mandate holds no Solana key: it never signs, sends or proposes anything on Solana. Mandate prepares the change; you approve it in your own wallet or in Squads.

The research engine (`research/`) runs as two more services, `research-core` and `research-worker`, only when the compose profile `research` is named (for example `COMPOSE_PROFILES=research` in `.env`). It keeps its own database, `research`, in the same Postgres: with the bundled database `research-db-init` creates it empty with a login role `research` that owns only that database; with your own Postgres, create an empty database owned by a role (no `CREATEDB` or `CREATEROLE` needed) and set `MANDATE_RESEARCH_DATABASE_URL`. Its files live in `./data/research`, it reads `coingecko_api_key` and `gemini_api_key` from the keys folder, and `research-core` is never published to the host. Its limits (`MANDATE_RESEARCH_CG_PER_DAY`, the daily and per-session AI caps) are in `.env.example`.

To run it:

1. Make the token Mandate's core and `research-core` share, readable by you only: `(umask 077; openssl rand -hex 32 > data/keys/research_core_token)` (or in the folder `KEYS_DIR` names).
2. Set `MANDATE_RESEARCH_URL=http://research-core:8787` in `.env`.
3. Add `research` to `COMPOSE_PROFILES` in `.env` (for example `COMPOSE_PROFILES=analyst,collect,research`), then `docker compose up -d --build`.

`docker compose ps` then shows `research-core` and `research-worker` as healthy. Mandate's core sends a coin for research only when a person looks it up and it passes the market and listing rules, or when it is among the researched holdings of a wallet someone signed in with or entered, at most `MANDATE_RESEARCH_SUBJECTS_PER_DAY` new coins a day.

## Operator controls

The pause switches, the queue, the holdings rules and today's AI costs are an API for the operator, with no page. Make the token, readable by you only: `(umask 077; openssl rand -hex 32 > data/keys/mandate_admin_token)` (or in the folder `KEYS_DIR` names). Without that file, or without the token on a request, every one of these addresses answers 404.

```sh
T=$(cat data/keys/mandate_admin_token)
curl -H "Authorization: Bearer $T" http://localhost:8803/api/admin/controls             # every switch, on or off
curl -X PUT -H "Authorization: Bearer $T" -d '{"on":false}' http://localhost:8803/api/admin/controls/everything  # pause all AI work; parts: everything, notes, dives, questions, wallet_review, fixes
curl -H "Authorization: Bearer $T" http://localhost:8803/api/admin/costs                # today's AI costs against the daily cap
curl -H "Authorization: Bearer $T" http://localhost:8803/api/admin/queue                # notes and research waiting
curl -H "Authorization: Bearer $T" http://localhost:8803/api/admin/holdings-rules       # which holdings get researched
```

The research engine's own reads and changes go through `http://localhost:8803/api/research/` with the same token.

For local testing only, `MANDATE_DEV_VIEW_AS=1` in `.env` lets the operator see the signed-in pages as any wallet: `curl -X POST -H "Authorization: Bearer $T" -d '{"wallet":"<address>"}' http://localhost:8803/api/operator/view-as` sets a view-only sign-in cookie that can look but never sign, save or delete. Each use is logged. Never turn it on for a public deployment; off, the address answers 404.

## What it does

1. **Paste a wallet, a coin or a Squads.** One box on Home takes all three. Mandate only looks at what is public on Solana and CoinGecko.
2. **A note for each coin.** For each coin you bring (in your wallet, your team's Squads or your list), Mandate writes a call (where the coin ends the next 7 days against SOL) and 3 to 5 conditions that would prove it wrong, each one something CoinGecko can measure: holders, pool money, who holds the most, volume. A doubter argues the other side, and code checks every number in the note against the answer it came from.
3. **Checked every day.** From 11:00 UTC Mandate checks again the conditions of each coin someone still has. A condition past its limit is broken, and the coin's page shows what changed.
4. **The Record.** Your Record keeps every note on your wallet's coins, right or wrong, with its call graded against SOL after 7 days. Without a wallet it shows one line for Mandate overall: how many calls are graded and how many were right, with a share once 10 are graded. It never names a coin you did not bring.
5. **For your wallet.** When a coin you hold meets your own best exit, or one of its conditions breaks, Mandate prepares a sale: the amount, the price impact and the least it accepts. You sign it in your own wallet; Mandate never sells.
6. **For a team's Squads.** The check-up grades who must sign against the Solana security standard, the money, the runway and two bad market days. Check this every hour turns it into rules; when one breaks on 3 checks in a row, Mandate looks into it and suggests a change: what to change, why (the rule and the number read from Solana), the exact values to enter and the steps in Squads, with a link that opens the team in Squads. Mandate suggests the change; a member proposes and approves it in Squads. The suggestion is done when Solana shows the change, or a member dismisses it. One switch, Stop everything, turns it all off.

Mandate never picks coins for you: it researches, checks and grades only the coins people bring.

## How CoinGecko API is used

Mandate reads CoinGecko's Pro API through one client (`core/internal/cg`). Every answer is kept with its hash, and each number on a page opens the answer and the field it came from.

| Endpoints | Why |
| --- | --- |
| `/onchain/networks/solana/tokens/{address}`, `/tokens/{address}/info`, `/tokens/multi/{addresses}` | A token's name, price, money in its pools, holders, the share the 10 largest hold, and whether new tokens can be made or holdings frozen |
| `/onchain/networks/solana/tokens/{address}/holders_chart`, `/tokens/{address}/top_holders` | How holders changed over 7 and 30 days, and who holds the most |
| `/onchain/networks/solana/tokens/{address}/pools`, `/pools/{address}/trades`, `/tokens/{address}/ohlcv/{timeframe}` | A token's pools and how deep they are, recent trades (for the check-up and for looking into a broken rule), and trading against its 30-day average |
| `/simple/price`, `/simple/token_price/solana`, `/onchain/simple/networks/solana/token_price/{addresses}` | Prices now: a note's starting prices, the value of a wallet or a treasury, "since then, against SOL" |
| `/coins/{id}/market_chart`, `/coins/{id}/market_chart/range`, `/coins/{id}/contract/{address}/market_chart/range` | Price history: a coin's price against SOL, the check-up's two bad market days, and each call's grade after 7 days |
| `/coins/list?include_platform=true` | Searching for a coin by ticker, name or address: the Solana coins of CoinGecko's coin list |

Each part of Mandate has its own ceiling of CoinGecko calls a day, set in `.env`: notes 278 (with their daily check and grades), check-ups 190, the daily collection 120, the Record 72, coin pages 50, wallets 50 and pasted-text lookups 40.

## How Solana is used

- **Reading a Squads.** Mandate reads the multisig account (its members and their permissions, how many must sign, the time lock) and the vault's balances from a Solana RPC.
- **Reading wallets.** A pasted or signed-in wallet's token balances, read from the RPC; CoinGecko prices them.
- **Wallet sign-in.** You sign in by signing a Sign In With Solana message in your wallet. Mandate never holds your key.
- **Suggestions for a Squads.** Mandate is not a member of your Squads and holds no key, so it builds and signs nothing for it. When a rule breaks it suggests the change, with the exact values and the steps; a member proposes and approves it in the Squads app. Mandate marks the suggestion done when its next check reads the change on Solana. The team's own proposals, read from Solana, show as read-only history.
- **Prepared sales for a wallet.** A sale Mandate prepares is a transaction for your own wallet to sign; Mandate never signs or sends it.

## Other sources

- **Telegram and Discord.** Once a day from 18:00 UTC the core reads the public Telegram channel and Discord server of each coin people have (subscribers or members, recent posts), found from CoinGecko's coin links, so the counts have a trend. `MANDATE_CORE_SOCIAL=off` turns this off.
- **News.** With `MANDATE_THESIS=on` the notes are written by the thesis engine, which also reads Google News and crypto RSS feeds, fetched live, alongside DefiLlama, GitHub and the alternative.me fear and greed index. It is off by default.

## Data and licence

Powered by [CoinGecko API](https://www.coingecko.com/en/api). On-chain data provided by [GeckoTerminal](https://www.geckoterminal.com). Balances, members and signatures from Solana.

Mandate is licensed under the Apache License 2.0; see `LICENSE`.
