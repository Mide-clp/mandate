package pattern

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"

	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/sale"
	"github.com/mide-clp/mandate/internal/yours"
)

// Seller prepares a sale (*sale.Service).
type Seller interface {
	PrepareShare(ctx context.Context, sp sale.Spec, owner bool) (sale.Sale, error)
}

// Handler serves, to the signed-in wallet only:
//
//	GET  /api/sales/pattern?wallet=   its pattern and the held coins that meet it now
//	POST /api/sales/pattern           {wallet, mint}: the sale that follows the pattern, unsigned, for its own wallet to sign
//
// Signed out, or another wallet: no pattern and no sale. take, when set,
// bounds preparing per visitor (the sale's fair use).
func (s *Service) Handler(signed func(*http.Request) string, seller Seller, take func(*http.Request) error) http.Handler {
	mux := http.NewServeMux()
	me := func(r *http.Request, addr string) bool {
		if signed == nil || addr == "" {
			return false
		}
		return signed(r) == addr
	}
	mux.HandleFunc("GET /api/sales/pattern", func(w http.ResponseWriter, r *http.Request) {
		addr := r.URL.Query().Get("wallet")
		if _, err := wallet.ParsePublicKey(addr); err != nil || !me(r, addr) {
			writeJSON(w, http.StatusOK, View{State: StateSignIn, Hits: []Hit{},
				Sentence: "Sign in with your wallet to see your pattern.",
				Sub:      "Mandate finds it from your own trades, and shows it only to you."})
			return
		}
		v, err := s.Pattern(r.Context(), addr)
		if err != nil {
			log.Printf("pattern: %s", clients.RedactText(err.Error()))
			problem(w, http.StatusInternalServerError, "internal", "Mandate could not open your pattern just now. Try again in a minute.")
			return
		}
		writeJSON(w, http.StatusOK, v)
	})
	mux.HandleFunc("POST /api/sales/pattern", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Wallet string `json:"wallet"`
			Mint   string `json:"mint"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
			problem(w, http.StatusBadRequest, "bad_request", "Mandate needs your wallet and the coin to prepare a sale.")
			return
		}
		if _, err := wallet.ParsePublicKey(req.Mint); err != nil {
			problem(w, http.StatusBadRequest, "bad_coin", "That is not a coin's address.")
			return
		}
		if _, err := wallet.ParsePublicKey(req.Wallet); err != nil || !me(r, req.Wallet) {
			writeJSON(w, http.StatusOK, sale.Sale{State: sale.StateSignIn, ReadOnly: true, Mint: req.Mint,
				Sentence: "Sign in with your wallet to prepare a sale.",
				Sub:      "Mandate prepares a sale only for your own wallet. You sign it there; Mandate never can."})
			return
		}
		hit, _, err := s.HitFor(r.Context(), req.Wallet, req.Mint)
		if err != nil {
			log.Printf("pattern: hit: %s", clients.RedactText(err.Error()))
			problem(w, http.StatusInternalServerError, "internal", "Mandate could not prepare this sale just now. Nothing was prepared. Try again in a minute.")
			return
		}
		if hit == nil {
			writeJSON(w, http.StatusOK, sale.Sale{State: sale.StateNotHit, Mint: req.Mint,
				Sentence: "Your pattern does not sell this coin now.",
				Sub:      "Nothing was prepared."})
			return
		}
		if take != nil {
			if err := take(r); err != nil {
				writeJSON(w, http.StatusOK, sale.Sale{State: sale.StateLimit, Mint: req.Mint, Symbol: hit.Symbol,
					Sentence: "Try again later.", Sub: "Nothing was prepared."})
				return
			}
		}
		out, err := seller.PrepareShare(r.Context(), sale.Spec{Wallet: req.Wallet, Mint: req.Mint, Symbol: hit.Symbol,
			Share: hit.Share, Heading: hit.Heading, Still: hit.Still}, true)
		if err != nil {
			log.Printf("pattern: sale: %s", clients.RedactText(err.Error()))
			problem(w, http.StatusInternalServerError, "internal", "Mandate could not prepare this sale just now. Nothing was prepared. Try again in a minute.")
			return
		}
		if out.State == sale.StateReady {
			if err := yours.Record(r.Context(), s.Pool, req.Wallet, yours.Sale, req.Mint, hit.Symbol); err != nil {
				log.Printf("pattern: activity: %v", err)
			}
		}
		writeJSON(w, http.StatusOK, struct {
			sale.Sale
			Line string `json:"line"`
		}{out, hit.Line})
	})
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, code int, kind, sentence string) {
	writeJSON(w, code, map[string]string{"error": kind, "sentence": sentence})
}
