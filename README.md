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
