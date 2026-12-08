# longtail-platform

Shared base for the Long Tail apps (Tare, Half-Life and Mandate), taken into each app by `git subtree` under `platform/`.

- `design/`: design tokens (DTCG) and the token builder; `design/examples/` has a sample brand file per app. Each app passes its own brand file: `node design/scripts/build-tokens.mjs --brand brand/brand.tokens.json --brand-fonts brand/fonts --out <dir>`.
- `ui/`: `@platform/ui`, Svelte 5 components styled only through tokens.
- `go/`: Go packages (`github.com/mide-clp/longtail-platform`): HTTP clients, wallet, wallet sign-in, controls, scheduled loops, fair-use limits, the migrations runner, share cards, rates with their ranges. The fonts under `go/sharecard/themes/*/fonts` are under their own licences (SIL OFL 1.1), not Apache-2.0.
- `migrations/`: the base migration folder. Apply `migrations.Folder` before an app's own folder; it creates `settings` (with the kill switch row), `loop_runs`, `api_calls` and `console_sessions` on an empty database.
- `py/`: the `longtail_worker` Python package for an app's AI worker.
- `deploy/public/`: the public-hosting kit (Caddy on HTTPS with sslip.io names, fair-use limits, one override per app); `deploy/public/RUNBOOK.txt` is the one-page runbook.
- `deploy/`: the compose pattern apps copy: all data in one bind-mounted folder (`DATA_DIR`, default `./data`), keys as files in `KEYS_DIR` or plain values in `.env`.

## Data, keys and start-up (Go)

- `datadir.Dir()`, `datadir.KeysDir()`: `DATA_DIR` (default `./data`) and `KEYS_DIR` (default `$DATA_DIR/keys`).
- `clients.SecretValue("NAME")` reads the variable `NAME` when set (a key pasted into `.env`), else the file in `NAME_FILE`, at each use; an empty value or file counts as absent. `clients.SecretValueFor("MANDATE_", "COINGECKO_API_KEY")` takes the prefixed variable, then the plain one, then their files, so every app accepts the plain names (`COINGECKO_API_KEY`, `SOLANA_RPC_URL`, `GEMINI_API_KEY`).
- `hotkey.Ensure(path, log)` and `datadir.EnsureSecret(path, n, log)` create a key the app needs on first start; only the public address is logged. An existing empty file is never overwritten.
- `db.Start(ctx, dsn, db.Options{}, migrations.Folder, appFolder)` waits for the database (`DATABASE_WAIT`, default 2 minutes, a line in the log every 10 seconds), then runs every pending migration, so an empty database is ready before the app serves or collects. `db.ConnectWait` and `db.MigrateWith` are its two halves.

## Two database modes (Docker)

- **Bundled** (the default): `cp .env.example .env && docker compose up`. Postgres runs in a container with its data in `DATA_DIR/postgres`.
- **External**: your own Postgres, and no Postgres container is started. Lay `compose.db-external.yaml` over `compose.yaml` and set two lines in `.env`:

  ```
  COMPOSE_FILE=compose.yaml:compose.db-external.yaml
  DATABASE_URL=postgres://USER:PASSWORD@HOST:5432/DBNAME?sslmode=require
  ```

  The role must own the database (or have `CREATE` on it), and that is all an app's migrations may need: no `CREATE ROLE`. Postgres on the same machine is `HOST=host.docker.internal`.
- The pattern is `deploy/compose.example.yml` (bundled), `deploy/compose.db-external.example.yml` (the override) and `deploy/env.db.example` (the `.env` lines for both).

## Rates and "recording since"

One rule for every rate on a public page: the figure, the count behind it and its 90% range, or no figure while the sample is small.

- Go: `rate.New(k, n)` (minimum 30) or `rate.NewAt(k, n, min)` gives a `Share` (`{"k","n","min","value","lo","hi","reason"}`, Wilson 90% range; `value`, `lo` and `hi` are null under the minimum). `Share.State()` is `none`, `counts` or `rate`, the three forms of a line such as "first grades". `rate.Pct` prints "2.3%" or "48%"; `Share.Range()` prints "26% to 53%". `rate.SinceOf(first, now)` gives the record's start day for the "recording since" line. Half-Life's `lifetable.Share` is the same shape.
- Svelte: `rateShare(k, n, min)` from `@platform/ui/components` gives the same `Share` in the page, `rateState` its form and `ratePct` the figure.

## Crediting CoinGecko

Every data set that comes from CoinGecko carries a credit close to it, in one of the forms CoinGecko's [attribution guide](https://brand.coingecko.com/resources/attribution-guide) allows. Credit only what came from that source: data read from Solana or anywhere else takes its own credit.

