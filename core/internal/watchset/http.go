package watchset

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Out is GET /api/watchset: the rule, and once frozen the list, the coins
// left out and why, the batches and the stored answers it came from.
type Out struct {
	Frozen     bool           `json:"frozen"`
	Rule       string         `json:"rule"`
	DropRule   []string       `json:"drop_rule"`
	Sentence   string         `json:"sentence"`
	FreezesAt  time.Time      `json:"freezes_at"`
	FrozenAt   *time.Time     `json:"frozen_at"`
	MintSource string         `json:"mint_source"`
	Source     *Source        `json:"source"`
	Coins      []CoinOut      `json:"coins"`
	Dropped    []Dropped      `json:"dropped"`
	Batches    []BatchRow     `json:"batches"`
	Categories []DropCategory `json:"drop_categories"`
	DataBy     string         `json:"data_by"`
}

// Source names the stored CoinGecko answers the list was chosen from.
type Source struct {
	MarketsURL     string            `json:"markets_url"`
	MarketsHash    string            `json:"markets_response_hash"`
	ListHash       string            `json:"coin_list_response_hash"`
	CategoryHashes map[string]string `json:"category_response_hashes"`
}

// CoinOut is one coin with the day its note is written.
type CoinOut struct {
	Coin
	BatchDay  int    `json:"batch_day"`
	BatchDate string `json:"batch_date"`
}

// Handler serves GET /api/watchset, public and outside sign-in. start and
// hour are the batches' first day and UTC hour.
func Handler(pool *pgxpool.Pool, start time.Time, hour int) http.Handler {
	b := &Runner{Start: start, Hour: hour}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/watchset", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		out := Out{Rule: Rule, DropRule: DropRule, FreezesAt: b.StartsAt(1), MintSource: MintSource, Coins: []CoinOut{},
			Dropped: []Dropped{}, Batches: []BatchRow{}, Categories: DropCategories, DataBy: "Powered by CoinGecko API"}
		l, err := Load(ctx, pool)
		if err == nil {
			out.Batches, err = LoadBatches(ctx, pool)
		}
		if err != nil {
			log.Printf("watchset: %v", err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"internal","sentence":"Mandate could not read the coins it writes notes on. Try again in a minute."}`))
			return
		}
		if out.Batches == nil {
			out.Batches = []BatchRow{}
		}
		if l == nil {
			out.Sentence = "The list is frozen at " + b.StartsAt(1).Format("15:04 UTC on 2 Jan 2006") + ", before any note is written."
		} else {
			out.Frozen, out.FrozenAt = true, &l.FrozenAt
			out.Sentence = "The list was frozen at " + l.FrozenAt.Format("15:04 UTC on 2 Jan 2006") + ", before any note was written."
			out.Source = &Source{MarketsURL: l.MarketsURL, MarketsHash: l.MarketsHash, ListHash: l.ListHash, CategoryHashes: l.CategoryHashes}
			for _, c := range l.Coins {
				day := (c.Rank-1)/PerBatch + 1
				out.Coins = append(out.Coins, CoinOut{Coin: c, BatchDay: day, BatchDate: b.StartsAt(day).Format("2 Jan 2006")})
			}
			if l.Dropped != nil {
				out.Dropped = l.Dropped
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=60")
		_ = json.NewEncoder(w).Encode(out)
	})
	return mux
}
