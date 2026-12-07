package research

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"sync"
	"time"
)

// Recently researched (GET /api/research/recent): the coins whose shared
// research in depth finished in the last RecentDays, newest first, at most
// RecentMost. Never a pick: no call, no score, no wallet, no asker.
//
// A row must not tell a visitor that someone holds or asked about a coin,
// so a coin is listed only when Mandate researches it on its own schedule
// (the watch set) or when two or more wallets brought it. A coin only one
// wallet brought is never listed.
const (
	RecentDays = 7
	RecentMost = 8
	recentFor  = 5 * time.Minute
)

// RecentCoin is one row of the list.
type RecentCoin struct {
	Mint         string    `json:"mint"`
	Symbol       string    `json:"symbol"`
	Name         string    `json:"name"`
	ResearchedAt time.Time `json:"researched_at"`
}

type recentCache struct {
	mu  sync.Mutex
	at  time.Time
	out []RecentCoin
}

var recentKept recentCache

// Recent reads the list: one read of the engine's newest dives, kept for
// five minutes.
func (s *Seam) Recent(ctx context.Context, now time.Time) ([]RecentCoin, error) {
	recentKept.mu.Lock()
	defer recentKept.mu.Unlock()
	if recentKept.out != nil && now.Sub(recentKept.at) < recentFor {
		return recentKept.out, nil
	}
	var dives []struct {
		SubjectID  string     `json:"subject_id"`
		Status     string     `json:"status"`
		FinishedAt *time.Time `json:"finished_at"`
	}
	if err := s.call(ctx, readTimeout, http.MethodGet, "/api/bundles", nil, &dives, http.StatusOK); err != nil {
		return nil, err
	}
	out, err := s.recentOf(ctx, now, func(yield func(subject string, at time.Time)) {
		for _, d := range dives {
			if d.Status == "done" && d.FinishedAt != nil {
				yield(d.SubjectID, d.FinishedAt.UTC())
			}
		}
	})
	if err != nil {
		return nil, err
	}
	recentKept.at, recentKept.out = now, out
	return out, nil
}

// recentOf keeps, of the finished dives each gives, the coins that may be
// listed, newest first, one row a coin.
func (s *Seam) recentOf(ctx context.Context, now time.Time, each func(func(string, time.Time))) ([]RecentCoin, error) {
	latest := map[string]time.Time{}
	each(func(subject string, at time.Time) {
		if now.Sub(at) <= RecentDays*24*time.Hour && at.After(latest[subject]) {
			latest[subject] = at
		}
	})
	out := []RecentCoin{}
	if len(latest) == 0 || s.cfg.Pool == nil {
		return out, nil
	}
	subjects := make([]string, 0, len(latest))
	for sid := range latest {
		subjects = append(subjects, sid)
	}
	rows, err := s.cfg.Pool.Query(ctx, `select r.subject_id, r.mint,
			coalesce(w.symbol, (select e.symbol from mandate.user_event e where e.mint = r.mint and e.symbol <> '' order by e.at desc limit 1),
				(select n.symbol from mandate.analyst_note n where n.mint = r.mint and n.symbol <> '' order by n.id desc limit 1), ''),
			coalesce(w.name, (select n.name from mandate.analyst_note n where n.mint = r.mint and n.name <> '' order by n.id desc limit 1), '')
		from mandate.research_subject r left join mandate.watchset_coin w on w.mint = r.mint
		where r.subject_id = any($1)
		  and (w.mint is not null
		    or (select count(distinct e.wallet_hash) from mandate.user_event e where e.mint = r.mint and e.kind = 'dive') >= 2)`, subjects)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var sid string
		var c RecentCoin
		if err := rows.Scan(&sid, &c.Mint, &c.Symbol, &c.Name); err != nil {
			return nil, err
		}
		c.ResearchedAt = latest[sid]
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ResearchedAt.Equal(out[j].ResearchedAt) {
			return out[i].Mint < out[j].Mint
		}
		return out[i].ResearchedAt.After(out[j].ResearchedAt)
	})
	if len(out) > RecentMost {
		out = out[:RecentMost]
	}
	return out, nil
}

// recent answers GET /api/research/recent, for anyone.
func (d *Door) recent(w http.ResponseWriter, r *http.Request) {
	out, err := d.Seam.Recent(r.Context(), time.Now().UTC())
	if err != nil {
		doorSay(w, http.StatusBadGateway, DoorDown)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"coins": out})
}