- Svelte: `<Attribution source="coingecko" app="tare" />` prints "Data provided by CoinGecko", linked to coingecko.com with the app's referral tag. `source="geckoterminal"` is for on-chain data (pools, trades, OHLCV, token info, holders): "On-chain data provided by GeckoTerminal". `words` picks another allowed form (`price`, `source`, `api`, `powered`); `logo` shows the official logo after "Data powered by" (or "On-chain data provided by"), the light or the night one with the theme; `variant="full"` is a bordered pill for a data sources part. `attributionText(source, words)` gives the same words as plain text.
- Go, for a share card's `Source`: `sharecard.CreditCoinGecko`, `CreditCoinGeckoPrice`, `CreditCoinGeckoSource`, `CreditCoinGeckoAPI`, `CreditGeckoTerminal`, `CreditGeckoTerminalBy`, `CreditGeckoTerminalFrom`.
- The logos in `ui/src/assets/coingecko` are CoinGecko's own files from its brand kit, unmodified. They are its trademarks, used only for this credit, and are not under this repository's licence.
- The plain words check fails on "Data by CoinGecko" and on any claim of partnership or endorsement.

## Plain words check

`design/scripts/copy-lint.mjs` reads what readers see and reports, as `file:line`, words on the apps' banned list (with what to write instead) and sentences over 25 words. It reads Svelte (text, words in attributes such as `title`, `label` and `aria-label`, strings in script and expressions), TS and JS copy and help files, and Go when named; tests, `generated/` and `node_modules` are skipped. Words banned in one sense only ("figure", "followed", "reading") are listed as `check` and never fail the run.

- In the app's Makefile: `include platform/copy-lint.mk`, then `make copy-lint` (exit 1 on a banned word or a long sentence). `COPY_LINT_PATHS` (default `web/src`) and `COPY_LINT_FLAGS` (`--allow position`, `--max-words 25`, `--warn`, `--json`) change it. Without make: `node platform/design/scripts/copy-lint.mjs web/src`.
- To keep a line on purpose, put `copy-lint-ignore` with the reason in a comment on it or the line above; `copy-lint-ignore-file` skips a file.

## Share cards (Go)

`go/sharecard` draws a share image in the app's own server: no browser, no outside service, at 1200 × 630 (`sharecard.Wide`, posts and link previews) or 1080 × 1080 (`sharecard.Square`). Always paper, whatever the reader's theme. `Card.Layout` picks one of three drawings:

- `sharecard.Cost` (the default): the app's mark and name, a promise line, an optional chip, a kicker, one big figure with its unit, what it is and one line under it, an optional bar with a legend, the link and the source.
- `sharecard.Result`: Tare's review card. `Trend` ("up" or "down") puts a glyph before a worded figure ("Made 9.76" SOL), the sentence and its split sit beside it, the bar's parts are 4 px apart with the legend in one line (`Part.Ink` draws a part in ink), then `Findings` ("Where it went": a bold lead, the rest, a glyph each; `Empty` when there are none).
- `sharecard.Statement`: Reckoner's card. The mark, name and promise; the kicker; one large serif sentence (`Headline`) whose `Emphasis` is drawn heavier, in the figure colour when `Trend` is "down"; the base line (`Sub`); a `Chart` (`RangesChart`: a dot and its range per row against a dashed "no change", hollow for the comparison; `LineChart`: a line since an upright labelled `Start` (the label sits at the top unless the line passes there, then at the bottom, and on a knock-out when the line crosses both), against a dashed line at zero labelled `Ref`; `Span`, when longer than the points, fixes the steps across the width, so 7 days on a 30-day span take the left 7/30 and the rest stays empty); the source at the left of the foot and the chip at its right. The square form follows the wide one.

