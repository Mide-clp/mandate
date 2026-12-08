package cmc

import (
	"context"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// secret reads NAME (.env), else NAME_FILE (a Docker secret path); "" when missing.
func secret(name string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	if p := os.Getenv(name + "_FILE"); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return ""
}

// KeyEnv is the key's variable: COINMARKETCAP_API_KEY_FILE names the secret
// file (docker-compose.coinmarketcap.yml).
const KeyEnv = "COINMARKETCAP_API_KEY"

// Present says a key is configured, without reading it out.
func Present() bool { return secret(KeyEnv) != "" }

var (
	sharedMu sync.Mutex
	shared   *Client
)

// Shared is the process's one client: the key from its secret file, the
// guard over api_calls, the process-wide limiter and the connection status
// row Settings shows. With no pool it has no guard, so it makes no call.
func Shared(pool *pgxpool.Pool) *Client {
	sharedMu.Lock()
	defer sharedMu.Unlock()
	if shared != nil {
		return shared
	}
	c := &Client{Key: secret(KeyEnv), HTTP: &http.Client{Timeout: 20 * time.Second}, Wait: clients.WaitHost}
	if pool != nil {
		c.Guard = PGGuard{Pool: pool}
		c.Note = func(ok bool, errText string) { noteStatus(pool, c.On(), ok, errText) }
		c.Spent = func(ctx context.Context, job string, credits int) {
			sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			RecordSpend(sctx, pool, job, credits)
		}
	}
	shared = c
	return c
}

// noteStatus records a call's outcome under connection_status
// 'coinmarketcap'. The error is a path and a status, never the key (which
// is only ever in a header).
func noteStatus(pool *pgxpool.Pool, present, ok bool, errText string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if ok {
		_, _ = pool.Exec(ctx, `insert into connection_status (name, present, reported_by, last_success, updated_at) values ('coinmarketcap', $1, 'core', now(), now())
			on conflict (name) do update set present = excluded.present, last_success = now(), updated_at = now()`, present)
		return
	}
	_, _ = pool.Exec(ctx, `insert into connection_status (name, present, reported_by, last_error, last_error_at, updated_at) values ('coinmarketcap', $1, 'core', $2, now(), now())
		on conflict (name) do update set present = excluded.present, last_error = excluded.last_error, last_error_at = now(), updated_at = now()`, present, errText)
}
