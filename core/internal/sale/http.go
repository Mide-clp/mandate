package sale

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/fairuse"
	"github.com/mide-clp/longtail-platform/go/wallet"
)

// Limit bounds how many sales one visitor may prepare (each is up to five
// Jupiter calls and a few Solana reads; no CoinGecko call).
var Limit = fairuse.Limit{PerMinute: 6, Burst: 4, PerDay: 60}

// Result is GET /api/sales/landed: what happened to a sale the wallet sent.
type Result struct {
	State     string     `json:"state"` // waiting, done, failed
	Signature string     `json:"signature"`
	At        *time.Time `json:"at"`
	Received  *Amount    `json:"received,omitempty"`
	Sold      *Amount    `json:"sold,omitempty"`
}

// Landed reads the sent transaction from Solana: nil meta is still
// waiting; else what the fee payer (the wallet that signed) received of
// out and gave of in.
func (s *Service) Landed(ctx context.Context, sig wallet.Signature, in, out wallet.PublicKey, sym string) (Result, error) {
	r := Result{State: "waiting", Signature: sig.String()}
	if s.Chain == nil || s.Chain() == nil {
		return r, errors.New("no connection to Solana")
	}
	m, err := s.Chain().GetTransaction(ctx, sig)
	if err != nil || m == nil {
		return r, err
	}
	if m.BlockTime != nil {
		t := m.BlockTime.UTC()
		r.At = &t
	}
	if m.Failed() {
		r.State = "failed"
		return r, nil
	}
	r.State = "done"
	if len(m.AccountKeys) == 0 {
		return r, nil
	}
	payer := m.AccountKeys[0].String()
	sum := func(list []wallet.TokenBalance, mint string) (uint64, int) {
		var v uint64
		d := 0
		for _, b := range list {
			if b.Owner == payer && b.Mint == mint {
				n, _ := strconv.ParseUint(b.Amount, 10, 64)
				v += n
				d = b.Decimals
			}
		}
		return v, d
	}
	postOut, dOut := sum(m.PostTokenBalances, out.String())
	preOut, _ := sum(m.PreTokenBalances, out.String())
	if postOut >= preOut {
		got := postOut - preOut
		if dOut == 0 {
			dOut = usdcDecimals
		}
		r.Received = &Amount{Raw: strconv.FormatUint(got, 10), Value: tokens(got, uint8(dOut)), Display: tokenWords(got, uint8(dOut), "USDC")}
	}
	preIn, dIn := sum(m.PreTokenBalances, in.String())
	postIn, _ := sum(m.PostTokenBalances, in.String())
	if preIn >= postIn {
		gave := preIn - postIn
		r.Sold = &Amount{Raw: strconv.FormatUint(gave, 10), Value: tokens(gave, uint8(dIn)), Display: tokenWords(gave, uint8(dIn), sym)}
	}
	return r, nil
}

// Handler serves:
//
//	POST /api/sales          {wallet, mint, condition}: the prepared sale (the transaction only for the signed-in owner)
//	GET  /api/sales/landed   ?signature=&in=&out=&symbol=: what happened to a sale the wallet sent
//
// signed is the wallet signed in on the request, or "". limits bounds
// preparing per visitor; key keys the visitor's hash.
func (s *Service) Handler(signed func(*http.Request) string, limits *fairuse.Limiter, key func() []byte) http.Handler {
	mux := http.NewServeMux()
	visitor := func(r *http.Request) string {
		h := sha256.New()
		if key != nil {
			h.Write(key())
		}
		h.Write([]byte("sale visitor " + fairuse.ClientIP(r)))
		return hex.EncodeToString(h.Sum(nil))[:32]
	}
	mux.HandleFunc("POST /api/sales", func(w http.ResponseWriter, r *http.Request) {
		var req Request
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.Condition <= 0 {
			problem(w, http.StatusBadRequest, "bad_request", "Mandate needs the coin and the broken condition to prepare a sale.")
			return
		}
		if _, err := wallet.ParsePublicKey(req.Mint); err != nil {
			problem(w, http.StatusBadRequest, "bad_coin", "That is not a coin's address.")
			return
		}
		if req.Wallet != "" && req.Wallet != "sample" {
			if _, err := wallet.ParsePublicKey(req.Wallet); err != nil {
				problem(w, http.StatusBadRequest, "bad_wallet", "That is not a Solana wallet address.")
				return
			}
		}
		me := ""
		if signed != nil {
			me = signed(r)
		}
		owner := me != "" && req.Wallet == me
		if limits != nil && req.Wallet != "" {
			if err := limits.Take(r.Context(), visitor(r), "sale"); err != nil {
				writeJSON(w, http.StatusOK, Sale{State: StateLimit, Mint: req.Mint, Sample: !owner,
					Sentence: "Mandate has prepared as many sales from here as it allows for now.",
					Sub:      "Nothing was prepared. Try again in a few minutes."})
				return
			}
		}
		out, err := s.Prepare(r.Context(), req, owner)
		switch {
		case errors.Is(err, ErrNoCondition):
			problem(w, http.StatusNotFound, "not_found", "This condition is not in any of Mandate's notes on this coin.")
		case err != nil:
			log.Printf("sale: %s", clients.RedactText(err.Error()))
			problem(w, http.StatusInternalServerError, "internal", "Mandate could not prepare this sale just now. Nothing was prepared. Try again in a minute.")
		default:
			writeJSON(w, http.StatusOK, out)
		}
	})
	mux.HandleFunc("GET /api/sales/landed", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		sig, err := wallet.ParseSignature(q.Get("signature"))
		in, err2 := wallet.ParsePublicKey(q.Get("in"))
		out, err3 := wallet.ParsePublicKey(q.Get("out"))
		if err != nil || err2 != nil || err3 != nil {
			problem(w, http.StatusBadRequest, "bad_request", "Mandate needs the sale's signature and its two coins.")
			return
		}
		sym := q.Get("symbol")
		if len(sym) > 16 || sym == "" {
			sym = "tokens"
		}
		res, err := s.Landed(r.Context(), sig, in, out, sym)
		if err != nil {
			problem(w, http.StatusBadGateway, "solana", "Solana did not answer just now. Your wallet has the sale's signature; Mandate checks again in a moment.")
			return
		}
		writeJSON(w, http.StatusOK, res)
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
