package jupiter_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/jupiter"
	"github.com/mide-clp/mandate/internal/jupiter/jupitertest"
)

func TestParseRecorded(t *testing.T) {
	for _, stem := range []string{jupitertest.JupMA40, jupitertest.JupMA30, jupitertest.JupDirect, jupitertest.JupMA64, jupitertest.SolMA40} {
		q, s := jupitertest.Parsed(t, stem)
		if q.InAmount == 0 || q.OtherAmountThreshold == 0 || q.OtherAmountThreshold > q.OutAmount || q.Hops == 0 || len(q.Labels) != q.Hops {
			t.Fatalf("%s: quote %+v", stem, q)
		}
		if s.Swap.ProgramID != wallet.JupiterV6 || len(s.Tables) == 0 {
			t.Fatalf("%s: swap program %s, %d tables", stem, s.Swap.ProgramID, len(s.Tables))
		}
		signers := 0
		for _, ix := range s.Instructions() {
			if ix.ProgramID == wallet.ComputeBudgetProgram {
				t.Fatalf("%s: compute budget kept", stem)
			}
			for _, a := range ix.Accounts {
				if a.IsSigner {
					signers++
					if a.PubKey != jupitertest.Vault() {
						t.Fatalf("%s: signer %s is not the synthetic vault", stem, a.PubKey)
					}
				}
			}
		}
		if signers == 0 {
			t.Fatalf("%s: the vault signs nothing", stem)
		}
	}
	q, s := jupitertest.Parsed(t, jupitertest.SolMA40)
	if q.InputMint != wallet.WrappedSOL.String() || s.Cleanup == nil || len(s.Setup) < 2 {
		t.Fatalf("SOL route: input %s, cleanup %v, setup %d", q.InputMint, s.Cleanup != nil, len(s.Setup))
	}
}

func TestClient(t *testing.T) {
	srv := &jupitertest.Server{T: t, Route: map[string]string{"40": jupitertest.JupMA40, "30": jupitertest.NoRoute}}
	hs := httptest.NewServer(srv)
	defer hs.Close()
	c := &jupiter.Client{BaseURL: hs.URL, HTTP: hs.Client()}
	ctx := context.Background()
	q, err := c.Quote(ctx, jupiter.QuoteRequest{InputMint: jupitertest.JUP, OutputMint: jupitertest.USDC, Amount: 50_000_000_000, SlippageBps: 50, MaxAccounts: 40})
	if err != nil || q.Hops != 3 {
		t.Fatalf("quote: %+v %v", q, err)
	}
	s, err := c.SwapInstructions(ctx, q, jupitertest.Vault())
	if err != nil || len(s.Tables) != 3 {
		t.Fatalf("swap: %v %v", s, err)
	}
	// No route: a RouteError the ladder steps past.
	_, err = c.Quote(ctx, jupiter.QuoteRequest{InputMint: jupitertest.JUP, OutputMint: jupitertest.USDC, Amount: 50_000_000_000, SlippageBps: 50, MaxAccounts: 30})
	var re *jupiter.RouteError
	if !errors.As(err, &re) || re.Code != "COULD_NOT_FIND_ANY_ROUTE" {
		t.Fatalf("no route: %v", err)
	}
	// A quote for another amount than asked is refused.
	if _, err := c.Quote(ctx, jupiter.QuoteRequest{InputMint: jupitertest.JUP, OutputMint: jupitertest.USDC, Amount: 1, SlippageBps: 50, MaxAccounts: 40}); err == nil {
		t.Fatal("a quote for another amount was taken")
	}
	if got := srv.Asked; len(got) != 3 || got[0] != "40" || got[1] != "30" {
		t.Fatalf("asked %v", got)
	}
	// The recorded error answer parses as a RouteError too.
	if _, err := jupiter.ParseSwap(jupitertest.Raw(t, jupitertest.NoRoute, "quote")); !errors.As(err, &re) {
		t.Fatalf("recorded error answer: %v", err)
	}
	// A 5xx is unavailable.
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer down.Close()
	_, err = (&jupiter.Client{BaseURL: down.URL}).Quote(ctx, jupiter.QuoteRequest{InputMint: jupitertest.JUP, OutputMint: jupitertest.USDC, Amount: 1})
	if !errors.Is(err, jupiter.ErrUnavailable) {
		t.Fatalf("503: %v", err)
	}
}
