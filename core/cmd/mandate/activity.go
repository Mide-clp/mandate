package main

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/activity"
	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/desk"
)

// useActivity serves GET /api/activity, public and read-only, and
// sets the live facts How it works prints (GET /api/guide, S14).
func useActivity(srv *api.Server, pool *pgxpool.Pool, dk *desk.Service) {
	srv.Activity = &activity.Feed{Pool: pool, Desk: dk}
	srv.Guide = api.GuideFacts{DailyCheckHour: dailyHour(), NotesCGPerDay: notesCGPerDay()}
}
