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
	"github.com/mide-clp/mandate/internal/usercoins"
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

// Changed lists, worst first, what changed at the last daily check on the
// coins mints (one person's own; nil: every coin, for the check's time
// only, never sent).
func (s *Service) Changed(ctx context.Context, mints ...[]string) (Changed, error) {
	out := Changed{Rows: []Change{}}
	var only []string
	if len(mints) > 0 {
		only = mints[0]
		if only == nil {
			only = []string{}
		}
	}
	rows, err := s.Pool.Query(ctx, `select distinct on (mint) id from mandate.analyst_note where status = 'ready'
		and ($1::text[] is null or mint = any($1)) and ($1::text[] is not null or id in (`+usercoins.NotesSQL+`))
		order by mint, written_at desc limit 500`, only)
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

// Match is one row of the lookup's list, from CoinGecko's coin list only:
// nothing Mandate stored about the coin.
type Match struct {
	ID     string `json:"id"`
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
	Mint   string `json:"mint"`
}

// MaxMatches is the most rows the lookup lists.
const MaxMatches = 6

// Search lists up to 6 Solana coins of CoinGecko's coin list whose ticker,
// name or address matches q, best first.
func (s *Service) Search(ctx context.Context, q string) ([]Match, error) {
	v := strings.TrimPrefix(strings.TrimSpace(q), "$")
	if v == "" || len(v) > 64 {
		return []Match{}, nil
	}
	return searchList(s.solanaCoins(ctx), v, MaxMatches), nil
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

// CallEnded says whether the coin's latest call is over: it has its result,
// or its 7 days have passed.
func CallEnded(c Coin, now time.Time) bool {
	if c.State != StateReady || c.Note == nil || c.Note.Call == nil {
		return false
	}
	k := c.Note.Call
	return k.Result != nil || (k.DueAt != nil && !k.DueAt.After(now))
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
		// the coin is in use: once its call has ended, its next note starts
		// (inside the notes' limits), and the page says it is being written
		if err == nil && s.Renew != nil && CallEnded(c, s.now()) && c.WritingSince == nil && s.Renew(r.Context(), c.Mint) {
			c, err = s.Coin(r.Context(), q)
		}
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
		// a person sees only their own coins' changes
		var mine []string
		if s.Mine != nil {
			mine = s.Mine(r)
		}
		c, err := s.Changed(r.Context(), mine)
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