- Themes: `sharecard/themes/tare`, `themes/halflife`, `themes/reckoner` (Half-Life's faces and colours with the Reckoner mark, its card ground and Source Serif's display cut for the sentence) and `themes/mandate` hold each app's paper colours, mark and fonts (its own faces, made from the files the app ships by `design/scripts/card-fonts.py`, embedded; licences beside them in `fonts/`). Import only your own, or build a `sharecard.Theme` from your tokens (`ParseColor` reads `oklch(...)` and hex).
- Words: a `sharecard.Card` holds every slot in your words, already formatted. Or keep a `sharecard.Template` (JSON, `text/template` slots such as `{{.period}}`) with your copy and call `tpl.Fill(data)`; `Parts` makes one bar part and legend row per item of a list, `Findings` one finding per item. A `Chart` holds numbers: set it on the filled card. A slot that names a missing key fails; read an optional one with `{{with index . "note"}}`.
- A sum line: `Card.SumLine` (`sum_line`, also in `Template`) is one line of small muted type under the figure on the Result layout, cut with an ellipsis when too wide; other layouts refuse it. A character the theme's font lacks is drawn in a plain form (`→` as `->`, `−` as `-`).
- A reader's note: `Card.Note` holds the sharer's own words, which Statement draws in quotes beside a rule, in one or two lines above the source. It takes at most `sharecard.NoteMax` (120) characters with no address (even with `AllowAddress`) and no link; anything else, or a note on another layout, is refused with `sharecard.ErrNote` (422 from `Serve`). Call `sharecard.CheckNote(note)` to tell the reader before saving.
- Wallet addresses: a card that shows one, whole or shortened (`5f64…ac31`), is refused with `sharecard.ErrAddress` unless the card sets `AllowAddress: true`. The template helper `short` shortens an address but does not allow it.
- Cache: images are kept by content hash (theme, words, size and renderer version), in memory and, with `Options.Dir`, on disk. The same card is drawn once; a changed figure gives a new image at the same address.
- Serving: `cards.Serve(w, r, card, size)` writes the PNG with the hash as its ETag (`Cache-Control: public, max-age=300`, 304 on a match). Answer 404 yourself first for a link that was taken back. Set `Content-Disposition` before calling Serve for a download.
- Link previews: `sharecard.Meta{...}.Tags()` gives the Open Graph and Twitter tags (`og:image` with its size and type, `twitter:card` `summary_large_image`, alt text from `Card.Alt`); `sharecard.InjectMeta(indexHTML, meta)` puts them, and the title, into your built page for the share link. Image and page addresses must be absolute.

```go
cards, err := sharecard.New(tare.Theme(), sharecard.Options{Dir: filepath.Join(datadir.Dir(), "cards")})

mux.HandleFunc("GET /r/{code}/card.png", func(w http.ResponseWriter, r *http.Request) {
	rep, ok := reports.ByShareCode(r.PathValue("code")) // your lookup; 404 when taken back or expired
	if !ok {
		http.NotFound(w, r)
		return
	}
	card, err := cardTemplate.Fill(rep.CardData()) // your words and figures
	if err != nil {
		http.Error(w, "The share image could not be drawn.", http.StatusInternalServerError)
		return
	}
	card.AllowAddress = rep.Owner // the owner shares their own short address, on purpose
	cards.Serve(w, r, card, sharecard.ParseSize(r.URL.Query().Get("size")))
})
```

The golden images in `go/sharecard/testdata` are the check; `go test ./go/sharecard -run Golden -update` writes them again after a deliberate change (raise `sharecard.Version` too, so cached images are drawn again).

## Using @platform/ui in an app

Apps use the components from source (`platform/ui/src`); there is no build step. Three settings make `svelte-check` and `vite build` work without installing the platform's own dev tools:

1. Install the peers in the app: `svelte`, `bits-ui`, `@internationalized/date` and `@lucide/svelte`.
2. Point `platform/ui/node_modules` at the app's: `ln -sfn ../../web/node_modules platform/ui/node_modules` (adjust `web` to the app's folder; run it after `npm ci`, for example as a `postinstall` script; `node_modules` is ignored by git). The platform's files then find the app's packages.
3. Alias `@platform/ui` to `platform/ui/src` (SvelteKit: `kit.alias` in `svelte.config.js`, which also sets the TypeScript paths; plain Vite: `resolve.alias` plus `paths` in `tsconfig.json`), and add `resolve: { dedupe: ['svelte', 'bits-ui', '@lucide/svelte', '@internationalized/date'] }` to `vite.config.ts` so there is one copy of each.

`platform/ui/svelte.config.js` imports nothing on purpose: the checker finds it before `platform/ui/vite.config.ts`, which needs the platform's own dev tools. A wrong prop on a platform component is still a type error in the app.

## Checks

```sh
go vet ./... && go build ./... && go test ./...
LONGTAIL_TEST_DSN=postgres://postgres:<password>@localhost:5432/app_test?sslmode=disable go test ./...   # database tests
(cd design && npm run check)   # tokens, contrast, brand files, copy-lint tests
node design/scripts/copy-lint.mjs ui/src go   # the platform's own words
(cd ui && npm ci && npm run check && npm run build)
(cd py && python3 -m pytest tests)
```

Database tests refuse any database whose name does not contain `test`.

Set the outbound User-Agent from your app at start: `clients.UserAgent = "yourapp/0.1"`.
