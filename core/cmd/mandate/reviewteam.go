package main

import (
	"context"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/standing"
)

// readTeamForReview reads what the closer look needs of a team beside the
// treasury row: its waiting time, and how many of its own Squads
// transactions Solana shows in the last 30 days (unknown when they could
// not all be read).
func readTeamForReview(ctx context.Context, multisig string) (standing.TeamRead, error) {
	pk, err := wallet.ParsePublicKey(multisig)
	if err != nil {
		return standing.TeamRead{}, err
	}
	rd := teamReader()
	t, err := rd.Team(ctx, pk)
	if err != nil {
		return standing.TeamRead{}, err
	}
	out := standing.TeamRead{TimeLockSeconds: t.Multisig.TimeLock, At: t.ReadAt}
	hctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	since := time.Now().UTC().AddDate(0, 0, -standing.ActivityDays)
	if h, err := rd.History(hctx, pk, since); err == nil && h.Complete {
		out.Activity30d, out.ActivityKnown = len(h.Txs), true
	}
	return out, nil
}
