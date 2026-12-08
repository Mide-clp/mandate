package callrecord

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/wallet"
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, code int, kind, sentence string) {
	writeJSON(w, code, map[string]string{"error": kind, "sentence": sentence})
}

var hashRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Answer is a stored CoinGecko answer as the page's number panel reads it.
type Answer struct {
	Hash      string          `json:"hash"`
	Source    string          `json:"source"`
	Endpoint  string          `json:"endpoint"`
	Status    int             `json:"status"`
	FetchedAt time.Time       `json:"fetched_at"`
	Bytes     int             `json:"bytes"`
	Recorded  bool            `json:"recorded"`
	Body      json.RawMessage `json:"body"`
	Pruned    bool            `json:"pruned"`
}

// Handler serves, public and read-only:
//
//	GET /api/record                            the one line of proof (Proof): counts only, no coin
//	GET /api/record?wallet=...&f=all|right|wrong|broken  the notes on one wallet's researched coins, with its proof
//	GET /api/record/responses/{hash}           a stored CoinGecko answer behind a price on it
//
// The team's track record (fixes) keeps its own address under /api/t/{team}/record.
func (r *Record) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/record", func(w http.ResponseWriter, req *http.Request) {
		q := req.URL.Query()
		var out Out
		var err error
		if a := strings.TrimSpace(q.Get("wallet")); a != "" {
			if _, perr := wallet.ParsePublicKey(a); perr != nil {
				problem(w, http.StatusBadRequest, "bad_wallet", "That is not a Solana wallet address.")
				return
			}
			var own []string
			if r.Own != nil {
				own = r.Own(req, a)
			}
			out, err = r.ForWallet(req.Context(), q.Get("f"), a, own...)
		} else {
			// no wallet: a person sees no note, coin or call they did not
			// bring, only the count
			p, err := r.ProofOf(req.Context(), nil)
			if err != nil {
				log.Printf("record: %s", clients.RedactText(err.Error()))
				problem(w, http.StatusInternalServerError, "internal", "Mandate could not build its Record just now. Try again in a minute.")
				return
			}
			writeJSON(w, http.StatusOK, p)
			return
		}
		if err != nil {
			log.Printf("record: %s", clients.RedactText(err.Error()))
			problem(w, http.StatusInternalServerError, "internal", "Mandate could not build its Record just now. Try again in a minute.")
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("GET /api/record/responses/{hash}", func(w http.ResponseWriter, req *http.Request) {
		h := req.PathValue("hash")
		if !hashRe.MatchString(h) {
			problem(w, http.StatusNotFound, "not_found", "There is nothing here.")
			return
		}
		var a Answer
		var body []byte
		// Wallet balance answers are never served: they name a person's wallet.
		err := r.Pool.QueryRow(req.Context(), `select hash, source, endpoint, status, fetched_at, bytes, recorded, body from mandate.response
			where hash = $1 and source = 'coingecko' and endpoint not like '%wallets%' and url not like '%/wallets/%'`, h).
			Scan(&a.Hash, &a.Source, &a.Endpoint, &a.Status, &a.FetchedAt, &a.Bytes, &a.Recorded, &body)
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, http.StatusNotFound, "not_found", "Mandate has no stored answer under this code.")
			return
		}
		if err != nil {
			problem(w, http.StatusInternalServerError, "internal", "Mandate could not open this answer just now.")
			return
		}
		a.FetchedAt = a.FetchedAt.UTC()
		if len(body) == 0 || !json.Valid(body) {
			a.Pruned, a.Body = true, json.RawMessage("null")
		} else {
			a.Body = body
		}
		writeJSON(w, http.StatusOK, a)
	})
	return mux
}
