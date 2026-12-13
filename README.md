# Mandate

Mandate writes a note on each coin you bring, says what would prove it wrong, and checks that every day. It does this for your Solana wallet or your team's Squads.

**Live:** https://mandate.35.238.233.75.sslip.io

**Video:** https://www.loom.com/share/209ae3bb3606451999ac20f8ff94a3cc

## Run it

1. Copy the settings file:

   ```sh
   cp .env.example .env
   ```

2. Put your keys in `.env`, after each equals sign:

   | Key | What it is | Where to get it | Needed? |
   | --- | --- | --- | --- |
   | `COINGECKO_API_KEY` | CoinGecko Pro API key, a paid plan. | https://www.coingecko.com/en/api/pricing | Yes |
   | `SOLANA_RPC_URL` | Solana mainnet RPC address. | Any Solana RPC provider. | Yes |
   | `GEMINI_API_KEY` | Gemini API key. It writes the notes. | https://aistudio.google.com/apikey | Yes |
   | `MANDATE_ADMIN_TOKEN` | Token for the operator controls. Empty turns them off. | Any random string of 32 characters or more, for example from `openssl rand -hex 32`. | Optional |

3. Start Mandate:

   ```sh
   docker compose up -d
   ```

   Open http://localhost:8803. Use `localhost`, not `127.0.0.1`: wallet sign-in names `localhost`.

The first start builds the images, which takes a few minutes, and makes the database tables. Postgres runs in Docker beside Mandate and keeps its data in `./data`. Until the three needed keys are there, every page shows one setup page that names the missing ones. Mandate then reads nothing from Solana or CoinGecko. If you change a key in `.env` later, run `docker compose up -d` again.

**Your own Postgres.** Uncomment these two lines in `.env`, fill in your database, and run `docker compose up -d`. No Postgres container starts. The database user must own its database. It needs no other rights. A database on the same machine is reached as `host.docker.internal`.

```sh
COMPOSE_FILE=compose.yaml:compose.db-external.yaml
DATABASE_URL=postgres://USER:PASSWORD@HOST:5432/DBNAME?sslmode=require
```

**Keys as files.** You can leave a key empty in `.env` and put it in a one-line file in `./data/keys` instead: `coingecko_api_key`, `solana_rpc_url`, `gemini_api_key` or `mandate_admin_token`. A value in `.env` wins over its file. Mandate reads a file again before each use, so a key file added while it runs is picked up within a few seconds.

**The research engine.** The research engine writes the deep dives. It runs as two more services, `research-core` and `research-worker`, and is off by default. It uses the same keys as Mandate, from `.env` (or from their files in `./data/keys`). It also needs a token that Mandate sends it. Make one:

```sh
openssl rand -hex 32
```

Put it in `.env` as `MANDATE_RESEARCH_TOKEN`. Set `MANDATE_RESEARCH_URL=http://research-core:8787` and `COMPOSE_PROFILES=research` in `.env` too, and run `docker compose up -d` again. It keeps its own database, `research`, in the same Postgres. With the bundled Postgres, that database is made for you. With your own Postgres, make an empty database owned by a role of its own, and set `MANDATE_RESEARCH_DATABASE_URL`.

**After an update.** Run `docker compose up -d --build` to rebuild the images.

**A second copy.** Set another `MANDATE_PORT` and `COMPOSE_PROJECT_NAME` in its `.env`. Wallet sign-in follows the port.

**Backups.** Everything Mandate keeps is in `./data`: the database, the keys and the files the app writes. On first start Mandate makes its own master key, `mandate_master_key`, in `./data/keys`. It is not a Solana key. It only hashes visitors' addresses for the daily limits. To back up, stop the stack and copy the folder. Or run `docker compose exec db pg_dump -U mandate mandate > mandate.sql` while it runs.

## What it does

