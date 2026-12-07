package research

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/mandate/internal/notes"
)

// Recently researched (GET /api/research/recent): the coins whose shared
// research in depth finished in the last RecentDays, newest first, at most
// RecentMost. Never a pick: no call, no score, no wallet, no asker.
//
// A person sees only coins they brought: the mints their browser sends
// (coins it opened) and, signed in, the wallet's own (held by it or a
// Squads team it is in, on its list, researched or asked about by it). Never another person's coin.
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
	mu    sync.Mutex
	at    time.Time
	dives map[string]time.Time // subject: when its latest research in depth finished
}

var recentKept recentCache

// finished is when each subject's latest research in depth finished, from
// one read of the engine's newest dives, kept five minutes.
func (s *Seam) finished(ctx context.Context, now time.Time) (map[string]time.Time, error) {
	recentKept.mu.Lock()
	defer recentKept.mu.Unlock()
	if recentKept.dives != nil && now.Sub(recentKept.at) < recentFor {
		return recentKept.dives, nil
	}
	var dives []struct {
		SubjectID  string     `json:"subject_id"`
		Status     string     `json:"status"`
		FinishedAt *time.Time `json:"finished_at"`
	}
	if err := s.call(ctx, readTimeout, http.MethodGet, "/api/bundles", nil, &dives, http.StatusOK); err != nil {
		return nil, err
	}
	out := map[string]time.Time{}
	for _, d := range dives {
		if d.Status == "done" && d.FinishedAt != nil && d.FinishedAt.After(out[d.SubjectID]) {
			out[d.SubjectID] = d.FinishedAt.UTC()
		}
	}
	recentKept.at, recentKept.dives = now, out
	return out, nil
}

// Recent is the list for one person: of mints (their browser's) and the
// signed-in wallet's own coins, those researched in depth in the last
// RecentDays, newest first.
func (s *Seam) Recent(ctx context.Context, now time.Time, wallet string, mints []string) ([]RecentCoin, error) {
	out := []RecentCoin{}
	if (wallet == "" && len(mints) == 0) || s.cfg.Pool == nil {
		return out, nil
	}
	done, err := s.finished(ctx, now)
	if err != nil {
		return nil, err
	}
	wh := ""
	if wallet != "" {
		wh = notes.WalletHash(wallet)
	}
	rows, err := s.cfg.Pool.Query(ctx, `select r.subject_id, r.mint,
			coalesce((select n.symbol from mandate.analyst_note n where n.mint = r.mint and n.symbol <> '' order by n.id desc limit 1),
				(select e.symbol from mandate.user_event e where e.mint = r.mint and e.symbol <> '' order by e.at desc limit 1),
				(select l.symbol from mandate.user_list l where l.mint = r.mint and l.symbol <> '' limit 1), ''),
			coalesce((select n.name from mandate.analyst_note n where n.mint = r.mint and n.name <> '' order by n.id desc limit 1),
				(select l.name from mandate.user_list l where l.mint = r.mint and l.name <> '' limit 1), '')
		from mandate.research_subject r
		where r.mint = any($1) or ($2 <> '' and (
			r.mint in (select mint from mandate.user_list where wallet_hash = $2)
			or r.mint in (select mint from mandate.user_event where wallet_hash = $2)
			or r.subject_id in (select subject_id from mandate.research_ask where wallet_hash = $2)
			or r.mint in (select h.mint from mandate.analyst_holding h
				join (select wallet_hash, max(read_at) at from mandate.analyst_holding
					where wallet_hash = $2 or wallet_hash in (select encode(sha256(convert_to('mandate-wallet-v1:' || tr.vault, 'UTF8')), 'hex')
						from mandate.treasury tr join mandate.team_member m on m.team_id = tr.team_id where m.wallet = $3)
					group by wallet_hash) l on l.wallet_hash = h.wallet_hash and l.at = h.read_at)))`, mints, wh, wallet)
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
		at, ok := done[sid]
		if !ok || now.Sub(at) > RecentDays*24*time.Hour {
			continue
		}
		c.ResearchedAt = at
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

// MaxRecentMints is the most mints a browser may send.
const MaxRecentMints = 50

// recent answers GET /api/research/recent?mints=a,b: for anyone, only
// their own coins.
func (d *Door) recent(w http.ResponseWriter, r *http.Request) {
	var mints []string
	for _, m := range strings.Split(r.URL.Query().Get("mints"), ",") {
		if m = strings.TrimSpace(m); m != "" && len(m) <= 44 && len(mints) < MaxRecentMints {
			mints = append(mints, m)
		}
	}
	wallet := ""
	if d.Who != nil {
		wallet = d.Who(r).Signed
	}
	out, err := d.Seam.Recent(r.Context(), time.Now().UTC(), wallet, mints)
	if err != nil {
		doorSay(w, http.StatusBadGateway, DoorDown)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"coins": out})
}
