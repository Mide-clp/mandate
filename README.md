# longtail-platform

Shared base for the Long Tail apps (Tare, Half-Life and Mandate), taken into each app by `git subtree` under `platform/`.

**Carried and new.** Carried from `crypto-research-harness`, a private research system by the same builder, as code only (no data): `go/auth`, `go/clients`, `go/controls`, `go/db`, `go/dbtest`, `go/events`, `go/knobs`, `go/loops`, `go/wallet`, the Python worker package (`py/`), the Svelte component library (`ui/`) and the design token set. Written from 2 December 2026: `go/datadir`, `go/fairuse`, `go/memo`, `go/rate`, `go/sharecard`, `go/stream`, `go/clients/clienttest`, the database start and the two database modes, the brand file and per-app themes, the Guide parts, the plain-words check, and `deploy/` (the compose pattern and the public-hosting kit).

- `design/`: design tokens (DTCG) and the token builder; `design/examples/` has a sample brand file per app. Each app passes its own brand file: `node design/scripts/build-tokens.mjs --brand brand/brand.tokens.json --brand-fonts brand/fonts --out <dir>`.
- `ui/`: `@platform/ui`, Svelte 5 components styled only through tokens.
- `go/`: Go packages (`github.com/mide-clp/longtail-platform`): HTTP clients, wallet, auth, controls, loops, ledger, migrations runner, Solana memos, share cards, rates with their ranges. The fonts under `go/sharecard/themes/*/fonts` are under their own licences (SIL OFL 1.1), not Apache-2.0.
- `migrations/`: the base migration folder. Apply `migrations.Folder` before an app's own folder; it creates `settings` (with the kill switch row), `loop_runs`, `api_calls` and `console_sessions` on an empty database.
- `py/`: the `longtail_worker` Python package for an app's AI worker (Mandate's). An app with no worker leaves `platform/py` out of its public copy.
- `deploy/public/`: the public-hosting kit (Caddy on HTTPS with sslip.io names, fair-use limits, one override per app); `deploy/public/RUNBOOK.txt` is the one-page runbook.
- `deploy/`: the compose pattern apps copy: all data in one bind-mounted folder (`DATA_DIR`, default `./data`), keys as files in `KEYS_DIR` or plain values in `.env`.

## Data, keys and start-up (Go)

- `datadir.Dir()`, `datadir.KeysDir()`: `DATA_DIR` (default `./data`) and `KEYS_DIR` (default `$DATA_DIR/keys`).
- `clients.SecretValue("NAME")` reads `NAME_FILE`, then `NAME`, at each use; an empty file counts as absent.
- `hotkey.Ensure(path, log)` and `datadir.EnsureSecret(path, n, log)` create a key the app needs on first start; only the public address is logged. An existing empty file is never overwritten.
- `db.Start(ctx, dsn, db.Options{}, migrations.Folder, appFolder)` waits for the database (`DATABASE_WAIT`, default 2 minutes, a line in the log every 10 seconds), then runs every pending migration, so an empty database is ready before the app serves or collects. `db.ConnectWait` and `db.MigrateOnStart` are its two halves.

## Two database modes (Docker)

- **Bundled** (the default): `cp .env.example .env && docker compose up`. Postgres runs in a container with its data in `DATA_DIR/postgres`.
- **External**: your own Postgres, and no Postgres container is started. Lay `compose.db-external.yaml` over `compose.yaml` and set two lines in `.env`:

  ```
  COMPOSE_FILE=compose.yaml:compose.db-external.yaml
  DATABASE_URL=postgres://USER:PASSWORD@HOST:5432/DBNAME?sslmode=require
  ```

  The role must own the database (or have `CREATE` on it), and that is all an app's migrations may need: no `CREATE ROLE`. Postgres on the same machine is `HOST=host.docker.internal`.
- The pattern is `deploy/compose.example.yml` (bundled), `deploy/compose.db-external.example.yml` (the override) and `deploy/env.db.example` (the `.env` lines for both).

## Memos on Solana (Go)

`go/memo` writes one SPL Memo (a fingerprint such as `mandate:v1:note:<sha256>`, at most 128 bytes) signed by the app's own key, and reads it back. It is Half-Life's proven `proof` package plus a `Sender`:

- `memo.NewSender(memo.Config{KeyFile, RPC, Cluster, MaxPerDay, ReserveLamports})`. The key file (solana-keygen's 64-byte JSON array, mode 600) and the RPC URL are checked before each send; an empty key file is no key yet (`ErrNoKey`), and `Create: true` makes a missing one, logging only the address to fund. The RPC's genesis hash must match `Cluster` (`memo.Localnet`, `memo.Devnet`, `memo.Mainnet`).
- Before each send: the memo is 1 to 128 bytes of printable text, today's count is under `MaxPerDay` (default 24, kept in `CapFile`, default `$DATA_DIR/memo-cap-<address>.json`, so a restart does not reset it; a damaged file stops sending), and the balance covers the 5,000 lamport fee plus `ReserveLamports` (`ErrLowBalance`). The count goes up before anything is signed.
- No retry loop: one call builds one transaction; while its blockhash is valid the same signed bytes are broadcast again (Solana charges once). `ErrExpired` means it never landed; sending again is a new call that counts again. Store the signature and last valid height from the `sent` callback, and settle after a crash with `memo.Recheck`.
- `Send` returns the signature, slot, time and an explorer link (`memo.Explorer`: Solscan, or the Solana Explorer pointed at a local validator). `Status` gives the address, balance, memos the balance pays for and today's count, for an Ops page. `ReadMemo` and `Check` verify a memo from its signature.
- Test on a local validator: `docker run -d --name lp-test-solana --platform linux/amd64 -p 127.0.0.1:58899:8899 --entrypoint solana-test-validator anzaxyz/agave:v2.3.13 --ledger /tmp/ledger --reset --quiet`, then `LONGTAIL_TEST_SOLANA_RPC=http://127.0.0.1:58899 go test -run LocalValidator ./go/memo`. The test refuses anything but a local cluster.

```go
memos, err := memo.NewSender(memo.Config{
	KeyFile: filepath.Join(datadir.KeysDir(), "memo-key.json"),
	RPC:     func() string { return clients.SecretValue("SOLANA_RPC_URL") },
	Cluster: memo.Devnet, MaxPerDay: 24,
})
out, err := memos.Send(ctx, "mandate:v1:note:"+hex.EncodeToString(sum[:]), func(sig string, lastValid uint64) {
	// save both with the note before the first broadcast
})
// out.Explorer is the link to show beside the note
```

## Rates and "recording since"

One rule for every rate on a public page: the figure, the count behind it and its 90% range, or no figure while the sample is small.

- Go: `rate.New(k, n)` (minimum 30) or `rate.NewAt(k, n, min)` gives a `Share` (`{"k","n","min","value","lo","hi","reason"}`, Wilson 90% range; `value`, `lo` and `hi` are null under the minimum). `Share.State()` is `none`, `counts` or `rate`, the three forms of a line such as "first grades". `rate.Pct` prints "2.3%" or "48%"; `Share.Range()` prints "26% to 53%". `rate.SinceOf(first, now)` gives the record's start day for the "recording since" line. Half-Life's `lifetable.Share` is the same shape.
- Svelte: `<Rate share={fromServer} noun="calls" one="call" what="right a week later" none="No grades yet." />`, or `k`, `n` and `min` to work it out in the page; `inline` for a table cell or a sentence. It prints "Too few to judge" with the count and the size it needs under the minimum. `<RecordingSince since="2026-12-04" />` prints "Recording since 4 Dec 2026"; `verb` and `after` change the words ("Written down since 5 Dec 2026; 61 notes").

## Plain words check

`design/scripts/copy-lint.mjs` reads what readers see and reports, as `file:line`, words on the apps' banned list (with what to write instead) and sentences over 25 words. It reads Svelte (text, words in attributes such as `title`, `label` and `aria-label`, strings in script and expressions), TS and JS copy and help files, and Go when named; tests, `generated/` and `node_modules` are skipped. Words banned in one sense only ("figure", "followed", "reading") are listed as `check` and never fail the run.

- In the app's Makefile: `include platform/copy-lint.mk`, then `make copy-lint` (exit 1 on a banned word or a long sentence). `COPY_LINT_PATHS` (default `web/src`) and `COPY_LINT_FLAGS` (`--allow position`, `--max-words 25`, `--warn`, `--json`) change it. Without make: `node platform/design/scripts/copy-lint.mjs web/src`.
- To keep a line on purpose, put `copy-lint-ignore` with the reason in a comment on it or the line above; `copy-lint-ignore-file` skips a file.

## Share cards (Go)

`go/sharecard` draws a share image in the app's own server: no browser, no outside service, at 1200 × 630 (`sharecard.Wide`, posts and link previews) or 1080 × 1080 (`sharecard.Square`). Always paper, whatever the reader's theme. `Card.Layout` picks one of three drawings:

- `sharecard.Cost` (the default): the app's mark and name, a promise line, an optional chip, a kicker, one big figure with its unit, what it is and one line under it, an optional bar with a legend, the link and the source (Tare's first `ShareCard`).
- `sharecard.Result`: Tare's review card. `Trend` ("up" or "down") puts a glyph before a worded figure ("Made 9.76" SOL), the sentence and its split sit beside it, the bar's parts are 4 px apart with the legend in one line (`Part.Ink` draws a part in ink), then `Findings` ("Where it went": a bold lead, the rest, a glyph each; `Empty` when there are none).
- `sharecard.Statement`: Reckoner's card. The mark, name and promise; the kicker; one large serif sentence (`Headline`) whose `Emphasis` is drawn heavier, in the figure colour when `Trend` is "down"; the base line (`Sub`); a `Chart` (`RangesChart`: a dot and its range per row against a dashed "no change", hollow for the comparison; `LineChart`: a line since an upright labelled `Start`, against a dashed line at zero labelled `Ref`); the source at the left of the foot and the chip at its right. The square form was not drawn by the designer and follows the wide one.

- Themes: `sharecard/themes/tare`, `themes/halflife`, `themes/reckoner` (Half-Life's faces and colours with the Reckoner mark, the card ground of the designer's share card and Source Serif's display cut for the sentence) and `themes/mandate` hold each app's paper colours, mark and fonts (its own faces, made from the files the app ships by `design/scripts/card-fonts.py`, embedded; licences beside them in `fonts/`). Import only your own, or build a `sharecard.Theme` from your tokens (`ParseColor` reads `oklch(...)` and hex).
- Words: a `sharecard.Card` holds every slot in your words, already formatted. Or keep a `sharecard.Template` (JSON, `text/template` slots such as `{{.period}}`) with your copy and call `tpl.Fill(data)`; `Parts` makes one bar part and legend row per item of a list, `Findings` one finding per item. A `Chart` holds numbers: set it on the filled card. A slot that names a missing key fails; read an optional one with `{{with index . "note"}}`.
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

1. Install the peers in the app: `svelte`, `bits-ui`, `@internationalized/date` and `@lucide/svelte` (and `three` only for the 3D medallion in `@platform/ui/specimen`).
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