- Paste a wallet, a coin or a Squads into the one box on Home. Mandate reads only what is public on Solana and CoinGecko.
- For each coin, Mandate writes a note. The note makes a call: where the coin ends the next 7 days against SOL. It lists 3 to 5 conditions that would prove the call wrong, such as holders, money in the pools or volume. Code checks every number in the note against the answer it came from.
- From 11:00 UTC each day Mandate checks the conditions again. A condition past its limit is broken, and the coin's page shows what changed.
- The Record keeps every note, right or wrong. Each call is graded against SOL after 7 days.
- For your wallet: when a coin you hold reaches your own best exit, or breaks a condition, Mandate prepares a sale. You see the amount, the price impact and the least you accept. You sign the sale in your own wallet. Mandate never sells.
- For a team's Squads: Mandate checks the team's rules every hour. When a rule breaks on 3 checks in a row, Mandate looks into it and suggests a change, with the exact values and the steps. A member proposes and approves the change in Squads. Mandate only suggests.

Mandate holds no Solana key. It never signs, sends or proposes anything on Solana.

## What it looks like

The live app on 9 December 2026, signed out.

![A coin page: Jupiter (JUP), with its call, what would prove it wrong, price, fair value, evidence and key risks](screenshots/coin.png)

![What would prove the call wrong: each condition with its limit, today's reading and when it was checked](screenshots/coin-conditions.png)

![Fair value against the price, worked from JUP's peers, with the chance of each case](screenshots/coin-valuation.png)

![A Squads check-up: Orca's treasury, who must sign, the money and the runway](screenshots/checkup.png)

More screens, signed in (Your coins, the Record, Activity, Squads and the phone layout), are in [screenshots](screenshots/README.md).

## How CoinGecko API is used

Every price and market number comes from the CoinGecko Pro API (`pro-api.coingecko.com/api/v3`), including its on-chain GeckoTerminal endpoints. Each number keeps the answer it came from, and code checks every number in a note against that answer.

| Endpoint | What Mandate uses it for |
| --- | --- |
| `/onchain/simple/networks/solana/token_price/{tokens}` | A coin's price from its own trading pools. |
| `/simple/token_price/solana` | A coin's listed price by its Solana address, to compare with the pool price. |
| `/simple/price` | Prices of SOL and other listed coins by name. |
| `/onchain/networks/solana/tokens/multi/{tokens}` | Price, volume and top pools for many coins in a wallet or treasury at once. |
| `/onchain/networks/solana/tokens/{token}/info` | A coin's name, links and safety facts. |
| `/onchain/networks/solana/tokens/{token}/pools` | Where a coin trades and how much money sits in its pools. |
| `/onchain/networks/solana/pools/{pool}/trades` | Recent trades in a coin's main pool. |
| `/onchain/networks/solana/tokens/{token}/top_holders` | The largest wallets and how much they hold. |
| `/onchain/networks/solana/tokens/{token}/holders_chart` | How the number of holders changed over 30 days. |
| `/onchain/networks/solana/tokens/{token}/ohlcv/{timeframe}` | Daily and hourly price history, and grading each 7-day call. |
| `/coins/{id}` and `/coins/{id}/contract/{address}` | A listed coin's description, market cap, supply and highest price, found from its Solana address. |
| `/coins/{id}/market_chart` and `/market_chart/range` | Price history of the coin, SOL and BTC for the "against SOL" figures, and prices on past days such as a treasury's worst market days. |
| `/coins/markets` | The list of US dollar stablecoins, to work out a treasury's runway. |
| `/coins/categories` | A coin's peers, used for its fair value. |
| `/coins/top_gainers_losers` | The day's biggest movers, as market context. |
| `/search` | Turning a coin name like "JUP" into the right coin. |

Under on-chain numbers (pools, trades, holders, token details) the page says "On-chain data provided by GeckoTerminal". Under prices it says "Price data by CoinGecko", and under market numbers "Data provided by CoinGecko". The line at the foot of the pages says "Powered by CoinGecko API". Each is linked.

## How Solana is used

- Sign in with your Solana wallet (Phantom, Solflare or Backpack). You sign a message, not a transaction.
- Mandate reads the coins in any wallet from Solana (`getTokenAccountsByOwner`, `getBalance`, `getAccountInfo`).
- It reads Squads multisigs straight from Solana: members, who can approve, the threshold, the time lock, spending limits and each vault. It reads the team's own proposals and who signed them (`getProgramAccounts`, `getSignaturesForAddress`, `getTransaction`).
- It checks each coin's safety on Solana: whether more can be made, and whether it can be frozen.
- A prepared sale is built from Jupiter's Swap API (`lite-api.jup.ag`, no key) as a transaction for you to sign in your own wallet.
- For a Squads, Mandate suggests a change, with the values and the steps, and links to the team in the Squads app (`app.squads.so`). A member proposes and approves it there. Mandate marks the suggestion done when its next check reads the change on Solana.
- Mandate holds no Solana key. It never signs, sends or proposes anything.

## Other sources

- **Gemini.** Google's Gemini writes the notes, looks into broken rules and answers questions. Code checks every number it writes.
- **Telegram and Discord.** Once a day from 18:00 UTC Mandate reads the public member counts and recent posts of each coin's Telegram channel and Discord server, found from CoinGecko's coin links.
- **News.** With `MANDATE_THESIS=on`, the notes also read Google News, crypto news feeds, DefiLlama, GitHub and the fear and greed index.

## What you need

- Docker, and Docker Compose 2.24.4 or later. The own-Postgres file uses `!override`, which needs that version.
- The keys listed in Run it.
- With the research engine, up to 3.3 GB more memory: `research-worker` may use 2 GB, `research-asks` (it answers questions) 768 MB and `research-core` 512 MB.

## Settings

Put these in `.env`. Docker Compose reads the ones marked *compose*. Compose passes the rest on to the app.

| Variable | What it does | Default | Required |
| --- | --- | --- | --- |
| `MANDATE_PG_PASSWORD` | Password of the bundled Postgres. Compose needs it in either mode. *compose* | none | Yes |
| `MANDATE_PORT` | Port on 127.0.0.1 that Mandate answers on. *compose* | `8803` | No |
| `COMPOSE_PROJECT_NAME` | Compose project name, and the start of each image name. Change it to run a second copy. *compose* | `mandate` | No |
| `DATA_DIR` | Folder for the database and the files Mandate writes. *compose* | `./data` | No |
| `MANDATE_KEYS_DIR` | Keys folder. Mandate writes its master key here. *compose* | `./data/keys` | No |
| `KEYS_DIR` | Another folder for the CoinGecko, Solana, Gemini, admin and research key files, mounted read-only. *compose* | `./data/keys` | No |
| `COMPOSE_FILE` | Set to `compose.yaml:compose.db-external.yaml` to use your own Postgres. *compose* | bundled Postgres | No |
| `COMPOSE_PROFILES` | Extra services to run: `research`, `analyst`, `collect`. *compose* | none | No |
| `DATABASE_URL` | Your own Postgres. Used with the `COMPOSE_FILE` line above. With the bundled Postgres, compose sets it. | set by compose | With your own Postgres |
| `DATABASE_WAIT` | How long Mandate waits for the database at start. | `2m` | No |
| `COINGECKO_API_KEY` | CoinGecko key. Empty: the file `coingecko_api_key` in the keys folder. | the key file | Yes, here or as a file |
| `SOLANA_RPC_URL` | Solana RPC address. Empty: the file `solana_rpc_url` in the keys folder. | the key file | Yes, here or as a file |
| `GEMINI_API_KEY` | Gemini key. Empty: the file `gemini_api_key` in the keys folder. | the key file | Yes, here or as a file |
| `MANDATE_ADMIN_TOKEN` | Token for the operator controls, 32 characters or more. Empty: the file `mandate_admin_token` in the keys folder. With neither, the controls answer 404. | the key file | No |
| `MANDATE_DOMAIN` | The host and port people use, for wallet sign-in. Set it only behind your own domain. | `localhost:` and `MANDATE_PORT` | No |
| `MANDATE_ORIGINS` | Addresses the browser may write from, comma-separated. Set it only behind your own domain. | `http://localhost:` and `http://127.0.0.1:` with `MANDATE_PORT` | No |
| `MANDATE_TRUST_PROXY` | Set `true` behind a reverse proxy on the same machine. Each visitor is then counted by the address the proxy forwards. | `false` | No |
| `MANDATE_CHECK_MINUTES` | Minutes between checks of a team's rules. | `60` | No |
| `MANDATE_CHECKUP_PER_DAY` | Check-ups one visitor may run a day. | `10` | No |
| `MANDATE_VISITOR_LOOKUPS_PER_DAY` | Coin, wallet and search pages one visitor may open a day. `0` turns the count off. | `2000` | No |
| `MANDATE_NOTES_PER_DAY` | Notes started a day, across every visitor. | `40` | No |
| `MANDATE_NOTES_WALLETS_PER_DAY` | Signed-in wallets whose largest holdings get notes, a day. `0` turns this off. | `10` | No |
| `MANDATE_AI_DAILY_USD` | AI work a day in dollars: notes, teams and the research engine together. | `2` | No |
| `MANDATE_AI_JOBS_PER_DAY` | AI work items a day, notes and teams together. | `400` | No |
| `MANDATE_NOTES_DAILY_USD` | The notes' own share of the AI money a day. | `2` | No |
| `MANDATE_RPC_PER_DAY` | Solana RPC calls a day, every part together. `0` turns the ceiling off. | `20000` | No |
| `MANDATE_RPC_PER_MINUTE` | Solana RPC calls a minute. | `120` | No |
| `MANDATE_NOTES_CG_PER_DAY` | CoinGecko calls a day for notes, their daily check and their grades. | `278` | No |
| `MANDATE_CHECKUP_CG_PER_DAY` | CoinGecko calls a day for check-ups. | `190` | No |
| `MANDATE_COLLECT_CG_PER_DAY` | CoinGecko calls a day for the daily collection. | `120` | No |
| `MANDATE_RECORD_CG_PER_DAY` | CoinGecko calls a day for the Record. | `72` | No |
| `MANDATE_SOCIAL_CG_PER_DAY` | CoinGecko calls a day for the Telegram and Discord counts. | `70` | No |
| `MANDATE_COIN_CG_PER_DAY` | CoinGecko calls a day for coin pages. | `50` | No |
| `MANDATE_WALLET_CG_PER_DAY` | CoinGecko calls a day for wallet holdings. | `50` | No |
| `MANDATE_RESOLVE_CG_PER_DAY` | CoinGecko calls a day for working out what a pasted text is. | `40` | No |
| `MANDATE_COLLECT_MINTS` | More Solana coin addresses the daily collection reads, comma-separated. | none | No |
| `MANDATE_CORE_SOCIAL` | `off` stops the daily Telegram and Discord counts. | `on` | No |
| `MANDATE_CORE_NOTES` | `off` when the `analyst` profile writes the notes instead. | `on` | No |
| `MANDATE_CORE_COLLECT` | `off` when the `collect` profile runs the daily collection instead. | `on` | No |
| `MANDATE_ANALYST_KEYS_DIR` | Keys folder for the `analyst` profile. *compose* | `./data/keys` | No |
| `MANDATE_COLLECT_KEYS_DIR` | Keys folder for the `collect` profile. *compose* | `./data/keys` | No |
| `MANDATE_THESIS` | `on` lets the thesis engine write the notes. It also reads news. | `off` | No |
| `MANDATE_DEV_VIEW_AS` | `1` lets the operator view the signed-in pages as any wallet. For local testing only. | off | No |
| `MANDATE_DEV_VIEW_AS_KEEP` | Squads addresses, comma-separated, that a view-only sign-in may keep rules on. For local testing only. | none | No |
| `MANDATE_HOLDINGS_MIN_USD` | The least value of a coin a wallet must hold for it to be researched, in dollars. | `10` | No |
| `MANDATE_HOLDINGS_MIN_TRADES` | The least trades in 24 hours for a coin to be researched. | `10` | No |
| `MANDATE_HOLDINGS_MIN_POOL_USD` | The least money in a coin's pools for it to be researched, in dollars. | `10000` | No |
| `MANDATE_HOLDINGS_MAX_COINS` | The most coins researched in one wallet. | `25` | No |
| `MANDATE_COIN_OPENS_PER_DAY` | New coins a signed-out visitor may open a day. | `10` | No |
| `MANDATE_COIN_OPENS_SIGNED_PER_DAY` | New coins a signed-in wallet may open a day. | `30` | No |
| `MANDATE_RESOLVE_PER_DAY` | Searches one visitor may make a day. | `100` | No |
| `MANDATE_SECURE_COOKIES` | `1` marks the sign-in cookie secure, behind HTTPS. | off | No |
| `MANDATE_URI` | The address wallet sign-in names. | `http://` and `MANDATE_DOMAIN` | No |
| `MANDATE_DAILY_HOUR` | UTC hour from which the daily check of the notes runs. | `11` | No |
| `MANDATE_COLLECT_HOUR` | UTC hour from which the daily collection runs. | `10` | No |
| `MANDATE_SOCIAL_HOUR` | UTC hour from which the Telegram and Discord counts run. | `18` | No |
| `MANDATE_GRADE_HOURS` | Hours between grading passes. | `6` | No |
| `MANDATE_LIVE_MINUTES` | Minutes between live price checks of the teams. | `5` | No |
| `MANDATE_REVIEW_HOURS` | Hours between scheduled reviews of a team's treasury. | `24` | No |
| `MANDATE_WAKE_MOVE_PCT` | Price move, in percent, that starts a review early. | `8` | No |
| `MANDATE_NOTE_MAX_USD` | The most one note may cost in AI, in dollars. | `0.06` | No |
| `MANDATE_CHECKUP_RUNNING` | Check-ups that may run at once. | `3` | No |
| `MANDATE_CHECKUP_SPEND_TX` | Transactions a check-up reads to work out the spending. | `60` | No |
| `MANDATE_CHECKUP_REUSE_MINUTES` | Minutes a check-up's answer is reused for the same address. | `15` | No |
| `MANDATE_SALE` | `off` turns prepared sales off. | `on` | No |
| `MANDATE_SALE_MAX_DROP_BPS` | The most a sale may move the price, in hundredths of a percent. | `100` | No |
| `MANDATE_SALE_CU_PRICE` | The sale's priority fee, in microlamports a compute unit. | `100000` | No |
| `MANDATE_PATTERN_PER_DAY` | Wallets' selling patterns found a day. | `12` | No |
| `MANDATE_PATTERN_CG_PER_DAY` | CoinGecko calls a day for selling patterns. | `240` | No |
| `MANDATE_PATTERN_MAX_TX` | Transactions read from Solana for one wallet's pattern. | `300` | No |
| `MANDATE_JUPITER_URL` | Jupiter's Swap API. | `https://lite-api.jup.ag/swap/v1` | No |
| `MANDATE_RESEARCH_FACTS_CG_PER_DAY` | CoinGecko calls a day for a coin's research facts. | `600` | No |
| `MANDATE_CORE_COIN_RESEARCH` | `off` stops gathering new research facts. | `on` | No |
| `MANDATE_RESEARCH_URL` | Address of the research engine. Empty turns it off. | none | With the research engine |
| `MANDATE_RESEARCH_TOKEN` | The token Mandate sends the research engine (or the file `research_core_token` in the keys folder). | none | With the research engine |
| `MANDATE_RESEARCH_SUBJECTS_PER_DAY` | New coins sent for research a day. `0` sends none. | `10` | No |
| `MANDATE_RESEARCH_ASKS` | `true` lets signed-in wallets ask about a coin. | `true` | No |
| `MANDATE_RESEARCH_PG_PASSWORD` | Password of the `research` role in the bundled Postgres. *compose* | `MANDATE_PG_PASSWORD` | No |
| `MANDATE_RESEARCH_DATABASE_URL` | The research engine's database in your own Postgres. *compose* | the bundled Postgres | With your own Postgres and the research engine |
| `MANDATE_RESEARCH_COINGECKO_PLAN` | The CoinGecko key's plan for the research engine: `pro` or `demo`. | `pro` | No |
| `MANDATE_RESEARCH_CG_PER_DAY` | CoinGecko calls a day for the research engine. `0` allows none. | `150` | No |
| `MANDATE_RESEARCH_DAILY_BUDGET_USD` | The research engine's AI money a day, in dollars. | `5.00` | No |
| `MANDATE_RESEARCH_RUN_BUDGET_USD` | The most one research session may cost, in dollars. | `0.25` | No |
| `MANDATE_RESEARCH_BUNDLE_BUDGET_USD` | The most one deep dive may cost, in dollars. Keep it under the day's budget. | `3.20` | No |

Inside the container compose also sets `MANDATE_DATABASE_URL`, `MANDATE_KEYS_DIR` (`/keys`), `DATA_DIR` (`/data`), a `_FILE` variable for each key file, and `MANDATE_ONLY=analyst` for the `analyst` profile. You do not need to change these.

The `analyst` and `collect` profiles, and the research engine, read their keys only from files. When you run the core yourself (see Development), it also reads `MANDATE_ADDR` (default `:8803`), `MANDATE_WEB_DIR` (default `/app/web`) and `MANDATE_PGPASSWORD_FILE`. Compose does not pass these three.

The holdings rules can also be changed while Mandate runs, through the operator controls.

## Operator controls

Mandate has no admin pages. The operator controls are API only. To turn them on, set `MANDATE_ADMIN_TOKEN` in `.env` to a random string of 32 characters or more, and run `docker compose up -d`. Or put it in the file `data/keys/mandate_admin_token`. Send it as a bearer token. Without a token, or with another token, every control answers 404. No wallet is ever an admin. While the setup page shows, the controls are not there yet.

```sh
T=your-admin-token
curl -H "Authorization: Bearer $T" http://localhost:8803/api/admin/controls                                   # every switch, on or off
curl -X PUT -H "Authorization: Bearer $T" -d '{"on":false}' http://localhost:8803/api/admin/controls/everything   # turn a part off: everything, notes, dives, questions, wallet_review, fixes
curl -H "Authorization: Bearer $T" http://localhost:8803/api/admin/costs                                      # today's AI costs against the daily caps
curl -H "Authorization: Bearer $T" http://localhost:8803/api/admin/queue                                      # notes and research waiting
curl -H "Authorization: Bearer $T" http://localhost:8803/api/admin/holdings-rules                             # which holdings get researched
curl -X PUT -H "Authorization: Bearer $T" -d '{"min_value":10,"min_trades_24h":10,"min_pool_usd":10000,"max_coins":25}' http://localhost:8803/api/admin/holdings-rules   # change them
```

`everything` is Stop everything: off, nothing new starts anywhere. Requests that carry the token count against no visitor's limits.

For local testing only, `MANDATE_DEV_VIEW_AS=1` lets the operator view the signed-in pages as any wallet. That sign-in can look, but never sign, save or delete. Each use is logged. Never turn it on for a public deployment. Off, the address answers 404.

```sh
curl -X POST -H "Authorization: Bearer $T" -d '{"wallet":"<address>"}' http://localhost:8803/api/operator/view-as
```

## Daily limits

- **Signed out:** you can open 10 new coins a day, run 10 check-ups and make 100 searches. A coin that is already yours always opens. Notes, questions and deep dives need you to sign in.
- **Signed in:** you can open 30 new coins a day. You can start 10 notes, ask 5 questions and start 3 deep dives a day. A coin researched in the last three days costs no deep dive. One wallet can save up to 20 Squads, and set up rules for up to 3 of them. Another member can set up rules for more.
- **One visitor:** 2,000 coin, wallet and search pages a day. Signed in, your wallet and your network address are both counted.
- Across all visitors, Mandate starts at most 40 notes a day and sends at most 10 new coins for research. AI work stops for the day at $2. Each part has its own daily ceiling of CoinGecko calls, and Solana RPC calls stop at 20,000 a day.
- At a limit you see one short line, such as "You've reached today's limit for new notes."
- Daily limits reset at 00:00 UTC.

The numbers above are the defaults. Settings lists the variables that change them.

## Development

Go 1.26, Node 22 and Python 3.12.

```sh
# Every check: go vet, the words check, the Go and worker tests, and the key scan.
# The Go tests start their own Postgres 16 container on port 5543.
make check

# Worker tests need a virtual environment first
python3.12 -m venv worker/.venv
worker/.venv/bin/pip install -r worker/requirements.txt -r worker/requirements-test.txt

# The research engine's tests
make test-research

# Web checks and build
cd web && npm ci && npm run check && npm run build

# Plain-words check over what users read
make copy-lint COPY_LINT_PATHS='web/src core/internal'
```

The web dev server runs on http://localhost:5803. It sends `/api` and `/auth` to the core on 127.0.0.1:8803 (`MANDATE_CORE` changes that address):

```sh
cd web && npm run dev
cd core && MANDATE_DATABASE_URL=... MANDATE_KEYS_DIR=../data/keys MANDATE_WEB_DIR=../web/build go run ./cmd/mandate
```

`core/` is the Go server. `worker/` is the Python worker that runs the AI work. `web/` is Svelte 5, Vite and TypeScript. Its shared parts come from `../platform/ui/src`. `research/` is the research engine.

## Licence

Apache License 2.0. See [LICENSE](LICENSE).
