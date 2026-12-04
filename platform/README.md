# longtail-platform

Shared base for the Long Tail apps (Tare, Half-Life and Mandate), taken into each app by `git subtree` under `platform/`.

- `design/`: design tokens (DTCG) and the token builder; `design/examples/` has a sample brand file per app. Each app passes its own brand file: `node design/scripts/build-tokens.mjs --brand brand/brand.tokens.json --brand-fonts brand/fonts --out <dir>`.
- `ui/`: `@platform/ui`, Svelte 5 components styled only through tokens.
- `go/`: Go packages (`github.com/mide-clp/longtail-platform`): HTTP clients, wallet, auth, controls, loops, ledger, migrations runner, share cards. The fonts under `go/sharecard/themes/*/fonts` are under their own licences (SIL OFL 1.1), not Apache-2.0.
- `migrations/`: the base migration folder. Apply `migrations.Folder` before an app's own folder; it creates `settings` (with the kill switch row), `loop_runs`, `api_calls` and `console_sessions` on an empty database.
- `py/`: the `harness_platform` Python package for workers.
- `deploy/`: the compose pattern apps copy: all data in one bind-mounted folder (`DATA_DIR`, default `./data`), keys as files in `KEYS_DIR` or plain values in `.env`.

## Data, keys and start-up (Go)

- `datadir.Dir()`, `datadir.KeysDir()`: `DATA_DIR` (default `./data`) and `KEYS_DIR` (default `$DATA_DIR/keys`).
- `clients.SecretValue("NAME")` reads `NAME_FILE`, then `NAME`, at each use; an empty file counts as absent.
- `hotkey.Ensure(path, log)` and `datadir.EnsureSecret(path, n, log)` create a key the app needs on first start; only the public address is logged. An existing empty file is never overwritten.
- `db.ConnectWait` then `db.MigrateOnStart(ctx, pool, db.Options{}, migrations.Folder, appFolder)` brings an empty database up to date at start.

## Share cards (Go)

`go/sharecard` draws a share image in the app's own server: no browser, no outside service. One layout (Tare's `ShareCard`: the app's mark and name, a promise line, an optional chip, a kicker, one big figure with its unit, what it is and one line under it, an optional bar with a legend, the link and the source), at 1200 × 630 (`sharecard.Wide`, posts and link previews) or 1080 × 1080 (`sharecard.Square`). Always paper, whatever the reader's theme.

- Themes: `sharecard/themes/tare`, `themes/halflife` and `themes/mandate` hold each app's paper colours, mark and fonts (its own faces, made from the files the app ships by `design/scripts/card-fonts.py`, embedded; licences beside them in `fonts/`). Import only your own, or build a `sharecard.Theme` from your tokens (`ParseColor` reads `oklch(...)` and hex).
- Words: a `sharecard.Card` holds every slot in your words, already formatted. Or keep a `sharecard.Template` (JSON, `text/template` slots such as `{{.period}}`) with your copy and call `tpl.Fill(data)`; `Parts` makes one bar part and legend row per item of a list. A slot that names a missing key fails; read an optional one with `{{with index . "note"}}`.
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
	card.AllowAddress = !rep.Sample // this card shows the wallet's short address, on purpose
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
(cd design && npm run check)
(cd ui && npm ci && npm run check && npm run build)
(cd py && python3 -m pytest tests)
```

Database tests refuse any database whose name does not contain `test`.

Set the outbound User-Agent from your app at start: `clients.UserAgent = "yourapp/0.1"`.
