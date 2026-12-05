package retro

import (
	"context"
	"errors"
	"log"
	"time"
)

// SampleSnapshotsWith writes one market snapshot for the given day for every
// subject at researched or beyond that has none yet. It is idempotent per
// day: subjects already sampled are skipped before any request is made, and
// the insert ignores a conflict. Returns how many rows were written. A
// subject whose quote fails is logged and skipped; it is retried on the next
// run the same day only if the loop runs again.
func SampleSnapshotsWith(ctx context.Context, store Store, market Market, day time.Time) (int, error) {
	day = dayOf(day)
	subjects, err := store.ActiveSubjects(ctx)
	if err != nil {
		return 0, err
	}
	done, err := store.SnapshottedOn(ctx, day)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, s := range subjects {
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		if done[s.ID] {
			continue
		}
		snap, err := market.Quote(ctx, s)
		if err != nil {
			if !errors.Is(err, ErrNoQuote) {
				log.Printf("retro: snapshot %s %s/%s: %v", s.Kind, s.Chain, s.Identifier, err)
			}
			continue
		}
		if snap.PriceUSD == nil && snap.LiquidityUSD == nil && snap.FDVUSD == nil && snap.Volume24hUSD == nil {
			continue
		}
		snap.SubjectID = s.ID
		snap.Day = day
		if err := store.InsertSnapshot(ctx, snap); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
