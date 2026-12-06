package desk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/notes"
)

// MaxChanged is how many change rows Home shows.
const MaxChanged = 5

// Changed is GET /api/changed.
type Changed struct {
	Rows        []Change   `json:"rows"`
	More        int        `json:"more"`
	LastCheckAt *time.Time `json:"last_check_at"`
	// FirstDay is true until the first daily check has run.
	FirstDay bool `json:"first_day"`
}

// Changed lists, worst first, what changed at the last daily check across
// the coins with notes.
func (s *Service) Changed(ctx context.Context) (Changed, error) {
	out := Changed{Rows: []Change{}}
	rows, err := s.Pool.Query(ctx, `select distinct on (mint) id from mandate.analyst_note where status = 'ready' order by mint, written_at desc limit 500`)
	if err != nil {
		return out, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return out, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	now := s.now()
	var all []Change
	for _, id := range ids {
		sym, mint, conds, err := s.noteConds(ctx, id)
		if err != nil {
			return out, err
		}
		last, _ := lastCheck(conds)
		if last != nil && (out.LastCheckAt == nil || last.After(*out.LastCheckAt)) {
			out.LastCheckAt = last
		}
		all = append(all, changedOf(sym, mint, events(conds), last, now)...)
	}
	out.FirstDay = out.LastCheckAt == nil
	// only the newest check day counts across coins
	if out.LastCheckAt != nil {
		day := out.LastCheckAt.Format("2006-01-02")
		kept := all[:0]
		for _, c := range all {
			if c.At.Format("2006-01-02") == day {
				kept = append(kept, c)
			}
		}
		all = kept
	}
	sortChanges(all)
	if len(all) > MaxChanged {
		out.More = len(all) - MaxChanged
		all = all[:MaxChanged]
	}
	out.Rows = append(out.Rows, all...)
	return out, nil
}

// noteConds is one note's coin and its conditions with every check.
func (s *Service) noteConds(ctx context.Context, id int64) (string, string, []Condition, error) {
	n, err := s.Coins.Notes.DB.Note(ctx, id)
	if err != nil {
		return "", "", nil, err
	}
	v, err := s.Coins.Notes.View(ctx, n)
	if err != nil {
		return "", "", nil, err
	}
	th, err := s.thesisOf(ctx, n.ID)
	if err != nil {
		return "", "", nil, err
	}
	cids, err := s.Coins.Notes.DB.ConditionIDs(ctx, n.ID)
	if err != nil {
		return "", "", nil, err
	}
	conds, err := s.conditions(ctx, v, cids, th, map[int64]int{})
	if err != nil {
		return "", "", nil, err
	}
	return symOf(n.Token), n.Token.Mint, conds, nil
}

// Day is one daily check across every note: when it ran and each change
// of state it found, worst first.
type Day struct {
	At      time.Time `json:"at"`
	Changes []Change  `json:"changes"`
}

// History is every daily check across every written note, newest first,
// with the changes each one found, in the same words as the coin page.
func (s *Service) History(ctx context.Context) ([]Day, error) {
	rows, err := s.Pool.Query(ctx, `select id from mandate.analyst_note where status = 'ready' and written_at is not null order by written_at limit 2000`)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	days := map[string]*Day{}
	for _, id := range ids {
		sym, mint, conds, err := s.noteConds(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, c := range conds {
			for _, k := range c.Checks {
				key := k.At.Format("2006-01-02")
				d := days[key]
				if d == nil {
					d = &Day{Changes: []Change{}}
					days[key] = d
				}
				if k.At.After(d.At) {
					d.At = k.At
				}
			}
		}
		for _, e := range events(conds) {
			d := days[e.At.Format("2006-01-02")]
			if d == nil {
				continue
			}
			d.Changes = append(d.Changes, Change{Coin: sym, CoinID: mint, State: e.State, Head: e.Head + ".", Text: e.Text, Condition: e.Condition,
				Href: fmt.Sprintf("/coin/%s?k=%d", mint, e.Condition), At: e.At})
		}
	}
	out := make([]Day, 0, len(days))
	for _, d := range days {
		sortChanges(d.Changes)
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out, nil
}

// Match is one row of the lookup's list.
type Match struct {
	ID      string `json:"id"`
	Symbol  string `json:"symbol"`
	Name    string `json:"name"`
	Mint    string `json:"mint"`
	HasNote bool   `json:"has_note"`
	// Image is the coin's logo and PriceUSD its last stored price, from
	// what Mandate has already read (no call is made); null when not known.
	Image    *string  `json:"image"`
	PriceUSD *float64 `json:"price_usd"`
}

// MaxMatches is the most rows the lookup lists.
const MaxMatches = 6

// Search lists up to 6 coins Mandate knows (its notes and the coins it
// follows) whose ticker, name or address starts with q, best first.
func (s *Service) Search(ctx context.Context, q string) ([]Match, error) {
	out := []Match{}
	v := strings.TrimPrefix(strings.TrimSpace(q), "$")
	if v == "" || len(v) > 64 {
		return out, nil
	}
	low := strings.ToLower(v)
	rows, err := s.Pool.Query(ctx, `with coins as (
			select mint, upper(symbol) as symbol, name, true as has_note, 0 as src from mandate.analyst_note where status = 'ready'
			union all
			select mint, upper(symbol), name, false, 1 from mandate.watchset_coin
		), best as (
			select distinct on (mint) mint, symbol, name, bool_or(has_note) over (partition by mint) as has_note from coins
			where mint <> '' order by mint, src
		)
		select best.mint, best.symbol, best.name, has_note, nullif(r.pack->>'image', ''), (r.pack->'market'->>'price_usd')::float8,
			case when lower(best.symbol) = $1 or best.mint = $2 then 0 when lower(best.symbol) like $3 then 1 when lower(best.name) like $3 then 2
				when lower(best.name) like '%' || $1 || '%' then 3 else 4 end as score
		from best left join mandate.coin_research r on r.mint = best.mint
		where lower(best.symbol) like $3 or lower(best.name) like $3 or lower(best.name) like '%' || $1 || '%' or (length($1) >= 4 and lower(best.mint) like $3) or best.mint = $2
		order by score, has_note desc, best.symbol limit $4`, low, v, likePrefix(low), MaxMatches)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var m Match
		var score int
		if err := rows.Scan(&m.Mint, &m.Symbol, &m.Name, &m.HasNote, &m.Image, &m.PriceUSD, &score); err != nil {
			return out, err
		}
		m.ID = m.Mint
		out = append(out, m)
	}
	return out, rows.Err()
}

func likePrefix(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s) + "%"
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, code int, kind, sentence string) {
	writeJSON(w, code, map[string]string{"error": kind, "sentence": sentence})
}

// Handler serves, public and read-only:
//
//	GET /api/coin/{q}   one coin's desk, for a ticker or a mint
//	GET /api/changed    what changed at the last daily check, worst first
//	GET /api/search?q=  up to 6 coins Mandate knows that match
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/coin/{q}", func(w http.ResponseWriter, r *http.Request) {
		q := r.PathValue("q")
		if len(q) > 64 || strings.TrimSpace(q) == "" {
			problem(w, http.StatusBadRequest, "bad_coin", "That is not a coin's ticker or address.")
			return
		}
		c, err := s.Coin(r.Context(), q)
		if errors.Is(err, ErrSource) {
			problem(w, http.StatusBadGateway, "source", "Mandate has no prices for this coin just now. Try again in a minute.")
			return
		}
		if err != nil {
			log.Printf("coin desk: %s", clients.RedactText(err.Error()))
			problem(w, http.StatusInternalServerError, "internal", "Mandate could not build this page just now. Try again in a minute.")
			return
		}
		writeJSON(w, http.StatusOK, c)
	})
	mux.HandleFunc("GET /api/changed", func(w http.ResponseWriter, r *http.Request) {
		c, err := s.Changed(r.Context())
		if err != nil {
			log.Printf("changed: %s", clients.RedactText(err.Error()))
			problem(w, http.StatusInternalServerError, "internal", "Mandate could not read the last check just now.")
			return
		}
		writeJSON(w, http.StatusOK, c)
	})
	mux.HandleFunc("GET /api/search", func(w http.ResponseWriter, r *http.Request) {
		ms, err := s.Search(r.Context(), r.URL.Query().Get("q"))
		if err != nil {
			log.Printf("search: %s", clients.RedactText(err.Error()))
			problem(w, http.StatusInternalServerError, "internal", "Mandate could not search just now.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"coins": ms})
	})
	return mux
}

var _ = notes.Benchmark
