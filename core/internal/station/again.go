package station

import (
	"context"
	"fmt"
	"time"

	"github.com/mide-clp/mandate/internal/reading"
)

// AgainAfter is how long after a sale investigation finished a closer look
// may send the same broken rule to be looked into again.
const AgainAfter = 24 * time.Hour

// Reinvestigate sends a broken rule back to the sale investigation when a
// closer look proposes a change for mint: an open breach on a rule that
// names the coin, or on a rule about the whole treasury, that the last
// investigation declined or sent to the members at least AgainAfter ago.
// The next tick opens the run, under the same approval and budget. It
// returns how many rules were sent back.
func (st *Station) Reinvestigate(ctx context.Context, teamID int64, mint string) (int, error) {
	open, err := st.Store.OpenBreaches(ctx, teamID)
	if err != nil {
		return 0, err
	}
	now := st.now()
	n := 0
	for lineID, b := range open {
		if b.Station != "investigated" {
			continue
		}
		line, err := st.Store.LineByID(ctx, teamID, lineID)
		if err != nil {
			continue
		}
		if m, _ := line.Params["mint"].(string); m != "" && m != mint {
			continue
		}
		ok, err := st.Store.ReopenBreach(ctx, teamID, b.BreachID, now.Add(-AgainAfter), now)
		if err != nil {
			return n, err
		}
		if ok {
			n++
			_, _ = st.Store.Emit(ctx, teamID, "run_changed", fmt.Sprintf("breach:%d", b.BreachID),
				fmt.Sprintf("The closer look proposes a change, so Mandate looks into %s again.", reading.Quoted(line.Metric)))
		}
	}
	return n, nil
}
