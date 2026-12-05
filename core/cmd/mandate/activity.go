package main

import (
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/activity"
	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/watchset"
)

// useActivity serves GET /api/activity (S22), public and read-only, and
// sets the live facts How it works prints (GET /api/guide, S14).
func useActivity(srv *api.Server, pool *pgxpool.Pool) {
	b := &watchset.Runner{Start: batchStart(), Hour: batchHour()}
	srv.Activity = &activity.Feed{Pool: pool,
		Demo:       func() []string { return strings.Fields(strings.ReplaceAll(keys.Value(keys.DemoWallet), ",", " ")) },
		FirstBatch: func() time.Time { return b.StartsAt(1) }}
	days := []string{}
	for d := 1; d <= watchset.Batches; d++ {
		days = append(days, b.StartsAt(d).Format("2006-01-02"))
	}
	srv.Guide = api.GuideFacts{DailyCheckHour: dailyHour(), BatchHour: batchHour(), BatchDays: days, NotesCGPerDay: notesCGPerDay()}
}
