package api

import (
	"log"
	"net/http"
	"strings"

	"github.com/mide-clp/longtail-platform/go/auth"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/activity"
)

// getPublicActivity is GET /api/activity?f=all|notes|checks|results[&wallet=]:
// with no wallet named, the signed-in wallet; with neither, no steps.
// what Mandate did on the coins it has notes on, newest first, public and
// read-only. A team's own event log keeps its address, /api/t/{team}/activity.
func (s *Server) getPublicActivity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		problem(w, http.StatusMethodNotAllowed, "method", "Activity can only be read.")
		return
	}
	q := r.URL.Query()
	var out activity.Out
	var err error
	if a := strings.TrimSpace(q.Get("wallet")); a != "" {
		if _, perr := wallet.ParsePublicKey(a); perr != nil {
			problem(w, http.StatusBadRequest, "bad_wallet", "That is not a Solana wallet address.")
			return
		}
		var own []string
		if s.OwnCoins != nil {
			own = s.OwnCoins(r, a)
		}
		out, err = s.Activity.ForWallet(r.Context(), q.Get("f"), a, own...)
		// what a wallet did itself only to that wallet, signed in
		if id, ok := s.identify(r); ok && id.Subject != "" && id.Subject == a && err == nil {
			out = yourActivity(out)
			out, err = s.Activity.WithYours(r.Context(), out, id.Subject)
		}
	} else if id, ok := s.identify(r); ok && id.Subject != "" {
		// no wallet named: the signed-in wallet's coins
		var own []string
		if s.OwnCoins != nil {
			own = s.OwnCoins(r, id.Subject)
		}
		out, err = s.Activity.ForWallet(r.Context(), q.Get("f"), id.Subject, own...)
		if err == nil {
			out = yourActivity(out)
			out, err = s.Activity.WithYours(r.Context(), out, id.Subject)
		}
	} else {
		// Activity is only ever about a wallet's coins
		out = activity.NoWallet(q.Get("f"))
	}
	if err != nil {
		log.Printf("activity: %s", clients.RedactText(err.Error()))
		problem(w, http.StatusInternalServerError, "internal", "Mandate could not list what it did just now. Try again in a minute.")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// identify is the signed-in identity, if any (none without a guard).
func (s *Server) identify(r *http.Request) (auth.Identity, bool) {
	if s.Guard == nil {
		return auth.Identity{}, false
	}
	return s.Guard.Identify(r)
}

// yourActivity says an empty Activity to the wallet's own signed-in owner.
func yourActivity(out activity.Out) activity.Out {
	if out.Empty {
		out.Sentence = strings.NewReplacer("this wallet's coins", "your coins", "this wallet", "your wallet").Replace(out.Sentence)
		out.Sub = strings.Replace(out.Sub, "Open the wallet", "Open your wallet", 1)
	}
	return out
}
