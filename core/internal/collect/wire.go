package collect

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/cg"
)

// FromEnv builds the live collector. key and wallet are read at each call
// (the keys folder). Settings, from the environment:
//
//	MANDATE_COLLECT_CG_PER_DAY  CoinGecko calls the collection may make a day (120)
//	MANDATE_COLLECT_TOKENS      the demo wallet's largest holdings collected (40)
//	MANDATE_COLLECT_MINTS       more Solana mints to collect, comma-separated
//	MANDATE_COLLECT_HOUR        the UTC hour from which the day's run may start (10)
//
// The caller sets NoteTokens (the watch set and the notes' tokens).
//
// The day's calls are counted in usage_daily (subject collect), so a
// restart, or the core and the collector container on one database, never
// spend more than the allowance between them.
func FromEnv(pool *pgxpool.Pool, sink cg.Sink, key, wallet func() string) *Collector {
	perDay := envInt("COLLECT_CG_PER_DAY", DefaultBudget)
	counter := fairuse.PGCounter{Pool: pool}
	allow := func(ctx context.Context) error {
		day := time.Now().UTC().Truncate(24 * time.Hour)
		if _, ok, err := counter.Incr(ctx, day, "collect", "coingecko", perDay); err != nil {
			return err
		} else if !ok {
			return ErrBudget
		}
		return nil
	}
	stored := cg.New(key, "", sink)
	stored.Allow = allow
	private := cg.New(key, "", nil) // the wallet's call: nothing stored
	private.Allow = allow
	var listed []string
	for _, m := range strings.Split(os.Getenv("MANDATE_COLLECT_MINTS"), ",") {
		if m = strings.TrimSpace(m); m != "" {
			listed = append(listed, m)
		}
	}
	hour := DefaultStartHour
	if h, err := strconv.Atoi(strings.TrimSpace(os.Getenv("MANDATE_COLLECT_HOUR"))); err == nil && h >= 0 && h <= 23 {
		hour = h
	}
	return &Collector{Pool: pool, CG: stored, Private: private, Wallet: wallet, Listed: listed,
		MaxTokens: envInt("COLLECT_TOKENS", DefaultMaxTokens), Budget: perDay, StartHour: hour}
}

func envInt(name string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv("MANDATE_" + name))); err == nil && n > 0 {
		return n
	}
	return def
}

// ErrNoKey says there is no CoinGecko key to collect with.
var ErrNoKey = errors.New("no CoinGecko key: nothing is collected")
