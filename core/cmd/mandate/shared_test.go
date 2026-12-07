package main

import (
	"context"
	"strings"
	"testing"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/desk"
	"github.com/mide-clp/mandate/internal/visitor"
)

type countingMarket struct{ tokens, prices int }

func (m *countingMarket) Live() bool { return true }
func (m *countingMarket) TokensMulti(_ context.Context, mints []string) (map[string]cg.TokenMeta, error) {
	m.tokens++
	v, tr, pool := 2.0, 500, 1e6
	out := map[string]cg.TokenMeta{}
	for _, x := range mints {
		out[x] = cg.TokenMeta{Address: x, Symbol: "AAA", PriceUSD: &cg.Draft{Value: &v}, Trades24h: &tr, ReserveUSD: &pool}
	}
	return out, nil
}
func (m *countingMarket) SimplePrice(context.Context, []string, map[string]string, map[string]string) (map[string]cg.Draft, error) {
	m.prices++
	return nil, nil
}

// A coin's price and market are read once and served to everyone who opens
// the coin: the second visitor causes no CoinGecko call.
func TestSecondVisitorReadsNoMarket(t *testing.T) {
	m := &countingMarket{}
	price, market := marketCache(m)
	mint := "Tok" + strings.Repeat("1", 40)
	first := visitor.With(context.Background(), []string{"ip:one"})
	second := visitor.With(context.Background(), []string{"ip:two"})
	for _, ctx := range []context.Context{first, second, second} {
		if v, at, ok := price(ctx, mint); !ok || v != 2 || at.IsZero() {
			t.Fatalf("price %v %v %v", v, at, ok)
		}
		if c, ok := market(ctx, mint); !ok || !c.Listed {
			t.Fatalf("market %+v %v", c, ok)
		}
	}
	if m.tokens != 1 || m.prices != 0 {
		t.Fatalf("CoinGecko was asked %d times (and %d prices) for one coin", m.tokens, m.prices)
	}
}

// A visitor who is not signed in never has a coin sent to research;
// Mandate's own passes are not bound by this.
func TestResearchNeedsSignIn(t *testing.T) {
	if err := researchAllow(visitor.With(context.Background(), []string{"ip:one"})); err == nil {
		t.Fatal("a visitor who is not signed in had a coin sent to research")
	}
	if err := researchAllow(context.Background()); err != nil {
		t.Fatalf("Mandate's own pass: %v", err)
	}
	if err := researchAllow(visitor.With(context.Background(), []string{"ip:one", "user:w"})); err != nil {
		t.Fatalf("a signed-in wallet: %v", err)
	}
}

// The status answer and the dive say the same words while research is off.
func TestResearchPausedLineMatches(t *testing.T) {
	if api.ResearchPausedLine != desk.DivePausedLine {
		t.Fatalf("%q and %q", api.ResearchPausedLine, desk.DivePausedLine)
	}
}
