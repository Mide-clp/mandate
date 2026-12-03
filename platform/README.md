# longtail-platform

Shared base for the Long Tail apps (Tare, Half-Life and Steward), taken into each app by `git subtree` under `platform/`.

- `design/`: design tokens (DTCG) and the token builder; `design/examples/` has a sample brand file per app. Each app passes its own brand file: `node design/scripts/build-tokens.mjs --brand brand/brand.tokens.json --brand-fonts brand/fonts --out <dir>`.
- `ui/`: `@platform/ui`, Svelte 5 components styled only through tokens.
- `go/`: Go packages (`github.com/mide-clp/longtail-platform`): HTTP clients, wallet, auth, controls, loops, ledger, migrations runner.
- `migrations/`: the base migration folder. Apply `migrations.Folder` before an app's own folder; it creates `settings` (with the kill switch row), `loop_runs`, `api_calls` and `console_sessions` on an empty database.
- `py/`: the `harness_platform` Python package for workers.
- `deploy/`: the compose pattern apps copy: all data in one bind-mounted folder (`DATA_DIR`, default `./data`), keys as files in `KEYS_DIR` or plain values in `.env`.

## Data, keys and start-up (Go)

- `datadir.Dir()`, `datadir.KeysDir()`: `DATA_DIR` (default `./data`) and `KEYS_DIR` (default `$DATA_DIR/keys`).
- `clients.SecretValue("NAME")` reads `NAME_FILE`, then `NAME`, at each use; an empty file counts as absent.
- `hotkey.Ensure(path, log)` and `datadir.EnsureSecret(path, n, log)` create a key the app needs on first start; only the public address is logged. An existing empty file is never overwritten.
- `db.ConnectWait` then `db.MigrateOnStart(ctx, pool, db.Options{}, migrations.Folder, appFolder)` brings an empty database up to date at start.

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
