package api

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/activity"
)

// getPublicActivity is GET /api/activity?f=all|wait|notes|checks (S22): what
// Mandate did, newest first, public and read-only. For a signed-in member,
// the fixes of their own teams that wait for signatures in Squads come
// first; nobody else ever sees them. A team's own event log keeps its
// address, /api/t/{team}/activity.
func (s *Server) getPublicActivity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		problem(w, http.StatusMethodNotAllowed, "method", "Activity can only be read.")
		return
	}
	var waiting []activity.Step
	if s.Guard != nil {
		if id, ok := s.Guard.Identify(r); ok && id.Subject != "" {
			var err error
			if waiting, err = s.waitingFixes(r.Context(), id.Subject); err != nil {
				log.Printf("activity: waiting fixes: %s", clients.RedactText(err.Error()))
				waiting = nil
			}
		}
	}
	out, err := s.Activity.Build(r.Context(), r.URL.Query().Get("f"), waiting)
	if err != nil {
		log.Printf("activity: %s", clients.RedactText(err.Error()))
		problem(w, http.StatusInternalServerError, "internal", "Mandate could not list what it did just now. Try again in a minute.")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// waitingFixes are the fixes filed in Squads for the wallet's teams that
// still wait for signatures.
func (s *Server) waitingFixes(ctx context.Context, wallet string) ([]activity.Step, error) {
	teams, err := s.Store.TeamsForWallet(ctx, wallet)
	if err != nil {
		return nil, err
	}
	var out []activity.Step
	for _, t := range teams {
		rows, err := s.Store.Pool.Query(ctx, `select p.id, p.run_id, p.title, p.approvals, coalesce(p.filed_at, p.created_at), p.expires_at, tr.threshold
			from mandate.proposal p join mandate.treasury tr on tr.id = p.treasury_id
			where p.team_id = $1 and p.status = 'filed' order by coalesce(p.filed_at, p.created_at) desc limit 20`, t.ID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			var run *int64
			var title string
			var approvals, threshold int
			var at, expires time.Time
			if err := rows.Scan(&id, &run, &title, &approvals, &at, &expires, &threshold); err != nil {
				rows.Close()
				return nil, err
			}
			lead := "A fix for " + t.Name + " waits for signatures in Squads"
			rest := "."
			if title != "" {
				rest = ": " + strings.TrimSuffix(title, ".") + "."
			}
			if threshold > 0 {
				rest += fmt.Sprintf(" %d of %d signatures so far.", approvals, threshold)
			}
			href := fmt.Sprintf("/t/%d/cases", t.ID)
			if run != nil {
				href = fmt.Sprintf("/t/%d/cases/%d/proposal", t.ID, *run)
			}
			out = append(out, activity.Step{ID: fmt.Sprintf("fix-%d-%d", t.ID, id), At: at.UTC(), Kind: activity.KindWait, Glyph: "pen",
				Lead: lead, Rest: rest, Quiet: "It ends unsigned on " + expires.UTC().Format("2 January, 15:04") + " UTC. If nobody signs, nothing moves.",
				Link: &activity.Link{Label: "See the fix to sign", Href: href}})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}
